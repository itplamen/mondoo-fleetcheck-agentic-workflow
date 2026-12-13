# Slice 4: Fallback delivery

Plan: [PLAN.md](../../PLAN.md), slice 4.

## Goal

A short SMTP failure or a large zip file must not stop the Monday report. The server retries temporary SMTP
errors 3 times, after 1, 4 and 16 minutes, with jitter. When the report email fails, the server sends one
fallback email with the links to the stored files. The status `sent_fallback` and a metric show this result.

## Acceptance criteria

- **AC-1.** `report.IsTemporary` gives true only for the temporary errors of the contract.
- **AC-2.** After a temporary error, the runner waits and sends the report email again, 3 times or fewer.
  The waits are 1, 4 and 16 minutes, plus jitter. A successful retry ends the report run `sent`.
- **AC-3.** After a permanent error (for example the size rejection 552), the runner does not retry. It sends the
  fallback email. The report run ends `sent_fallback`.
- **AC-4.** When the 3rd retry also fails, the runner sends the fallback email. The report run ends `sent_fallback`.
- **AC-5.** When the fallback email fails, the runner does not retry it. The report run ends `failed`.
- **AC-6.** When a wait gives an error (for example a shutdown), the runner stops. It does not send the fallback
  email. The report run ends `failed`.

## Contract

**Package `report`**, new file `internal/report/retry.go`:
```go
// RetryDelays are the base waits before retry 1, 2 and 3.
var RetryDelays = []time.Duration{1 * time.Minute, 4 * time.Minute, 16 * time.Minute}
// IsTemporary: true for a temporary SMTP or network error. False for nil.
func IsTemporary(err error) bool
```
- `IsTemporary` gives false when `errors.Is(err, context.Canceled)` or `errors.Is(err, context.DeadlineExceeded)`.
  Reason: `context.DeadlineExceeded` also implements `net.Error`.
- Else it gives true when one of these is true. All other errors are permanent.
  - `errors.As` finds a `*textproto.Error` with `Code` 400 to 499.
  - `errors.As` finds a `net.Error` (for example a refused connection).
  - `errors.Is(err, io.EOF)` or `errors.Is(err, io.ErrUnexpectedEOF)` (the server closed the connection).
- Wait before retry `n`: `RetryDelays[n-1]` plus a random jitter in `[0, RetryDelays[n-1]/10)` (`math/rand/v2`).

**`Runner`** (`internal/report/runner.go`) gets one new field. `Run` and `Loop` keep their signatures.
```go
type Runner struct { Store *store.Store; Sender Sender; Config Config
    Sleep func(ctx context.Context, d time.Duration) error } // nil: a timer; returns ctx.Err() if ctx ends first
```
- Send order: report email; on a temporary error, `Sleep`, then the report email again (4 attempts or fewer).
  On a permanent error or after attempt 4: one fallback email. The fallback email has no retry.
- The `Sleep` error stops the send path at once. The run ends `failed` with the `Sleep` error.
- Fallback email: the `From` and `To` of the report email. Subject `Fleetcheck weekly report <Date> (links only)`.
  Body: the same `Body(Summary)` text as the report email. No attachments.

**Report run results** (`report_runs.status`, `TEXT`, so no migration):

| Result | `status` | `error` | Metric | `Run` returns |
|---|---|---|---|---|
| Report email sent | `sent` | `''` | `runs_total{result="sent"}` +1 | `true, nil` |
| Fallback email sent | `sent_fallback` | the last report email error | `runs_total{result="sent_fallback"}` +1 | `true, nil` |
| Fallback email fails, or `Sleep` error | `failed` | the last report email error and the fallback or `Sleep` error, joined | `runs_total{result="failed"}` +1 | `true`, error |

The stored files stay in all three results. `finished_at` is set in all three results.

**Metrics**: `fleetcheck_report_runs_total` gets the `result` value `sent_fallback`. No new metric.
`fleetcheck_report_run_duration_seconds` includes the waits. A run with a retry goes in the `+Inf` bucket.

## Implementation steps

