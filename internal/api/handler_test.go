package api

import (
	"chomikuj-torznab/internal/chomikuj"
	"chomikuj-torznab/internal/downloader"
	"chomikuj-torznab/internal/grab"
	"chomikuj-torznab/internal/tmdb"
	"chomikuj-torznab/internal/torznab"
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

type fakeSearcher struct {
	results    []chomikuj.Result
	err        error
	query      string
	year       string
	calls      int
	musicQuery string
	musicCalls int
}

func (f *fakeSearcher) Search(_ context.Context, query, year string) ([]chomikuj.Result, error) {
	f.calls++
	f.query = query
	f.year = year
	return f.results, f.err
}

func (f *fakeSearcher) SearchMusic(_ context.Context, query string) ([]chomikuj.Result, error) {
	f.musicCalls++
	f.musicQuery = query
	return f.results, f.err
}

type fakeMovieResolver struct {
	movie  tmdb.Movie
	err    error
	tmdbID string
	imdbID string
}

type fakeDownloadURLResolver struct {
	direct chomikuj.DirectDownload
	err    error
	url    string
}

type fakeDownloadEnqueuer struct {
	job downloader.Job
	err error
}

func (f *fakeDownloadEnqueuer) Enqueue(_ context.Context, job downloader.Job) error {
	f.job = job
	return f.err
}

func (f *fakeDownloadURLResolver) ResolveDownloadURL(_ context.Context, fileURL string) (chomikuj.DirectDownload, error) {
	f.url = fileURL
	return f.direct, f.err
}

func (f *fakeMovieResolver) ResolveMovie(_ context.Context, tmdbID, imdbID string) (tmdb.Movie, error) {
	f.tmdbID = tmdbID
	f.imdbID = imdbID
	return f.movie, f.err
}

func TestHandlerRejectsMissingAPIKey(t *testing.T) {
	handler := NewHandler("secret", nil)
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/api?t=search", nil)

	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("expected status %d, got %d", http.StatusUnauthorized, recorder.Code)
	}
}

func TestHandlerRejectsInvalidAPIKey(t *testing.T) {
	handler := NewHandler("secret", nil)
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/api?t=search&apikey=wrong", nil)

	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("expected status %d, got %d", http.StatusUnauthorized, recorder.Code)
	}
}

func TestHandlerAcceptsValidAPIKey(t *testing.T) {
	handler := NewHandler("secret", nil)
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/api?t=search&apikey=secret", nil)

	handler.ServeHTTP(recorder, request)

	if recorder.Code == http.StatusUnauthorized {
		t.Fatalf("did not expect unauthorized status")
	}
}

func TestHandlerRejectsNonGETMethods(t *testing.T) {
	handler := NewHandler("secret", nil)
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/api?apikey=secret", nil)

	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusMethodNotAllowed {
		t.Fatalf("expected status %d, got %d", http.StatusMethodNotAllowed, recorder.Code)
	}
}

func TestHandlerReturnsCapsXML(t *testing.T) {
	handler := NewHandler("secret", nil)
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/api?t=caps&apikey=secret", nil)

	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d", http.StatusOK, recorder.Code)
	}
	if contentType := recorder.Header().Get("Content-Type"); !strings.HasPrefix(contentType, "application/xml") {
		t.Fatalf("expected XML content type, got %q", contentType)
	}
	if body := recorder.Body.String(); body != torznab.CapsXML {
		t.Fatalf("expected exact caps XML, got:\n%s", body)
	}
}

func TestHandlerReturnsEmptySearchRSSWithoutQuery(t *testing.T) {
	searcher := &fakeSearcher{results: []chomikuj.Result{{Title: "Default Movie", URL: "https://chomikuj.pl/default", Size: 123}}}
	handler := NewHandler("secret", searcher)
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/api?t=search&apikey=secret&cat=2000&limit=100&offset=300", nil)

	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d", http.StatusOK, recorder.Code)
	}
	if body := recorder.Body.String(); !strings.Contains(body, `<rss version="2.0"`) {
		t.Fatalf("expected RSS body, got:\n%s", body)
	}
	if searcher.calls != 0 {
		t.Fatalf("expected no search for empty query, got %d calls", searcher.calls)
	}
	if body := recorder.Body.String(); strings.Contains(body, `<item>`) {
		t.Fatalf("expected empty RSS for empty query, got:\n%s", body)
	}
}

