package config

import (
	"os"
	"path/filepath"
	"strconv"
)

const (
	defaultAPIKey     = "12345"
	defaultServerAddr = ":8080"
	defaultDownloadUA = "android/3.61 (chomikarr; Google Pixel 6)"
)

type Config struct {
	APIKey              string
	ChomikujLogin       string
	ChomikujPass        string
	ChomikujBaseURL     string
	TMDBAPIKey          string
	PublicBaseURL       string
	GrabOutputDir       string
	ServerAddr          string
	ChomikujSOAPURL     string
	ChomikujMobileURL   string
	DownloadEnabled     bool
	DownloadOutputDir   string
	DownloadArchiveDir  string
	DownloadFailedDir   string
	DownloadTempDir     string
	DownloadConcurrency int
	DownloadMaxRetries  int
	DownloadTimeout     int
	DownloadUserAgent   string
	DownloadProgressLog int
	DownloadExtract     bool
	LogFormat           string
	LogColor            string
	NoBanner            bool
}

func Load() Config {
	apiKey := os.Getenv("API_KEY")
	if apiKey == "" {
		apiKey = defaultAPIKey
	}

	baseURL := os.Getenv("CHOMIKUJ_BASE_URL")
	if baseURL == "" {
		baseURL = "https://chomikuj.pl"
	}
	grabOutputDir := os.Getenv("GRAB_OUTPUT_DIR")
	if grabOutputDir == "" {
		grabOutputDir = "/tmp/chomikarr-grabs"
	}
	serverAddr := os.Getenv("SERVER_ADDR")
	if serverAddr == "" {
		serverAddr = defaultServerAddr
	}
	downloadOutputDir := os.Getenv("DOWNLOAD_OUTPUT_DIR")
	if downloadOutputDir == "" {
		downloadOutputDir = "/tmp/chomikarr-downloads/complete"
	}
	downloadArchiveDir := os.Getenv("DOWNLOAD_ARCHIVE_DIR")
	if downloadArchiveDir == "" {
		downloadArchiveDir = filepath.Clean(filepath.Join(downloadOutputDir, "..", "archives"))
	}
	downloadFailedDir := os.Getenv("DOWNLOAD_FAILED_DIR")
	if downloadFailedDir == "" {
		downloadFailedDir = filepath.Clean(filepath.Join(downloadOutputDir, "..", "failed"))
	}
	downloadTempDir := os.Getenv("DOWNLOAD_TEMP_DIR")
	if downloadTempDir == "" {
		downloadTempDir = "/tmp/chomikarr-downloads/incomplete"
	}
	downloadUserAgent := os.Getenv("DOWNLOAD_USER_AGENT")
	if downloadUserAgent == "" {
		downloadUserAgent = defaultDownloadUA
	}
	logFormat := os.Getenv("LOG_FORMAT")
	if logFormat == "" {
		logFormat = "console"
	}
	logColor := os.Getenv("LOG_COLOR")
	if logColor == "" {
		logColor = "auto"
	}

	return Config{
		APIKey:              apiKey,
		ChomikujLogin:       os.Getenv("CHOMIKUJ_LOGIN"),
		ChomikujPass:        os.Getenv("CHOMIKUJ_PASSWORD"),
		ChomikujBaseURL:     baseURL,
		TMDBAPIKey:          os.Getenv("TMDB_API_KEY"),
		PublicBaseURL:       os.Getenv("PUBLIC_BASE_URL"),
		GrabOutputDir:       grabOutputDir,
		ServerAddr:          serverAddr,
		ChomikujSOAPURL:     os.Getenv("CHOMIKUJ_SOAP_URL"),
		ChomikujMobileURL:   os.Getenv("CHOMIKUJ_MOBILE_URL"),
		DownloadEnabled:     boolEnv("DOWNLOAD_ENABLED"),
		DownloadOutputDir:   downloadOutputDir,
		DownloadArchiveDir:  downloadArchiveDir,
		DownloadFailedDir:   downloadFailedDir,
		DownloadTempDir:     downloadTempDir,
		DownloadConcurrency: intEnv("DOWNLOAD_CONCURRENCY", 1),
		DownloadMaxRetries:  intEnv("DOWNLOAD_MAX_RETRIES", 3),
		DownloadTimeout:     intEnv("DOWNLOAD_TIMEOUT_SECONDS", 300),
		DownloadUserAgent:   downloadUserAgent,
		DownloadProgressLog: intEnv("DOWNLOAD_PROGRESS_LOG_SECONDS", 10),
		DownloadExtract:     boolEnv("DOWNLOAD_EXTRACT_ARCHIVES"),
		LogFormat:           logFormat,
		LogColor:            logColor,
		NoBanner:            boolEnv("CHOMIKARR_NO_BANNER"),
	}
}

func boolEnv(name string) bool {
	value := os.Getenv(name)
	return value == "1" || value == "true" || value == "TRUE" || value == "yes" || value == "YES"
}

func intEnv(name string, fallback int) int {
	value, err := strconv.Atoi(os.Getenv(name))
	if err != nil || value <= 0 {
		return fallback
	}
	return value
}
