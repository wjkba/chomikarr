package config

import "os"

const defaultAPIKey = "12345"

type Config struct {
	APIKey          string
	ChomikujLogin   string
	ChomikujPass    string
	ChomikujBaseURL string
	TMDBAPIKey      string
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

	return Config{
		APIKey:          apiKey,
		ChomikujLogin:   os.Getenv("CHOMIKUJ_LOGIN"),
		ChomikujPass:    os.Getenv("CHOMIKUJ_PASSWORD"),
		ChomikujBaseURL: baseURL,
		TMDBAPIKey:      os.Getenv("TMDB_API_KEY"),
	}
}
