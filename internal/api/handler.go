package api

import "net/http"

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

	http.Error(w, "unsupported api request", http.StatusNotImplemented)
}
