package api

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"path/filepath"
	"strconv"
	"time"

	"github.com/rs/zerolog/log"

	"github.com/mondoo-community/fleetcheck/internal/ingest"
	"github.com/mondoo-community/fleetcheck/internal/metrics"
	"github.com/mondoo-community/fleetcheck/internal/patchplan"
	"github.com/mondoo-community/fleetcheck/internal/store"
)

// handleScans decodes a batch of scan reports and hands them to the ingestor.
func (s *server) handleScans(w http.ResponseWriter, r *http.Request) {
	var reports []ingest.Report
	if err := json.NewDecoder(r.Body).Decode(&reports); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}

	if err := s.ingest.Ingest(r.Context(), reports); err != nil {
		log.Error().Err(err).Msg("ingest scan reports")
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusAccepted)
	json.NewEncoder(w).Encode(map[string]int{"accepted": len(reports)})
}

// handleAssets lists the assets belonging to a space.
func (s *server) handleAssets(w http.ResponseWriter, r *http.Request) {
	spaceID := r.URL.Query().Get("space")

	assets, err := s.store.ListAssets(r.Context(), spaceID)
	if err != nil {
		log.Error().Err(err).Msg("list assets")
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}
	if assets == nil {
		assets = []store.Asset{}
	}

	writeJSON(w, assets)
}

// handleFindings lists every vulnerable package installed on any asset in a
// space.
func (s *server) handleFindings(w http.ResponseWriter, r *http.Request) {
	spaceID := r.URL.Query().Get("space")

	start := time.Now()
	findings, err := s.store.ListFindings(r.Context(), spaceID)
	metrics.FindingsQueryDuration.Observe(time.Since(start).Seconds())
	if err != nil {
		log.Error().Err(err).Msg("list findings")
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}
	if findings == nil {
		findings = []store.Finding{}
	}

	writeJSON(w, findings)
}

// handleRemediation returns the patch plan of all spaces as JSON or CSV.
func (s *server) handleRemediation(w http.ResponseWriter, r *http.Request) {
	format := r.URL.Query().Get("format")
	if format != "" && format != "json" && format != "csv" {
		http.Error(w, "invalid format", http.StatusBadRequest)
		return
	}

	findings, err := s.store.ListAllFindings(r.Context())
	if err != nil {
		log.Error().Err(err).Msg("list all findings")
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}
	actions := patchplan.Build(findings, s.productionSpace)

	if format != "csv" {
		writeJSON(w, actions)
		return
	}

	var buf bytes.Buffer
	if err := patchplan.WriteCSV(&buf, actions); err != nil {
		log.Error().Err(err).Msg("write patch plan csv")
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="patch-plan.csv"`)
	if _, err := w.Write(buf.Bytes()); err != nil {
		log.Error().Err(err).Msg("write csv response")
	}
}

// reportContentTypes maps the name of a report file to its content type.
var reportContentTypes = map[string]string{
	"patch-plan.csv": "text/csv; charset=utf-8",
	"findings.zip":   "application/zip",
}

// handleReportFile returns a stored file of a report run, for 7 days.
func (s *server) handleReportFile(w http.ResponseWriter, r *http.Request) {
	file := r.PathValue("file")
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	contentType, known := reportContentTypes[file]
	if err != nil || !known {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}

	data, err := s.store.ReportFile(r.Context(), id, file)
	if errors.Is(err, store.ErrNotFound) {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	if err != nil {
		log.Error().Err(err).Msg("read report file")
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Disposition", `attachment; filename="`+file+`"`)
	if _, err := w.Write(data); err != nil {
		log.Error().Err(err).Msg("write report file response")
		return
	}
	metrics.ReportDownloads.WithLabelValues(file).Inc()
}

// handleIndex serves the findings web page.
func (s *server) handleIndex(w http.ResponseWriter, r *http.Request) {
	http.ServeFile(w, r, filepath.Join(s.webDir, "index.html"))
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(v); err != nil {
		log.Error().Err(err).Msg("encode json response")
	}
}
