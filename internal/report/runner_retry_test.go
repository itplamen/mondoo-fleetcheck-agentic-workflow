package report

import (
	"context"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/mondoo-community/fleetcheck/internal/store"
	"github.com/mondoo-community/fleetcheck/internal/testdb"
)

// runTimeout is the longest time that one Run may take in TestRunnerRunRetry.
// A real retry wait (1 minute or more) makes the test fail fast.
const runTimeout = 10 * time.Second

// seqSender records the messages. Send returns errs in order, then nil.
// When cancel is not nil, the first Send calls it before it returns.
type seqSender struct {
	msgs   []Message
	errs   []error
	cancel context.CancelFunc
}

func (f *seqSender) Send(ctx context.Context, m Message) error {
	f.msgs = append(f.msgs, m)
	if len(f.msgs) == 1 && f.cancel != nil {
		f.cancel()
	}
	if n := len(f.msgs); n <= len(f.errs) {
		return f.errs[n-1]
	}
	return nil
}

// fakeSleep records the waits and returns err. It does not wait.
type fakeSleep struct {
	waits []time.Duration
	err   error
}

func (f *fakeSleep) Sleep(ctx context.Context, d time.Duration) error {
	f.waits = append(f.waits, d)
	return f.err
}

// retryOutcome is the result of one Run in TestRunnerRunRetry.
type retryOutcome struct {
	ran   bool
	err   error
	msgs  []Message
	waits []time.Duration
	run   runRow
	// delta is the change of fleetcheck_report_runs_total for each result.
	delta map[string]float64
}

// checkMessages checks the number of messages and the number of attachments
// of each message.
func checkMessages(t *testing.T, msgs []Message, wantAttachments []int) {
	t.Helper()
	if len(msgs) != len(wantAttachments) {
		t.Fatalf("sent %d messages, want %d", len(msgs), len(wantAttachments))
	}
	for i, m := range msgs {
		if got := len(m.Attachments); got != wantAttachments[i] {
			t.Errorf("message %d has %d attachments, want %d", i+1, got, wantAttachments[i])
		}
	}
}

// checkWaits checks that wait n is in [base, base + base/10) for each base.
func checkWaits(t *testing.T, waits []time.Duration, bases []time.Duration) {
	t.Helper()
	if len(waits) != len(bases) {
		t.Fatalf("got %d waits %v, want %d", len(waits), waits, len(bases))
	}
	for i, b := range bases {
		if waits[i] < b || waits[i] >= b+b/10 {
			t.Errorf("wait %d = %v, want in [%v, %v)", i+1, waits[i], b, b+b/10)
		}
	}
}

// checkRun checks the status of the run, that finished_at is set and that
// the error text contains each part.
func checkRun(t *testing.T, run runRow, status string, errParts ...string) {
	t.Helper()
	if run.status != status {
		t.Errorf("status = %q, want %q", run.status, status)
	}
	if !run.finished {
		t.Errorf("finished_at is NULL, want a time")
	}
	for _, part := range errParts {
		if !strings.Contains(run.errText, part) {
			t.Errorf("error = %q, want a text that contains %q", run.errText, part)
		}
	}
}

// checkFilesStored checks that the run has the two stored files.
func checkFilesStored(t *testing.T, run runRow) {
	t.Helper()
	if !run.hasPatchPlan || !run.hasFindingsZip {
		t.Errorf("stored files (patch_plan_csv, findings_zip) present = (%v, %v), want (true, true)", run.hasPatchPlan, run.hasFindingsZip)
	}
}

// checkRunResult checks the return values of Run. wantErr tells if Run must
// give an error.
func checkRunResult(t *testing.T, o retryOutcome, wantErr bool) {
	t.Helper()
	if !o.ran {
		t.Errorf("Run ran = false, want true")
	}
	if wantErr && o.err == nil {
		t.Errorf("Run error = nil, want an error")
	}
	if !wantErr && o.err != nil {
		t.Errorf("Run error = %v, want nil", o.err)
	}
}

