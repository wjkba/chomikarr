package api

import (
	"chomikuj-torznab/internal/chomikuj"
	"chomikuj-torznab/internal/downloader"
	"chomikuj-torznab/internal/grab"
	"chomikuj-torznab/internal/tmdb"
	"chomikuj-torznab/internal/torznab"
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
)

type Searcher interface {
	Search(ctx context.Context, query, year string) ([]chomikuj.Result, error)
}

type MusicSearcher interface {
	SearchMusic(ctx context.Context, query string) ([]chomikuj.Result, error)
}

type MovieResolver interface {
	ResolveMovie(ctx context.Context, tmdbID, imdbID string) (tmdb.Movie, error)
}

type DownloadURLResolver interface {
	ResolveDownloadURL(ctx context.Context, fileURL string) (chomikuj.DirectDownload, error)
}

type DownloadEnqueuer interface {
	Enqueue(ctx context.Context, job downloader.Job) error
}

type Handler struct {
	apiKey              string
	searcher            Searcher
	musicSearcher       MusicSearcher
	movieResolver       MovieResolver
	downloadURLResolver DownloadURLResolver
	downloadEnqueuer    DownloadEnqueuer
	grabStore           *grab.Store
	publicBaseURL       string
}

func NewHandler(apiKey string, searcher Searcher) *Handler {
	return NewHandlerWithMovieResolver(apiKey, searcher, nil)
}

func NewHandlerWithMovieResolver(apiKey string, searcher Searcher, movieResolver MovieResolver) *Handler {
	return NewHandlerWithGrab(apiKey, searcher, movieResolver, grab.NewStore("/tmp/chomikarr-grabs"), "")
}

func NewHandlerWithGrab(apiKey string, searcher Searcher, movieResolver MovieResolver, grabStore *grab.Store, publicBaseURL string) *Handler {
	return NewHandlerWithGrabAndDownloadResolver(apiKey, searcher, movieResolver, nil, grabStore, publicBaseURL)
}

func NewHandlerWithGrabAndDownloadResolver(apiKey string, searcher Searcher, movieResolver MovieResolver, downloadURLResolver DownloadURLResolver, grabStore *grab.Store, publicBaseURL string) *Handler {
	return NewHandlerWithDownloader(apiKey, searcher, movieResolver, downloadURLResolver, nil, grabStore, publicBaseURL)
}

func NewHandlerWithDownloader(apiKey string, searcher Searcher, movieResolver MovieResolver, downloadURLResolver DownloadURLResolver, downloadEnqueuer DownloadEnqueuer, grabStore *grab.Store, publicBaseURL string) *Handler {
	musicSearcher, _ := searcher.(MusicSearcher)
	return &Handler{apiKey: apiKey, searcher: searcher, musicSearcher: musicSearcher, movieResolver: movieResolver, downloadURLResolver: downloadURLResolver, downloadEnqueuer: downloadEnqueuer, grabStore: grabStore, publicBaseURL: strings.TrimRight(publicBaseURL, "/")}
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	if r.URL.Query().Get("apikey") != h.apiKey {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}

	switch r.URL.Query().Get("t") {
	case "caps":
		writeRawXML(w, torznab.CapsXML)
	case "search":
		if isMusicCategorySearch(r.URL.Query()) {
			h.handleMusicSearch(w, r)
		} else {
			h.handleSearch(w, r)
		}
	case "movie":
		h.handleSearch(w, r)
	case "music":
		h.handleMusicSearch(w, r)
	case "get":
		h.handleGet(w, r)
	case "debug_download_url":
		h.handleDebugDownloadURL(w, r)
	default:
		http.Error(w, "unsupported api request", http.StatusNotImplemented)
	}
}

func (h *Handler) handleMusicSearch(w http.ResponseWriter, r *http.Request) {
	query := musicQuery(r.URL.Query())
	if query == "" {
		if isMusicIndexerTestRequest(r) {
			writeXML(w, torznab.NewMusicRSS([]chomikuj.Result{{Title: "Chomikarr Test Artist - Test Album.zip(audio)", URL: "https://chomikuj.pl/chomikarr-test,1.zip(audio)", Size: 128 * 1024 * 1024}}))
			return
		}
		writeXML(w, torznab.NewMusicRSS(nil))
		return
	}
	if h.musicSearcher == nil {
		http.Error(w, "music search unavailable", http.StatusServiceUnavailable)
		return
	}
	results, err := h.musicSearcher.SearchMusic(r.Context(), query)
	if err != nil {
		http.Error(w, "search failed", http.StatusBadGateway)
		return
	}
	downloadURLs := make([]string, 0, len(results))
	for _, result := range results {
		entry := h.grabStore.Register(result)
		downloadURLs = append(downloadURLs, h.grabURL(r, entry.ID))
	}
	writeXML(w, torznab.NewMusicRSSWithDownloads(results, downloadURLs))
}

func musicQuery(values url.Values) string {
	parts := []string{strings.TrimSpace(values.Get("artist")), strings.TrimSpace(values.Get("album"))}
	query := strings.TrimSpace(strings.Join(parts, " "))
	if query != "" {
		return query
	}
	return strings.TrimSpace(values.Get("q"))
}