1. `internal/report/retry.go`: add `RetryDelays`, `IsTemporary`, a default sleep with `time.NewTimer`, and the jitter.
2. `internal/report/runner.go`: add the field `Sleep`. Add the constant `statusSentFallback = "sent_fallback"`.
3. `internal/report/runner.go`, `makeAndSend`: move the `Send` call to a new `sendReport`. It does the retries
   and the fallback email, and gives the result status.
4. `internal/report/runner.go`, `Run`: write the result of the table. Log a warning with the error for each retry
   and for `sent_fallback`.
5. `internal/metrics/metrics.go`: change the `Help` text of `ReportRuns` to name `sent_fallback`.
6. `README.md`: document the retries, the fallback email and the status `sent_fallback`. Tell that `report-now`
   also retries, so it can wait 23 minutes or more. Ctrl+C stops it, and the report run ends `failed`.

## Test cases

All `Run` tests use `TestRunnerRun` setup (TC-7 data, `P` = 2026-12-07 07:00 UTC, `KindManual`). A fake `Sender`
returns the given errors in order, then nil, and records the messages. A fake `Sleep` records `d` and returns nil.
`451` means `&textproto.Error{Code: 451, Msg: "try later"}`. The slice 3 tests stay valid: `boom` is
permanent, so the fallback email also gets `boom`, and the run ends `failed`.

| TC | AC | Type | Given | Expected |
|---|---|---|---|---|
| TC-1 | AC-1 | unit | `IsTemporary` of: 421; 451; 452; `fmt.Errorf("send: %w", 451)`; `&net.OpError{Op: "dial", Err: errors.New("refused")}`; `fmt.Errorf("x: %w", io.EOF)`; 400; 499; 550; 552; 554; 399; 500; `errors.New("boom")`; `fmt.Errorf("x: %w", context.DeadlineExceeded)`; `context.Canceled`; nil | true for the first 8. false for the last 9 |
| TC-2 | AC-2 | integration | Errors: 451, 421 | 3 messages, each with 2 attachments. 2 waits: `[1m, 66s)`, `[4m, 264s)`. Status `sent`, `error` `''`. `runs_total{sent}` +1 |
| TC-3 | AC-3 | integration | Errors: 552 | 2 messages. No wait. Message 2: subject `Fleetcheck weekly report 2026-12-07 (links only)`, same `From` and `To`, 0 attachments, lines `Patch plan: <url>` and `All findings: <url>` with the run id. Status `sent_fallback`, `error` contains `552`. Files stored. `runs_total{sent_fallback}` +1. `Run` = `true, nil` |
| TC-4 | AC-3 | integration | Errors: 451, 550 | 3 messages. 1 wait. Message 3 has 0 attachments. Status `sent_fallback`, `error` contains `550` |
| TC-5 | AC-4 | integration | Errors: 451, 451, 451, 451 | 5 messages: 1 to 4 with 2 attachments, 5 with 0. 3 waits: `[1m, 66s)`, `[4m, 264s)`, `[16m, 1056s)`. Status `sent_fallback`, `error` contains `451`. `Run` = `true, nil` |
| TC-6 | AC-5 | integration | Errors: 552, 451 | 2 messages. No wait. Status `failed`. `error` contains `552` and `451`. `Run` gives an error. `runs_total{failed}` +1. Files stored |
| TC-7 | AC-6 | integration | Errors: 451. The fake `Sleep` returns `context.Canceled` | 1 message. 1 wait. Status `failed`, `error` contains `context canceled`. `Run` gives an error |
| TC-8 | AC-6 | integration | Errors: 451. `Sleep` nil (the default timer). The fake `Sender` cancels the `Run` context in its first call, then returns 451 | 1 message. Status `failed`, `error` contains `context canceled`. `Run` gives an error at once, with no real wait |

## Out of scope

- A report run that stops in `running` after a crash during a wait. The alert of PLAN.md finds it (slice 3 cut).
- A manual check with SMTP errors in Mailpit. The tests use a fake `Sender`.
- A metric for each retry, dashboard panels and alert rules.
- SMTP login, signed links and authentication (PLAN.md, "Not doing"; slice 3 cut).
- A check of the SMTP `SIZE` extension before the send. The server finds the size limit from the 552 reply.
