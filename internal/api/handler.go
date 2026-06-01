package api

import (
	"chomikuj-torznab/internal/torznab"
	"net/http"
)

type Handler struct {
	apiKey string
}

func NewHandler(apiKey string) *Handler {
	return &Handler{apiKey: apiKey}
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
	default:
		http.Error(w, "unsupported api request", http.StatusNotImplemented)
	}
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