// checkDelta checks that runs_total{result} changed by 1.
func checkDelta(t *testing.T, o retryOutcome, result string) {
	t.Helper()
	if got := o.delta[result]; got != 1 {
		t.Errorf("%s{result=%q} changed by %v, want 1", runsTotalMetric, result, got)
	}
}

func TestRunnerRunRetry(t *testing.T) {
	// P is the planned time of the runs.
	p := time.Date(2026, 12, 7, 7, 0, 0, 0, time.UTC)
	cfg := Config{
		Enabled:         true,
		Schedule:        Schedule{Day: time.Monday, Hour: 7, Minute: 0, Location: time.UTC},
		To:              []string{"lead@northwind.example"},
		From:            "fleetcheck@localhost",
		SMTPAddr:        "localhost:1025",
		PublicURL:       "http://localhost:8080",
		ProductionSpace: "space-1",
	}
	results := []string{"sent", "sent_fallback", "failed"}

	cases := []struct {
		name     string
		sendErrs []error
		sleepErr error
		// defaultSleep leaves Runner.Sleep nil (the default timer).
		defaultSleep bool
		// cancelInSend makes the first Send cancel the Run context.
		cancelInSend bool
		check        func(t *testing.T, o retryOutcome)
	}{
		{
			name:     "TC-2 errors 451, 421 retry 2 times and end sent",
			sendErrs: []error{err451(), smtpErr(421, "service not available")},
			check: func(t *testing.T, o retryOutcome) {
				checkMessages(t, o.msgs, []int{2, 2, 2})
				checkWaits(t, o.waits, []time.Duration{1 * time.Minute, 4 * time.Minute})
				checkRun(t, o.run, "sent")
				if o.run.errText != "" {
					t.Errorf("error = %q, want %q", o.run.errText, "")
				}
				checkDelta(t, o, "sent")
				checkRunResult(t, o, false)
			},
		},
		{
			name:     "TC-3 error 552 sends the fallback email at once and ends sent_fallback",
			sendErrs: []error{smtpErr(552, "message size exceeds limit")},
			check: func(t *testing.T, o retryOutcome) {
				checkMessages(t, o.msgs, []int{2, 0})
				checkWaits(t, o.waits, nil)

				report, fallback := o.msgs[0], o.msgs[1]
				if want := "Fleetcheck weekly report 2026-12-07 (links only)"; fallback.Subject != want {
					t.Errorf("message 2 Subject = %q, want %q", fallback.Subject, want)
				}
				if fallback.From != report.From || fallback.From != cfg.From {
					t.Errorf("message 2 From = %q, want %q (the From of message 1 %q)", fallback.From, cfg.From, report.From)
				}
				if !reflect.DeepEqual(fallback.To, report.To) || !reflect.DeepEqual(fallback.To, cfg.To) {
					t.Errorf("message 2 To = %q, want %q (the To of message 1 %q)", fallback.To, cfg.To, report.To)
				}
				base := cfg.PublicURL + "/v1/reports/" + strconv.FormatInt(o.run.id, 10) + "/"
				for _, line := range []string{
					"Patch plan: " + base + "patch-plan.csv",
					"All findings: " + base + "findings.zip",
				} {
					if !hasLine(fallback.Body, line) {
						t.Errorf("message 2 Body has no line %q; body:\n%s", line, fallback.Body)
					}
				}
				if fallback.Body != report.Body {
					t.Errorf("message 2 Body is not the Body of message 1;\nmessage 2:\n%s\nmessage 1:\n%s", fallback.Body, report.Body)
				}

				checkRun(t, o.run, "sent_fallback", "552")
				checkFilesStored(t, o.run)
				checkDelta(t, o, "sent_fallback")
				checkRunResult(t, o, false)
			},
		},
		{
			name:     "TC-4 errors 451, 550 retry 1 time, then send the fallback email and end sent_fallback",
			sendErrs: []error{err451(), smtpErr(550, "mailbox unavailable")},
			check: func(t *testing.T, o retryOutcome) {
				checkMessages(t, o.msgs, []int{2, 2, 0})
				if len(o.waits) != 1 {
					t.Errorf("got %d waits %v, want 1", len(o.waits), o.waits)
				}
				checkRun(t, o.run, "sent_fallback", "550")
			},
		},
		{
			name:     "TC-5 errors 451 four times retry 3 times, then send the fallback email and end sent_fallback",
			sendErrs: []error{err451(), err451(), err451(), err451()},
			check: func(t *testing.T, o retryOutcome) {
				checkMessages(t, o.msgs, []int{2, 2, 2, 2, 0})
				checkWaits(t, o.waits, []time.Duration{1 * time.Minute, 4 * time.Minute, 16 * time.Minute})
				checkRun(t, o.run, "sent_fallback", "451")
				checkRunResult(t, o, false)
			},
		},
		{
			name:     "TC-6 errors 552, 451 fail the fallback email with no retry and end failed",
			sendErrs: []error{smtpErr(552, "message size exceeds limit"), err451()},
			check: func(t *testing.T, o retryOutcome) {
				checkMessages(t, o.msgs, []int{2, 0})
				checkWaits(t, o.waits, nil)
				checkRun(t, o.run, "failed", "552", "451")
				checkRunResult(t, o, true)
				checkDelta(t, o, "failed")
				checkFilesStored(t, o.run)
			},
		},
		{
			name:     "TC-7 error 451 and Sleep error context.Canceled stop the run with failed and no fallback email",
			sendErrs: []error{err451()},
			sleepErr: context.Canceled,
			check: func(t *testing.T, o retryOutcome) {
				checkMessages(t, o.msgs, []int{2})
				if len(o.waits) != 1 {
					t.Errorf("got %d waits %v, want 1", len(o.waits), o.waits)
				}
				checkRun(t, o.run, "failed", "context canceled")
				checkRunResult(t, o, true)
			},
		},
		{
			name:         "TC-8 error 451 and a Run context cancelled in the first Send stop the default timer at once with failed",
			sendErrs:     []error{err451()},
			defaultSleep: true,
			cancelInSend: true,
			check: func(t *testing.T, o retryOutcome) {
				// "At once, with no real wait": the run loop stops the test
				// when Run takes runTimeout or more.
				checkMessages(t, o.msgs, []int{2})
				checkRun(t, o.run, "failed", "context canceled")
				checkRunResult(t, o, true)
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := testdb.Open(t)
			testdb.InsertSpaces(t, s, "space-1", "space-2")
			insertTC7Data(t, s)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			sender := &seqSender{errs: tc.sendErrs}
			if tc.cancelInSend {
				sender.cancel = cancel
			}
			sleep := &fakeSleep{err: tc.sleepErr}
			r := &Runner{Store: s, Sender: sender, Config: cfg}
			if !tc.defaultSleep {
				r.Sleep = sleep.Sleep
			}

			before := make(map[string]float64)
			for _, res := range results {
				before[res] = runsTotal(t, res)
			}
			type runResult struct {
				ran bool
				err error
			}
			done := make(chan runResult, 1)
			go func() {
				ran, err := r.Run(ctx, p, KindManual)
				done <- runResult{ran, err}
			}()
			var got runResult
			select {
			case got = <-done:
			case <-time.After(runTimeout):
				t.Fatalf("Run did not return in %v; it must not wait for real", runTimeout)
			}
			o := retryOutcome{ran: got.ran, err: got.err, msgs: sender.msgs, waits: sleep.waits, delta: make(map[string]float64)}
			for _, res := range results {
				o.delta[res] = runsTotal(t, res) - before[res]
			}
			o.run = oneManualRun(t, s)
			tc.check(t, o)
		})
	}
}

// oneManualRun gives the only manual report run, or stops the test.
func oneManualRun(t *testing.T, s *store.Store) runRow {
	t.Helper()
	runs := reportRuns(t, s, `kind = 'manual'`)
	if len(runs) != 1 {
		t.Fatalf("got %d manual report runs, want 1", len(runs))
	}
	return runs[0]
}