func TestHandlerReturnsSyntheticResultForIndexerTest(t *testing.T) {
	searcher := &fakeSearcher{results: []chomikuj.Result{{Title: "Default Movie", URL: "https://chomikuj.pl/default", Size: 123}}}
	handler := NewHandler("secret", searcher)
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/api?t=search&extended=1&cat=2030,2040,2050,2060,2000&apikey=secret&limit=100&offset=0", nil)

	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d", http.StatusOK, recorder.Code)
	}
	if searcher.calls != 0 {
		t.Fatalf("expected no Chomikuj search for indexer test, got %d calls", searcher.calls)
	}
	body := recorder.Body.String()
	for _, expected := range []string{`<item>`, `<title>Chomikarr Test 2000 DVD</title>`, `application/x-nzb`} {
		if !strings.Contains(body, expected) {
			t.Fatalf("expected body to contain %q, got:\n%s", expected, body)
		}
	}
}

func TestHandlerReturnsSearchRSS(t *testing.T) {
	handler := NewHandlerWithGrab("secret", &fakeSearcher{results: []chomikuj.Result{{Title: "Movie", URL: "https://chomikuj.pl/file", Size: 123}}}, nil, grab.NewStore(t.TempDir()), "http://chomikarr.local:8080")
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/api?t=movie&q=Movie&year=2024&apikey=secret", nil)

	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d", http.StatusOK, recorder.Code)
	}
	body := recorder.Body.String()
	for _, expected := range []string{`<title>Movie DVD</title>`, `<pubDate>`, `length="123"`, `application/x-nzb`, `newznab:attr name="size" value="123"`, `http://chomikarr.local:8080/api?apikey=secret&amp;id=`, `&amp;t=get`} {
		if !strings.Contains(body, expected) {
			t.Fatalf("expected body to contain %q, got:\n%s", expected, body)
		}
	}
	for _, unexpected := range []string{"torznab", "seeders", "peers", "application/x-bittorrent"} {
		if strings.Contains(body, unexpected) {
			t.Fatalf("expected body not to contain %q, got:\n%s", unexpected, body)
		}
	}
}

func TestHandlerMusicSearchBuildsQueryFromArtistAlbum(t *testing.T) {
	searcher := &fakeSearcher{results: []chomikuj.Result{{Title: "Artist - Album.zip(audio)", URL: "https://chomikuj.pl/file.zip(audio)", Size: 123}}}
	handler := NewHandlerWithGrab("secret", searcher, nil, grab.NewStore(t.TempDir()), "http://chomikarr.local:8080")
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/api?t=music&artist=Artist&album=Album&apikey=secret", nil)

	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d", http.StatusOK, recorder.Code)
	}
	if searcher.musicQuery != "Artist Album" || searcher.musicCalls != 1 || searcher.calls != 0 {
		t.Fatalf("unexpected music/search calls: music=%d query=%q search=%d", searcher.musicCalls, searcher.musicQuery, searcher.calls)
	}
	body := recorder.Body.String()
	for _, expected := range []string{`<title>Artist - Album</title>`, `newznab:attr name="category" value="3000"`} {
		if !strings.Contains(body, expected) {
			t.Fatalf("expected body to contain %q, got:\n%s", expected, body)
		}
	}
	if strings.Contains(body, "1080p") || strings.Contains(body, " DVD") {
		t.Fatalf("music RSS should not include video quality:\n%s", body)
	}
}

func TestHandlerReturnsSyntheticMusicResultForLidarrTest(t *testing.T) {
	searcher := &fakeSearcher{}
	handler := NewHandler("secret", searcher)
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/api?t=music&apikey=secret&limit=100&offset=0", nil)

	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d", http.StatusOK, recorder.Code)
	}
	if searcher.calls != 0 {
		t.Fatalf("expected no search for Lidarr test, got %d", searcher.calls)
	}
	if body := recorder.Body.String(); !strings.Contains(body, `<title>Chomikarr Test Artist - Test Album</title>`) || !strings.Contains(body, `value="3000"`) {
		t.Fatalf("unexpected synthetic music RSS:\n%s", body)
	}
}

