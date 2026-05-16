package config

import (
	"os"
	"time"
)

// Config holds all flat, read-only environment settings for the app runtime.
type Config struct {
	DatabaseURL string
	Port        string
	HTTPTimeout time.Duration
}

// Load reads values from the environment and constructs the Config state.
func Load() *Config {
	return &Config{
		DatabaseURL: getEnv("DATABASE_URL", "postgres://postgres:postgres@localhost:5432/runway?sslmode=disable"),
		Port:        getEnv("PORT", "8080"),
		HTTPTimeout: 30 * time.Second,
	}
}

func getEnv(key, fallback string) string {
	if value, exists := os.LookupEnv(key); exists {
		return value
	}
	return fallback
}
