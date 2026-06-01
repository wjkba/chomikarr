package tmdb

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestResolveMovieByTMDBIDReturnsPolishTitleAndYear(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/movie/123" {
			t.Fatalf("unexpected path %q", r.URL.Path)
		}
		if got := r.URL.Query().Get("api_key"); got != "key" {
			t.Fatalf("unexpected api_key %q", got)
		}
		if got := r.URL.Query().Get("language"); got != "pl-PL" {
			t.Fatalf("unexpected language %q", got)
		}
		_, _ = w.Write([]byte(`{"title":"Lekarstwo na miłość","original_title":"A Cure for Love","release_date":"1966-09-02"}`))
	}))
	defer server.Close()

	client := NewClientWithBaseURL("key", server.URL)
	movie, err := client.ResolveMovie(context.Background(), "123", "")
	if err != nil {
		t.Fatalf("ResolveMovie returned error: %v", err)
	}
	if movie.Title != "Lekarstwo na miłość" || movie.Year != "1966" {
		t.Fatalf("unexpected movie %#v", movie)
	}
}

func TestResolveMovieByIMDBIDUsesFindEndpoint(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/find/tt0060588" {
			t.Fatalf("unexpected path %q", r.URL.Path)
		}
		if got := r.URL.Query().Get("external_source"); got != "imdb_id" {
			t.Fatalf("unexpected external_source %q", got)
		}
		_, _ = w.Write([]byte(`{"movie_results":[{"title":"Lekarstwo na miłość","original_title":"A Cure for Love","release_date":"1966-09-02"}]}`))
	}))
	defer server.Close()

	client := NewClientWithBaseURL("key", server.URL)
	movie, err := client.ResolveMovie(context.Background(), "", "tt0060588")
	if err != nil {
		t.Fatalf("ResolveMovie returned error: %v", err)
	}
	if movie.Title != "Lekarstwo na miłość" || movie.Year != "1966" {
		t.Fatalf("unexpected movie %#v", movie)
	}
}

func TestResolveMovieFallsBackToOriginalTitle(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"title":"","original_title":"A Cure for Love","release_date":"1966-09-02"}`))
	}))
	defer server.Close()

	client := NewClientWithBaseURL("key", server.URL)
	movie, err := client.ResolveMovie(context.Background(), "123", "")
	if err != nil {
		t.Fatalf("ResolveMovie returned error: %v", err)
	}
	if movie.Title != "A Cure for Love" {
		t.Fatalf("unexpected title %q", movie.Title)
	}
}