func TestHandlerSearchWithMusicCategoryRoutesToMusicSearch(t *testing.T) {
	searcher := &fakeSearcher{results: []chomikuj.Result{{Title: "Artist - Album.zip", URL: "https://chomikuj.pl/file.zip", Size: 500 * 1024 * 1024}}}
	handler := NewHandlerWithGrab("secret", searcher, nil, grab.NewStore(t.TempDir()), "http://chomikarr.local:8080")
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/api?t=search&cat=3000,3010,3030,3040&extended=1&apikey=secret&offset=0&limit=100&q=Artist+Album", nil)

	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d", http.StatusOK, recorder.Code)
	}
	if searcher.musicCalls != 1 || searcher.calls != 0 {
		t.Fatalf("expected music search called once and movie search not called, got music=%d search=%d", searcher.musicCalls, searcher.calls)
	}
	if searcher.musicQuery != "Artist Album" {
		t.Fatalf("expected music query %q, got %q", "Artist Album", searcher.musicQuery)
	}
	if body := recorder.Body.String(); !strings.Contains(body, `value="3000"`) {
		t.Fatalf("expected music category 3000 in response, got:\n%s", body)
	}
}

func TestHandlerSearchWithMovieCategoryRoutesToSearch(t *testing.T) {
	searcher := &fakeSearcher{results: []chomikuj.Result{{Title: "Movie", URL: "https://chomikuj.pl/file", Size: 123}}}
	handler := NewHandlerWithGrab("secret", searcher, nil, grab.NewStore(t.TempDir()), "http://chomikarr.local:8080")
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/api?t=search&cat=2000&q=Movie&apikey=secret", nil)

	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d", http.StatusOK, recorder.Code)
	}
	if searcher.calls != 1 || searcher.musicCalls != 0 {
		t.Fatalf("expected movie search called once and music search not called, got search=%d music=%d", searcher.calls, searcher.musicCalls)
	}
}

func TestHandlerSearchWithNoCategoryRoutesToSearch(t *testing.T) {
	searcher := &fakeSearcher{results: []chomikuj.Result{{Title: "Movie", URL: "https://chomikuj.pl/file", Size: 123}}}
	handler := NewHandlerWithGrab("secret", searcher, nil, grab.NewStore(t.TempDir()), "http://chomikarr.local:8080")
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/api?t=search&q=Movie&apikey=secret", nil)

	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d", http.StatusOK, recorder.Code)
	}
	if searcher.calls != 1 || searcher.musicCalls != 0 {
		t.Fatalf("expected movie search called once and music search not called, got search=%d music=%d", searcher.calls, searcher.musicCalls)
	}
}

func TestHandlerSearchWithMusicCategoryEmptyQueryReturnsMusicTestResult(t *testing.T) {
	searcher := &fakeSearcher{}
	handler := NewHandler("secret", searcher)
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/api?t=search&cat=3000&apikey=secret&limit=100&offset=0", nil)

	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d", http.StatusOK, recorder.Code)
	}
	if searcher.calls != 0 || searcher.musicCalls != 0 {
		t.Fatalf("expected no search calls for test request, got search=%d music=%d", searcher.calls, searcher.musicCalls)
	}
	if body := recorder.Body.String(); !strings.Contains(body, `<title>Chomikarr Test Artist - Test Album`) || !strings.Contains(body, `value="3000"`) {
		t.Fatalf("expected music test result with category 3000, got:\n%s", body)
	}
}

