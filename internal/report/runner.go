package report

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/rs/zerolog/log"

	"github.com/mondoo-community/fleetcheck/internal/metrics"
	"github.com/mondoo-community/fleetcheck/internal/patchplan"
	"github.com/mondoo-community/fleetcheck/internal/store"
)

// The kinds of a report run.
const KindSchedule, KindManual = "schedule", "manual"

// The statuses of a report run that has ended.
const (
	statusSent         = "sent"
	statusSentFallback = "sent_fallback"
	statusFailed       = "failed"
)

// The names of the two report files.
const (
	patchPlanFile = "patch-plan.csv"
	findingsFile  = "findings.zip"
)

// Runner makes and sends the report.
type Runner struct {
	Store  *store.Store
	Sender Sender
	Config Config
	// Sleep waits d before a retry. nil: a timer. It returns ctx.Err() if ctx
	// ends first.
	Sleep func(ctx context.Context, d time.Duration) error
}

// Run makes the report for plannedAt, stores the two files and sends the
// email. ran is false when another run has the same scheduled planned time.
func (r *Runner) Run(ctx context.Context, plannedAt time.Time, kind string) (ran bool, err error) {
	id, claimed, err := r.Store.ClaimReportRun(ctx, plannedAt, kind)
	if err != nil {
		return false, err
	}
	if !claimed {
		return false, nil
	}

	start := time.Now()
	status, runErr := r.makeAndSend(ctx, id, plannedAt)
	metrics.ReportRunDuration.Observe(time.Since(start).Seconds())

	errText := ""
	if runErr != nil {
		errText = runErr.Error()
	}
	// The run must end in the database also when ctx is done.
	finishCtx := context.WithoutCancel(ctx)
	finishErr := r.Store.FinishReportRun(finishCtx, id, status, errText)
	if status == statusFailed {
		metrics.ReportRuns.WithLabelValues(statusFailed).Inc()
		return true, errors.Join(runErr, finishErr)
	}
	if status == statusSentFallback {
		log.Warn().Err(runErr).Time("planned_at", plannedAt).Msg("report email failed, fallback email sent")
	}
	if finishErr != nil {
		return true, finishErr
	}
	metrics.ReportRuns.WithLabelValues(status).Inc()
	return true, nil
}

// makeAndSend makes the two files of the claimed run id, stores them and sends
// the email. It gives the status of the run, and the error that the table of
// Run needs (see sendReport).
func (r *Runner) makeAndSend(ctx context.Context, id int64, plannedAt time.Time) (string, error) {
	if err := r.Store.ExpireReportFiles(ctx); err != nil {
		return statusFailed, err
	}
	findings, err := r.Store.ListAllFindings(ctx)
	if err != nil {
		return statusFailed, fmt.Errorf("list findings: %w", err)
	}
	actions := patchplan.Build(findings, r.Config.ProductionSpace)

	var planCSV, zipFile bytes.Buffer
	if err := patchplan.WriteCSV(&planCSV, actions); err != nil {
		return statusFailed, fmt.Errorf("write patch plan: %w", err)
	}
	if err := WriteFindingsZip(&zipFile, findings); err != nil {
		return statusFailed, fmt.Errorf("write findings zip: %w", err)
	}
	metrics.ReportZipBytes.Set(float64(zipFile.Len()))

	if err := r.Store.SaveReportFiles(ctx, id, planCSV.Bytes(), zipFile.Bytes()); err != nil {
		return statusFailed, err
	}

	date := plannedAt.In(r.Config.Schedule.Location).Format("2006-01-02")
	base := strings.TrimRight(r.Config.PublicURL, "/") + fmt.Sprintf("/v1/reports/%d/", id)
	body := Body(Summary{
		Date:         date,
		Actions:      actions,
		Findings:     len(findings),
		Assets:       countAssets(findings),
		PatchPlanURL: base + patchPlanFile,
		FindingsURL:  base + findingsFile,
	})
	report := Message{
		From:    r.Config.From,
		To:      r.Config.To,
		Subject: "Fleetcheck weekly report " + date,
		Body:    body,
		Attachments: []Attachment{
			{Name: patchPlanFile, ContentType: "text/csv; charset=utf-8", Data: planCSV.Bytes()},
			{Name: findingsFile, ContentType: "application/zip", Data: zipFile.Bytes()},
		},
	}
	fallback := Message{
		From:    report.From,
		To:      report.To,
		Subject: report.Subject + " (links only)",
		Body:    body,
	}
	return r.sendReport(ctx, report, fallback)
}

// sendReport sends the report email. It retries a temporary error after each
// wait of RetryDelays. After a permanent error, or after the last retry, it
// sends the fallback email once. It gives the status of the run. For
// statusSentFallback, err is the last error of the report email.
func (r *Runner) sendReport(ctx context.Context, report, fallback Message) (status string, err error) {
	sleep := r.Sleep
	if sleep == nil {
		sleep = sleepTimer
	}
	var sendErr error
	for retry := 0; ; retry++ {
		if sendErr = r.Sender.Send(ctx, report); sendErr == nil {
			return statusSent, nil
		}
		sendErr = fmt.Errorf("send report: %w", sendErr)
		if !IsTemporary(sendErr) || retry == len(RetryDelays) {
			break
		}
		wait := retryDelay(retry + 1)
		log.Warn().Err(sendErr).Int("retry", retry+1).Dur("wait", wait).Msg("report email failed, retry later")
		if err := sleep(ctx, wait); err != nil {
			return statusFailed, errors.Join(sendErr, fmt.Errorf("wait before retry %d: %w", retry+1, err))
		}
	}
	if err := r.Sender.Send(ctx, fallback); err != nil {
		return statusFailed, errors.Join(sendErr, fmt.Errorf("send fallback: %w", err))
	}
	return statusSentFallback, sendErr
}

// countAssets gives the number of distinct assets that have a finding.
func countAssets(findings []store.Finding) int {
	assets := make(map[string]struct{})
	for _, f := range findings {
		assets[f.AssetID] = struct{}{}
	}
	return len(assets)
}

// Loop calls Due at start and each minute, and runs the scheduled report when
// it is due. It stops when ctx is done.
func (r *Runner) Loop(ctx context.Context) {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for {
		if plannedAt, ok := r.Config.Schedule.Due(time.Now()); ok {
			ran, err := r.Run(ctx, plannedAt, KindSchedule)
			if err != nil {
				log.Error().Err(err).Time("planned_at", plannedAt).Msg("weekly report failed")
			} else if ran {
				log.Info().Time("planned_at", plannedAt).Msg("weekly report sent")
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
