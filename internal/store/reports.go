package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// ErrNotFound tells that a stored report file does not exist or is expired.
var ErrNotFound = errors.New("not found")

// ClaimReportRun inserts a report_runs row with the status running. ok is
// false when the unique index blocks the insert.
func (s *Store) ClaimReportRun(ctx context.Context, plannedAt time.Time, kind string) (id int64, ok bool, err error) {
	err = s.DB.QueryRowContext(ctx, `
		INSERT INTO report_runs (planned_at, kind) VALUES ($1, $2)
		ON CONFLICT DO NOTHING
		RETURNING id`, plannedAt, kind).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, fmt.Errorf("claim report run: %w", err)
	}
	return id, true, nil
}

// ExpireReportFiles sets the two file columns to NULL on expired rows.
func (s *Store) ExpireReportFiles(ctx context.Context) error {
	_, err := s.DB.ExecContext(ctx, `
		UPDATE report_runs SET patch_plan_csv = NULL, findings_zip = NULL
		WHERE started_at < now() - interval '7 days'
		AND (patch_plan_csv IS NOT NULL OR findings_zip IS NOT NULL)`)
	if err != nil {
		return fmt.Errorf("expire report files: %w", err)
	}
	return nil
}

// SaveReportFiles stores the two files of a report run.
func (s *Store) SaveReportFiles(ctx context.Context, id int64, patchPlanCSV, findingsZip []byte) error {
	_, err := s.DB.ExecContext(ctx, `
		UPDATE report_runs SET patch_plan_csv = $2, findings_zip = $3 WHERE id = $1`,
		id, patchPlanCSV, findingsZip)
	if err != nil {
		return fmt.Errorf("save report files: %w", err)
	}
	return nil
}

// FinishReportRun sets the status, the error text and finished_at of a report run.
func (s *Store) FinishReportRun(ctx context.Context, id int64, status, errText string) error {
	_, err := s.DB.ExecContext(ctx, `
		UPDATE report_runs SET status = $2, error = $3, finished_at = now() WHERE id = $1`,
		id, status, errText)
	if err != nil {
		return fmt.Errorf("finish report run: %w", err)
	}
	return nil
}

// reportFileColumns maps a file name to its column.
var reportFileColumns = map[string]string{
	"patch-plan.csv": "patch_plan_csv",
	"findings.zip":   "findings_zip",
}

// ReportFile returns a stored file of a report run. name is patch-plan.csv or
// findings.zip. It returns ErrNotFound for another name, no row, a NULL file or
// an expired file.
func (s *Store) ReportFile(ctx context.Context, id int64, name string) ([]byte, error) {
	column, ok := reportFileColumns[name]
	if !ok {
		return nil, ErrNotFound
	}
	// column comes from the fixed map above, so it is safe in the query.
	var data []byte
	err := s.DB.QueryRowContext(ctx, `
		SELECT `+column+` FROM report_runs
		WHERE id = $1 AND started_at >= now() - interval '7 days'`, id).Scan(&data)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("read report file: %w", err)
	}
	if data == nil {
		return nil, ErrNotFound
	}
	return data, nil
}