func TestHandlerGetWritesCrawljobAndReturnsNZB(t *testing.T) {
	outputDir := t.TempDir()
	store := grab.NewStore(outputDir)
	handler := NewHandlerWithGrab("secret", &fakeSearcher{results: []chomikuj.Result{{Title: "Movie", URL: "https://chomikuj.pl/file", Size: 123}}}, nil, store, "http://chomikarr.local:8080")
	searchRecorder := httptest.NewRecorder()
	searchRequest := httptest.NewRequest(http.MethodGet, "/api?t=movie&q=Movie&apikey=secret", nil)

	handler.ServeHTTP(searchRecorder, searchRequest)

	matches := regexp.MustCompile(`id=([a-f0-9]+)`).FindStringSubmatch(searchRecorder.Body.String())
	if len(matches) != 2 {
		t.Fatalf("expected grab id in RSS, got:\n%s", searchRecorder.Body.String())
	}
	grabRecorder := httptest.NewRecorder()
	grabRequest := httptest.NewRequest(http.MethodGet, "/api?t=get&apikey=secret&id="+matches[1], nil)

	handler.ServeHTTP(grabRecorder, grabRequest)

	if grabRecorder.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d: %s", http.StatusOK, grabRecorder.Code, grabRecorder.Body.String())
	}
	if contentType := grabRecorder.Header().Get("Content-Type"); !strings.HasPrefix(contentType, "application/x-nzb") {
		t.Fatalf("expected NZB content type, got %q", contentType)
	}
	for _, expected := range []string{`<nzb xmlns="http://www.newzbin.com/DTD/2003/nzb">`, `<file poster="chomikarr"`, `<segment bytes="123" number="1">`} {
		if !strings.Contains(grabRecorder.Body.String(), expected) {
			t.Fatalf("expected NZB to contain %q, got:\n%s", expected, grabRecorder.Body.String())
		}
	}
	files, err := os.ReadDir(outputDir)
	if err != nil {
		t.Fatalf("read output dir: %v", err)
	}
	if len(files) != 1 {
		t.Fatalf("expected one crawljob file, got %d", len(files))
	}
	content, err := os.ReadFile(filepath.Join(outputDir, files[0].Name()))
	if err != nil {
		t.Fatalf("read crawljob: %v", err)
	}
	if !strings.Contains(string(content), "text=https://chomikuj.pl/file") {
		t.Fatalf("expected chomikuj URL in crawljob, got:\n%s", content)
	}
}

func TestHandlerGetEnqueuesDownloadAndReturnsNZB(t *testing.T) {
	outputDir := t.TempDir()
	store := grab.NewStore(outputDir)
	resolver := &fakeDownloadURLResolver{direct: chomikuj.DirectDownload{URL: "https://direct.chomikuj.pl/file.mp4", FileID: "123", Status: "OK"}}
	enqueuer := &fakeDownloadEnqueuer{}
	handler := NewHandlerWithDownloader("secret", &fakeSearcher{results: []chomikuj.Result{{Title: "Movie.mp4", URL: "https://chomikuj.pl/file,123.mp4(video)", Size: 123}}}, nil, resolver, enqueuer, store, "http://chomikarr.local:8080")
	searchRecorder := httptest.NewRecorder()
	searchRequest := httptest.NewRequest(http.MethodGet, "/api?t=movie&q=Movie&apikey=secret", nil)

	handler.ServeHTTP(searchRecorder, searchRequest)

	matches := regexp.MustCompile(`id=([a-f0-9]+)`).FindStringSubmatch(searchRecorder.Body.String())
	if len(matches) != 2 {
		t.Fatalf("expected grab id in RSS, got:\n%s", searchRecorder.Body.String())
	}
	grabRecorder := httptest.NewRecorder()
	grabRequest := httptest.NewRequest(http.MethodGet, "/api?t=get&apikey=secret&id="+matches[1], nil)

	handler.ServeHTTP(grabRecorder, grabRequest)

	if grabRecorder.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d: %s", http.StatusOK, grabRecorder.Code, grabRecorder.Body.String())
	}
	if resolver.url != "" {
		t.Fatalf("did not expect handler to resolve direct URL before enqueue, got %q", resolver.url)
	}
	if enqueuer.job.DirectURL != "" {
		t.Fatalf("expected worker to resolve direct URL later, got %#v", enqueuer.job)
	}
	if enqueuer.job.Title != "Movie.mp4" || enqueuer.job.SourceURL != "https://chomikuj.pl/file,123.mp4(video)" || enqueuer.job.Size != 123 {
		t.Fatalf("unexpected enqueued job: %#v", enqueuer.job)
	}
	files, err := os.ReadDir(outputDir)
	if err != nil {
		t.Fatalf("read store dir: %v", err)
	}
	if len(files) != 0 {
		t.Fatalf("expected no crawljob files when downloader is enabled, got %d", len(files))
	}
	if !strings.Contains(grabRecorder.Body.String(), `<nzb xmlns="http://www.newzbin.com/DTD/2003/nzb">`) {
		t.Fatalf("expected valid NZB, got:\n%s", grabRecorder.Body.String())
	}
}

