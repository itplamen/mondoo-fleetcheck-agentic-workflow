// Command seed populates the fleetcheck database with sample assets,
// packages, and advisories.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"

	"github.com/rs/zerolog/log"

	"github.com/mondoo-community/fleetcheck/internal/config"
	"github.com/mondoo-community/fleetcheck/internal/seed"
	"github.com/mondoo-community/fleetcheck/internal/store"
)

const (
	smallCount = 500
	largeCount = 40000
)

func main() {
	small := flag.Bool("small", false, "seed a small fleet (500 reports)")
	large := flag.Bool("large", false, "seed a large fleet (40000 reports)")
	flag.Parse()

	n := smallCount
	if *large {
		n = largeCount
	} else if *small {
		n = smallCount
	}

	ctx := context.Background()

	cfg, err := config.Load()
	if err != nil {
		log.Fatal().Err(err).Msg("load config")
	}

	s, err := store.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Fatal().Err(err).Msg("open store")
	}
	defer s.Close()

	migrationsDir := env("FLEETCHECK_MIGRATIONS_DIR", "migrations")
	if err := s.Migrate(ctx, migrationsDir); err != nil {
		log.Fatal().Err(err).Msg("apply migrations")
	}

	if err := seed.Run(ctx, s, cfg.ServerURL, n); err != nil {
		log.Fatal().Err(err).Msg("seed database")
	}

	fmt.Printf("seeded %d reports\n", n)
}

func env(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}
