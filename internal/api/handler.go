package api

import (
	"chomikuj-torznab/internal/chomikuj"
	"chomikuj-torznab/internal/tmdb"
	"chomikuj-torznab/internal/torznab"
	"context"
	"net/http"
)

type Searcher interface {
	Search(ctx context.Context, query, year string) ([]chomikuj.Result, error)
}

type MovieResolver interface {
	ResolveMovie(ctx context.Context, tmdbID, imdbID string) (tmdb.Movie, error)
}

type Handler struct {
	apiKey        string
	searcher      Searcher
	movieResolver MovieResolver
}

func NewHandler(apiKey string, searcher Searcher) *Handler {
	return NewHandlerWithMovieResolver(apiKey, searcher, nil)
}

func NewHandlerWithMovieResolver(apiKey string, searcher Searcher, movieResolver MovieResolver) *Handler {
	return &Handler{apiKey: apiKey, searcher: searcher, movieResolver: movieResolver}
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
	case "search", "movie":
		h.handleSearch(w, r)
	default:
		http.Error(w, "unsupported api request", http.StatusNotImplemented)
	}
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
	if query == "" && !hasMovieID {
		query = "lektor"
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

	writeXML(w, torznab.NewSearchRSS(results))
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