func TestHandlerDebugDownloadURL(t *testing.T) {
	resolver := &fakeDownloadURLResolver{direct: chomikuj.DirectDownload{URL: "https://download.chomikuj.pl/file", FileID: "/user/file", Name: "file.mkv", Cost: 5, Balance: 10, Status: "OK"}}
	handler := NewHandlerWithGrabAndDownloadResolver("secret", nil, nil, resolver, grab.NewStore(t.TempDir()), "")
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/api?t=debug_download_url&apikey=secret&url=https%3A%2F%2Fchomikuj.pl%2Fuser%2Ffile", nil)

	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d: %s", http.StatusOK, recorder.Code, recorder.Body.String())
	}
	if resolver.url != "https://chomikuj.pl/user/file" {
		t.Fatalf("expected resolver URL, got %q", resolver.url)
	}
	for _, expected := range []string{`"url":"https://download.chomikuj.pl/file"`, `"file_id":"/user/file"`, `"balance":10`} {
		if !strings.Contains(recorder.Body.String(), expected) {
			t.Fatalf("expected debug JSON to contain %q, got:\n%s", expected, recorder.Body.String())
		}
	}
}

func TestHandlerUsesTMDBTitleForMovieSearch(t *testing.T) {
	searcher := &fakeSearcher{results: []chomikuj.Result{{Title: "Lekarstwo na miłość", URL: "https://chomikuj.pl/file", Size: 123}}}
	resolver := &fakeMovieResolver{movie: tmdb.Movie{Title: "Lekarstwo na miłość", Year: "1966"}}
	handler := NewHandlerWithMovieResolver("secret", searcher, resolver)
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/api?t=movie&q=A+Cure+for+Love+1966&tmdbid=12345&apikey=secret", nil)

	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d", http.StatusOK, recorder.Code)
	}
	if resolver.tmdbID != "12345" {
		t.Fatalf("expected resolver tmdb id, got %q", resolver.tmdbID)
	}
	if searcher.query != "Lekarstwo na miłość" || searcher.year != "1966" {
		t.Fatalf("expected localized search query/year, got %q/%q", searcher.query, searcher.year)
	}
}

func TestHandlerUsesTMDBTitleForMovieSearchWithoutQuery(t *testing.T) {
	searcher := &fakeSearcher{results: []chomikuj.Result{{Title: "Faraon", URL: "https://chomikuj.pl/file", Size: 123}}}
	resolver := &fakeMovieResolver{movie: tmdb.Movie{Title: "Faraon", Year: "1966"}}
	handler := NewHandlerWithMovieResolver("secret", searcher, resolver)
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/api?t=movie&extended=1&cat=2000&tmdbid=101362&imdbid=0060623&apikey=secret", nil)

	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d", http.StatusOK, recorder.Code)
	}
	if resolver.tmdbID != "101362" || resolver.imdbID != "0060623" {
		t.Fatalf("expected resolver ids, got %q/%q", resolver.tmdbID, resolver.imdbID)
	}
	if searcher.query != "Faraon" || searcher.year != "1966" {
		t.Fatalf("expected localized search query/year, got %q/%q", searcher.query, searcher.year)
	}
}

func TestHandlerDoesNotUseDefaultQueryWhenMovieIDPresent(t *testing.T) {
	searcher := &fakeSearcher{results: []chomikuj.Result{{Title: "Empty fallback", URL: "https://chomikuj.pl/file", Size: 123}}}
	resolver := &fakeMovieResolver{err: fmt.Errorf("tmdb unavailable")}
	handler := NewHandlerWithMovieResolver("secret", searcher, resolver)
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/api?t=movie&tmdbid=101362&apikey=secret", nil)

	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d", http.StatusOK, recorder.Code)
	}
	if searcher.calls != 0 {
		t.Fatalf("expected no search when movie id cannot be resolved and no query is present, got %d calls", searcher.calls)
	}
}

func TestHandlerFallsBackToRawQueryWhenTMDBFails(t *testing.T) {
	searcher := &fakeSearcher{results: []chomikuj.Result{{Title: "A Cure for Love", URL: "https://chomikuj.pl/file", Size: 123}}}
	resolver := &fakeMovieResolver{err: fmt.Errorf("tmdb unavailable")}
	handler := NewHandlerWithMovieResolver("secret", searcher, resolver)
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/api?t=movie&q=A+Cure+for+Love&year=1966&tmdbid=12345&apikey=secret", nil)

	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d", http.StatusOK, recorder.Code)
	}
	if searcher.query != "A Cure for Love" || searcher.year != "1966" {
		t.Fatalf("expected raw search query/year fallback, got %q/%q", searcher.query, searcher.year)
	}
}
