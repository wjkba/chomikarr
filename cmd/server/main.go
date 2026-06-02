package main

import (
	"chomikuj-torznab/internal/api"
	"chomikuj-torznab/internal/chomikuj"
	"chomikuj-torznab/internal/config"
	"chomikuj-torznab/internal/downloader"
	"chomikuj-torznab/internal/grab"
	"chomikuj-torznab/internal/tmdb"
	"context"
	"log"
	"net/http"
	"os"
	"time"
)

func main() {
	cfg := config.Load()
	logger := log.New(os.Stdout, "chomikuj-torznab ", log.LstdFlags|log.LUTC|log.Lshortfile)
	chomikujClient, err := chomikuj.NewClient(cfg.ChomikujBaseURL)
	if err != nil {
		logger.Fatalf("create Chomikuj client: %v", err)
	}
	if err := chomikujClient.Login(context.Background(), cfg.ChomikujLogin, cfg.ChomikujPass); err != nil {
		logger.Printf("Chomikuj login failed: %v", err)
	}

	mux := http.NewServeMux()
	var movieResolver api.MovieResolver
	if cfg.TMDBAPIKey != "" {
		movieResolver = tmdb.NewClient(cfg.TMDBAPIKey)
	}
	var downloadURLResolver api.DownloadURLResolver
	if cfg.ChomikujLogin != "" && cfg.ChomikujPass != "" {
		downloadURLResolver = chomikuj.NewMobileClientWithBaseURL(cfg.ChomikujLogin, cfg.ChomikujPass, cfg.ChomikujMobileURL)
	}
	var downloadEnqueuer api.DownloadEnqueuer
	if cfg.DownloadEnabled {
		downloadManager := downloader.NewManagerWithResolver(downloader.Config{OutputDir: cfg.DownloadOutputDir, TempDir: cfg.DownloadTempDir, Concurrency: cfg.DownloadConcurrency, MaxRetries: cfg.DownloadMaxRetries, AttemptTimeout: time.Duration(cfg.DownloadTimeout) * time.Second, ProgressInterval: time.Duration(cfg.DownloadProgressLog) * time.Second, UserAgent: cfg.DownloadUserAgent}, logger, downloadURLResolver)
		downloadManager.Start(context.Background())
		downloadEnqueuer = downloadManager
		logger.Printf("download worker enabled output_dir=%q temp_dir=%q concurrency=%d", cfg.DownloadOutputDir, cfg.DownloadTempDir, cfg.DownloadConcurrency)
	}
	mux.Handle("/api", api.NewHandlerWithDownloader(cfg.APIKey, chomikujClient, movieResolver, downloadURLResolver, downloadEnqueuer, grab.NewStore(cfg.GrabOutputDir), cfg.PublicBaseURL))
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte("not found\n"))
	})

	server := &http.Server{
		Addr:              cfg.ServerAddr,
		Handler:           requestLogger(logger, mux),
		ReadHeaderTimeout: 5 * time.Second,
	}

	logger.Printf("starting HTTP server on %s", cfg.ServerAddr)
	if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		logger.Fatalf("server failed: %v", err)
	}
}

func requestLogger(logger *log.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		logger.Printf("request method=%s host=%s url=%s user_agent=%q", r.Method, r.Host, r.URL.RequestURI(), r.UserAgent())
		next.ServeHTTP(w, r)
	})
}
