package seed

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/mondoo-community/fleetcheck/internal/ingest"
)

// submitter posts batches of generated scan reports to a running fleetcheck
// server, standing in for the reporting agents that would submit them in
// production.
type submitter struct {
	client  *http.Client
	baseURL string
}

func newSubmitter(baseURL string) *submitter {
	return &submitter{
		client:  &http.Client{Timeout: 30 * time.Second},
		baseURL: baseURL,
	}
}

// submit POSTs reports to the server's scan ingest endpoint.
func (s *submitter) submit(ctx context.Context, reports []ingest.Report) error {
	body, err := json.Marshal(reports)
	if err != nil {
		return fmt.Errorf("marshal reports: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.baseURL+"/v1/scans", bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("build request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := s.client.Do(req)
	if err != nil {
		return fmt.Errorf("POST %s/v1/scans: %w (is the fleetcheck server running?)", s.baseURL, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusAccepted {
		return fmt.Errorf("POST %s/v1/scans: unexpected status %s", s.baseURL, resp.Status)
	}
	return nil
}
