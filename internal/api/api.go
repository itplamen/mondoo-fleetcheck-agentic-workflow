// Package api wires up the fleetcheck HTTP surface: scan ingest, asset and
// finding queries, Prometheus metrics, and the findings web page.
package api

import (
	"net/http"
	"os"

	"github.com/prometheus/client_golang/prometheus/promhttp"

	"github.com/mondoo-community/fleetcheck/internal/ingest"
	"github.com/mondoo-community/fleetcheck/internal/store"
)

// server holds the dependencies shared by the HTTP handlers.
type server struct {
	store  *store.Store
	ingest *ingest.Ingestor
	webDir string
	// productionSpace is the space that the patch plan counts as production.
	productionSpace string
}

// New builds the HTTP handler serving the fleetcheck API and web page.
func New(s *store.Store, ing *ingest.Ingestor) http.Handler {
	srv := &server{
		store:  s,
		ingest: ing,
		webDir: env("FLEETCHECK_WEB_DIR", "web"),

		productionSpace: env("FLEETCHECK_PRODUCTION_SPACE", "space-1"),
	}

	mux := http.NewServeMux()
	mux.HandleFunc("POST /v1/scans", srv.handleScans)
	mux.HandleFunc("GET /v1/assets", srv.handleAssets)
	mux.HandleFunc("GET /v1/findings", srv.handleFindings)
	mux.HandleFunc("GET /v1/remediation", srv.handleRemediation)
	mux.HandleFunc("GET /v1/reports/{id}/{file}", srv.handleReportFile)
	mux.Handle("GET /metrics", promhttp.Handler())
	mux.HandleFunc("GET /", srv.handleIndex)

	return mux
}

func env(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}
