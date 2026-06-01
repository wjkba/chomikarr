package api

import (
	"chomikuj-torznab/internal/chomikuj"
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type fakeSearcher struct {
	results []chomikuj.Result
	err     error
}

func (f fakeSearcher) Search(_ context.Context, _, _ string) ([]chomikuj.Result, error) {
	return f.results, f.err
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
	if body := recorder.Body.String(); !strings.Contains(body, `<movie-search available="yes"`) {
		t.Fatalf("expected movie-search caps in body, got:\n%s", body)
	}
}

func TestHandlerReturnsEmptySearchRSSWithoutQuery(t *testing.T) {
	handler := NewHandler("secret", nil)
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/api?t=search&apikey=secret", nil)

	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d", http.StatusOK, recorder.Code)
	}
	if body := recorder.Body.String(); !strings.Contains(body, `<rss version="2.0"`) {
		t.Fatalf("expected RSS body, got:\n%s", body)
	}
}

func TestHandlerReturnsSearchRSS(t *testing.T) {
	handler := NewHandler("secret", fakeSearcher{results: []chomikuj.Result{{Title: "Movie", URL: "https://chomikuj.pl/file", Size: 123}}})
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/api?t=movie&q=Movie&year=2024&apikey=secret", nil)

	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d", http.StatusOK, recorder.Code)
	}
	body := recorder.Body.String()
	for _, expected := range []string{`<title>Movie DVD</title>`, `<pubDate>`, `length="123"`, `application/x-bittorrent`, `torznab:attr name="seeders" value="100"`} {
		if !strings.Contains(body, expected) {
			t.Fatalf("expected body to contain %q, got:\n%s", expected, body)
		}
	}
}
