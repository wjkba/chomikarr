package main

import (
	"chomikuj-torznab/internal/api"
	"chomikuj-torznab/internal/applog"
	"chomikuj-torznab/internal/banner"
	"chomikuj-torznab/internal/chomikuj"
	"chomikuj-torznab/internal/config"
	"chomikuj-torznab/internal/downloader"
	"chomikuj-torznab/internal/grab"
	"chomikuj-torznab/internal/tmdb"
	"context"
	"log/slog"
	"net/http"
	"os"
	"time"
)

func main() {
	cfg := config.Load()
	logger := applog.New(applog.Config{Format: cfg.LogFormat, Color: cfg.LogColor})
	if !cfg.NoBanner {
		banner.Print(os.Stdout)
	}
	chomikujClient, err := chomikuj.NewClient(cfg.ChomikujBaseURL)
	if err != nil {
		applog.Fatalf(logger, "create Chomikuj client: %v", err)
	}
	if err := chomikujClient.Login(context.Background(), cfg.ChomikujLogin, cfg.ChomikujPass); err != nil {
		logger.Warn("Chomikuj login failed", "error", err)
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
		downloadManager := downloader.NewManagerWithResolver(downloader.Config{OutputDir: cfg.DownloadOutputDir, ArchiveDir: cfg.DownloadArchiveDir, FailedDir: cfg.DownloadFailedDir, TempDir: cfg.DownloadTempDir, Concurrency: cfg.DownloadConcurrency, MaxRetries: cfg.DownloadMaxRetries, AttemptTimeout: time.Duration(cfg.DownloadTimeout) * time.Second, ProgressInterval: time.Duration(cfg.DownloadProgressLog) * time.Second, UserAgent: cfg.DownloadUserAgent, ExtractArchives: cfg.DownloadExtract}, applog.Standard(logger), downloadURLResolver)
		downloadManager.Start(context.Background())
		downloadEnqueuer = downloadManager
		logger.Info("download worker enabled", "output_dir", cfg.DownloadOutputDir, "archive_dir", cfg.DownloadArchiveDir, "failed_dir", cfg.DownloadFailedDir, "temp_dir", cfg.DownloadTempDir, "concurrency", cfg.DownloadConcurrency, "extract_archives", cfg.DownloadExtract)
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

	logger.Info("starting HTTP server", "addr", cfg.ServerAddr)
	if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		applog.Fatalf(logger, "server failed: %v", err)
	}
}

func requestLogger(logger *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		logger.Info("request", "method", r.Method, "host", r.Host, "url", r.URL.RequestURI(), "user_agent", r.UserAgent())
		next.ServeHTTP(w, r)
	})
}