func (h *Handler) handleSearch(w http.ResponseWriter, r *http.Request) {
	rawQuery := r.URL.Query().Get("q")
	query := ""
	year := r.URL.Query().Get("year")
	tmdbID := r.URL.Query().Get("tmdbid")
	imdbID := r.URL.Query().Get("imdbid")
	hasMovieID := tmdbID != "" || imdbID != ""
	if h.movieResolver != nil && hasMovieID {
		movie, err := h.movieResolver.ResolveMovie(r.Context(), tmdbID, imdbID)
		if err == nil && movie.Title != "" {
			query = movie.Title
			if movie.Year != "" {
				year = movie.Year
			}
		}
	}
	if query == "" && rawQuery != "" {
		query = rawQuery
	}
	if query == "" {
		if isIndexerTestRequest(r) {
			writeXML(w, torznab.NewSearchRSS([]chomikuj.Result{{Title: "Chomikarr Test 2000.mkv", URL: "https://chomikuj.pl/chomikarr-test,1.mkv(video)", Size: 1024 * 1024 * 1024}}))
			return
		}
		writeXML(w, torznab.NewSearchRSS(nil))
		return
	}
	if h.searcher == nil {
		http.Error(w, "search unavailable", http.StatusServiceUnavailable)
		return
	}

	results, err := h.searcher.Search(r.Context(), query, year)
	if err != nil {
		http.Error(w, "search failed", http.StatusBadGateway)
		return
	}

	downloadURLs := make([]string, 0, len(results))
	for _, result := range results {
		entry := h.grabStore.Register(result)
		downloadURLs = append(downloadURLs, h.grabURL(r, entry.ID))
	}

	writeXML(w, torznab.NewSearchRSSWithDownloads(results, downloadURLs))
}

func isIndexerTestRequest(r *http.Request) bool {
	query := r.URL.Query()
	return query.Get("t") == "search" && query.Get("q") == "" && query.Get("tmdbid") == "" && query.Get("imdbid") == "" && query.Get("year") == "" && (query.Get("offset") == "" || query.Get("offset") == "0")
}

func isMusicIndexerTestRequest(r *http.Request) bool {
	query := r.URL.Query()
	return query.Get("q") == "" && query.Get("artist") == "" && query.Get("album") == "" && (query.Get("offset") == "" || query.Get("offset") == "0")
}

func isMusicCategorySearch(values url.Values) bool {
	cats := values.Get("cat")
	if cats == "" {
		return false
	}
	hasAudio := false
	for _, c := range strings.Split(cats, ",") {
		c = strings.TrimSpace(c)
		if strings.HasPrefix(c, "30") {
			hasAudio = true
		}
		if strings.HasPrefix(c, "20") {
			return false
		}
	}
	return hasAudio
}

func (h *Handler) handleGet(w http.ResponseWriter, r *http.Request) {
	id := r.URL.Query().Get("id")
	if id == "" {
		http.Error(w, "missing grab id", http.StatusBadRequest)
		return
	}
	entry, ok := h.grabStore.Get(id)
	if !ok {
		http.Error(w, "unknown grab id", http.StatusNotFound)
		return
	}
	if h.downloadEnqueuer != nil {
		if h.downloadURLResolver == nil {
			http.Error(w, "download url resolver unavailable", http.StatusServiceUnavailable)
			return
		}
		if err := h.downloadEnqueuer.Enqueue(r.Context(), downloader.Job{ID: entry.ID, Title: entry.Title, SourceURL: entry.URL, Size: entry.Size}); err != nil {
			http.Error(w, "download enqueue failed: "+err.Error(), http.StatusInternalServerError)
			return
		}
	} else {
		if _, err := h.grabStore.WriteCrawljob(entry); err != nil {
			http.Error(w, "grab write failed", http.StatusInternalServerError)
			return
		}
	}
	nzb, err := grab.MinimalNZB(entry)
	if err != nil {
		http.Error(w, "nzb marshal error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/x-nzb; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(nzb)
}

func (h *Handler) handleDebugDownloadURL(w http.ResponseWriter, r *http.Request) {
	if h.downloadURLResolver == nil {
		http.Error(w, "download url resolver unavailable", http.StatusServiceUnavailable)
		return
	}
	fileURL := r.URL.Query().Get("url")
	if fileURL == "" {
		http.Error(w, "missing url", http.StatusBadRequest)
		return
	}
	direct, err := h.downloadURLResolver.ResolveDownloadURL(r.Context(), fileURL)
	if err != nil {
		http.Error(w, "download url resolve failed: "+err.Error(), http.StatusBadGateway)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(direct)
}

func (h *Handler) grabURL(r *http.Request, id string) string {
	base := h.publicBaseURL
	if base == "" {
		base = "http://" + r.Host
	}
	values := url.Values{}
	values.Set("t", "get")
	values.Set("apikey", h.apiKey)
	values.Set("id", id)
	return base + "/api?" + values.Encode()
}

func writeRawXML(w http.ResponseWriter, data string) {
	w.Header().Set("Content-Type", "application/xml; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(data))
}

func writeXML(w http.ResponseWriter, value any) {
	data, err := torznab.MarshalXML(value)
	if err != nil {
		http.Error(w, "xml marshal error", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/xml; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}
