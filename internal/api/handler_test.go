package api

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestHandlerRejectsMissingAPIKey(t *testing.T) {
	handler := NewHandler("secret")
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/api?t=search", nil)

	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("expected status %d, got %d", http.StatusUnauthorized, recorder.Code)
	}
}

func TestHandlerRejectsInvalidAPIKey(t *testing.T) {
	handler := NewHandler("secret")
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/api?t=search&apikey=wrong", nil)

	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("expected status %d, got %d", http.StatusUnauthorized, recorder.Code)
	}
}

func TestHandlerAcceptsValidAPIKey(t *testing.T) {
	handler := NewHandler("secret")
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/api?t=search&apikey=secret", nil)

	handler.ServeHTTP(recorder, request)

	if recorder.Code == http.StatusUnauthorized {
		t.Fatalf("did not expect unauthorized status")
	}
}

func TestHandlerRejectsNonGETMethods(t *testing.T) {
	handler := NewHandler("secret")
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/api?apikey=secret", nil)

	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusMethodNotAllowed {
		t.Fatalf("expected status %d, got %d", http.StatusMethodNotAllowed, recorder.Code)
	}
}
