package config

import (
	"os"
	"time"
)

// Config holds all flat, read-only environment settings for the app runtime.
type Config struct {
	DatabaseURL   string
	Port          string
	HTTPTimeout   time.Duration
	ItunesBaseURL string
}

// Load reads values from the environment and constructs the Config state.
func Load() *Config {
	return &Config{
		DatabaseURL:   getEnv("DATABASE_URL", "postgres://postgres:postgres@localhost:5432/runway?sslmode=disable"),
		Port:          getEnv("PORT", "8080"),
		HTTPTimeout:   30 * time.Second,
		ItunesBaseURL: getEnv("ITUNES_BASE_URL", "https://itunes.apple.com"),
	}
}

func getEnv(key, fallback string) string {
	if value, exists := os.LookupEnv(key); exists {
		return value
	}
	return fallback
}
