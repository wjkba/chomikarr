package api

import (
	"chomikuj-torznab/internal/chomikuj"
	"chomikuj-torznab/internal/torznab"
	"context"
	"net/http"
)

type Searcher interface {
	Search(ctx context.Context, query, year string) ([]chomikuj.Result, error)
}

type Handler struct {
	apiKey   string
	searcher Searcher
}

func NewHandler(apiKey string, searcher Searcher) *Handler {
	return &Handler{apiKey: apiKey, searcher: searcher}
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
		writeXML(w, torznab.NewCaps())
	case "search", "movie":
		h.handleSearch(w, r)
	default:
		http.Error(w, "unsupported api request", http.StatusNotImplemented)
	}
}

func (h *Handler) handleSearch(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query().Get("q")
	year := r.URL.Query().Get("year")
	if query == "" && year == "" {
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

	writeXML(w, torznab.NewSearchRSS(results))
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
