package config

import (
	"os"

	"github.com/rs/zerolog"
)

type Config struct {
	DatabaseURL string
	Addr        string
	ServerURL   string
}

func Load() (Config, error) {
	zerolog.SetGlobalLevel(logLevel())

	c := Config{
		DatabaseURL: env("FLEETCHECK_DATABASE_URL", "postgres://fleetcheck:fleetcheck@localhost:5432/fleetcheck?sslmode=disable"),
		Addr:        env("FLEETCHECK_ADDR", ":8080"),
		ServerURL:   env("FLEETCHECK_SERVER_URL", "http://localhost:8080"),
	}
	return c, nil
}

// logLevel reads the desired log verbosity from the environment, defaulting
// to info so routine debug detail stays out of the terminal unless someone
// opts in.
func logLevel() zerolog.Level {
	lvl, err := zerolog.ParseLevel(env("FLEETCHECK_LOG_LEVEL", "info"))
	if err != nil {
		return zerolog.InfoLevel
	}
	return lvl
}

func env(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}
