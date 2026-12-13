// Command server runs the fleetcheck HTTP API.
package main

import (
	"context"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/rs/zerolog/log"

	"github.com/mondoo-community/fleetcheck/internal/api"
	"github.com/mondoo-community/fleetcheck/internal/config"
	"github.com/mondoo-community/fleetcheck/internal/ingest"
	"github.com/mondoo-community/fleetcheck/internal/report"
	"github.com/mondoo-community/fleetcheck/internal/store"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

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

	reportCfg, err := report.LoadConfig()
	if err != nil {
		log.Fatal().Err(err).Msg("load report config")
	}
	runner := &report.Runner{
		Store:  s,
		Sender: report.SMTPSender{Addr: reportCfg.SMTPAddr},
		Config: reportCfg,
	}

	// report-now sends one report at once, also when the schedule is off.
	if len(os.Args) > 1 && os.Args[1] == "report-now" {
		if _, err := runner.Run(ctx, time.Now(), report.KindManual); err != nil {
			log.Fatal().Err(err).Msg("report-now")
		}
		log.Info().Msg("report sent")
		return
	}
	// main waits for the loop, so a run in a retry wait ends in the database.
	var loop sync.WaitGroup
	if reportCfg.Enabled {
		loop.Add(1)
		go func() {
			defer loop.Done()
			runner.Loop(ctx)
		}()
	}

	ing := ingest.New(s)
	handler := api.New(s, ing)

	srv := &http.Server{
		Addr:    cfg.Addr,
		Handler: handler,
	}

	go func() {
		<-ctx.Done()
		_ = srv.Close()
	}()

	log.Info().Str("addr", cfg.Addr).Msg("fleetcheck server listening")
	if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatal().Err(err).Msg("server failed")
	}
	loop.Wait()
}

func env(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}
