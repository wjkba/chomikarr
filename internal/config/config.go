package config

import "os"

const defaultAPIKey = "12345"

type Config struct {
	APIKey string
}

func Load() Config {
	apiKey := os.Getenv("API_KEY")
	if apiKey == "" {
		apiKey = defaultAPIKey
	}

	return Config{APIKey: apiKey}
}
