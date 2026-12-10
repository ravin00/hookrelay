// Package config loads runtime configuration from the environment only.
// No flags, no files: 12-factor style.
package config

import (
	"fmt"
	"os"
)

type Config struct {
	DatabaseURL string // required
	LogLevel    string // optional: debug|info|warn|error (default info)
}

// Load reads and validates the environment, failing fast with a clear message.
func Load() (Config, error) {
	c := Config{
		DatabaseURL: os.Getenv("DATABASE_URL"),
		LogLevel:    os.Getenv("LOG_LEVEL"),
	}
	if c.DatabaseURL == "" {
		return Config{}, fmt.Errorf("config: DATABASE_URL is required")
	}
	if c.LogLevel == "" {
		c.LogLevel = "info"
	}
	return c, nil
}
