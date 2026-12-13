// Package metrics holds the service's Prometheus collectors.
package metrics

import "github.com/prometheus/client_golang/prometheus"

var (
	ScansReceived = prometheus.NewCounter(prometheus.CounterOpts{
		Name: "fleetcheck_scans_received_total",
		Help: "Scan reports accepted.",
	})
	FindingsQueryDuration = prometheus.NewHistogram(prometheus.HistogramOpts{
		Name:    "fleetcheck_findings_query_duration_seconds",
		Help:    "Time to serve GET /v1/findings.",
		Buckets: prometheus.DefBuckets,
	})
	ReportRuns = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "fleetcheck_report_runs_total",
		Help: "Report runs that ended, by result (sent, sent_fallback or failed).",
	}, []string{"result"})
	ReportRunDuration = prometheus.NewHistogram(prometheus.HistogramOpts{
		Name:    "fleetcheck_report_run_duration_seconds",
		Help:    "Time of one report run.",
		Buckets: prometheus.DefBuckets,
	})
	ReportZipBytes = prometheus.NewGauge(prometheus.GaugeOpts{
		Name: "fleetcheck_report_zip_bytes",
		Help: "Size of the findings zip file of the last report run.",
	})
	ReportDownloads = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "fleetcheck_report_downloads_total",
		Help: "Report files served, by file name.",
	}, []string{"file"})
)

func init() {
	prometheus.MustRegister(ScansReceived, FindingsQueryDuration,
		ReportRuns, ReportRunDuration, ReportZipBytes, ReportDownloads)
}
