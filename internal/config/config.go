package config

import "os"

const defaultAPIKey = "12345"

type Config struct {
	APIKey          string
	ChomikujLogin   string
	ChomikujPass    string
	ChomikujBaseURL string
	TMDBAPIKey      string
	PublicBaseURL   string
	GrabOutputDir   string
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

	return Config{
		APIKey:          apiKey,
		ChomikujLogin:   os.Getenv("CHOMIKUJ_LOGIN"),
		ChomikujPass:    os.Getenv("CHOMIKUJ_PASSWORD"),
		ChomikujBaseURL: baseURL,
		TMDBAPIKey:      os.Getenv("TMDB_API_KEY"),
		PublicBaseURL:   os.Getenv("PUBLIC_BASE_URL"),
		GrabOutputDir:   grabOutputDir,
	}
}
