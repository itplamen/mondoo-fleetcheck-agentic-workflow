# Slice 3: Weekly email

Plan: [PLAN.md](../../PLAN.md), slice 3.

## Goal

The security lead of Northwind gets the report each Monday, and does not export the findings by hand. The server
makes the patch plan and a zip file of all findings, keeps them for 7 days, and sends one email with the 5 most
important actions, the totals, the two files and links to them. `FLEETCHECK_REPORT_ENABLED` starts the schedule.

## Acceptance criteria

- **AC-1.** `Schedule.Due` gives the planned time and `ok` with the schedule rule of the contract.
- **AC-2.** `report.LoadConfig` reads the variables of the contract, with their defaults. A bad value gives an error.
- **AC-3.** `report.Body` gives the totals, the first 5 actions and the two links.
- **AC-4.** `report.Encode` gives a MIME message with the body and the two attachments.
- **AC-5.** `report.WriteFindingsZip` writes a zip file with one CSV file of all findings.
- **AC-6.** `Runner.Run` stores the two files, sends one email, and sets the status `sent`.
- **AC-7.** Only one scheduled report run starts for each planned time. Manual report runs always start.
- **AC-8.** Each report run clears the files of the report runs that started more than 7 days ago.
- **AC-9.** A send error sets the status `failed`. The stored files stay.
- **AC-10.** `GET /v1/reports/{id}/{file}` returns a stored file for 7 days, then 404.

## Contract

**Database** `migrations/002_report_runs.sql` (`IF NOT EXISTS` on all objects). Table `report_runs`: `id BIGSERIAL
PRIMARY KEY`, `planned_at TIMESTAMPTZ NOT NULL`, `kind TEXT NOT NULL` (`schedule`, `manual`), `status TEXT NOT NULL
DEFAULT 'running'` (`running`, `sent`, `failed`), `error TEXT NOT NULL DEFAULT ''`, `started_at TIMESTAMPTZ NOT NULL
DEFAULT now()`, `finished_at TIMESTAMPTZ`, `patch_plan_csv BYTEA`, `findings_zip BYTEA`. Unique index
`report_runs_schedule_idx` on `(planned_at) WHERE kind = 'schedule'`. Expired: `started_at < now() - interval '7 days'`.

**Package `store`** (`internal/store/reports.go`):
- `ClaimReportRun(ctx context.Context, plannedAt time.Time, kind string) (id int64, ok bool, err error)`.
  `ok` is false when the unique index blocks the insert (`ON CONFLICT DO NOTHING`).
- `ExpireReportFiles(ctx context.Context) error` sets the two file columns to NULL on expired rows.
  `SaveReportFiles(ctx context.Context, id int64, patchPlanCSV, findingsZip []byte) error`.
- `FinishReportRun(ctx context.Context, id int64, status, errText string) error` also sets `finished_at`.
- `ReportFile(ctx context.Context, id int64, name string) ([]byte, error)`, `name` `patch-plan.csv` or `findings.zip`.
  New `var ErrNotFound = errors.New("not found")` for another name, no row, a NULL file or an expired file.

**Package `report`** (new, `internal/report`). It imports `time/tzdata`, so the image has the zones.
```go
const KindSchedule, KindManual = "schedule", "manual"
type Schedule struct { Day time.Weekday; Hour, Minute int; Location *time.Location }
// Due: plannedAt is the latest Day at Hour:Minute in Location, at or before now. ok: now - plannedAt < 2h.
func (s Schedule) Due(now time.Time) (plannedAt time.Time, ok bool)
type Config struct { Enabled bool; Schedule Schedule; To []string; From, SMTPAddr, PublicURL, ProductionSpace string }
func LoadConfig() (Config, error)
type Summary struct { Date string; Actions []patchplan.Action; Findings, Assets int; PatchPlanURL, FindingsURL string }
func Body(s Summary) string
type Attachment struct { Name, ContentType string; Data []byte }
type Message struct { From string; To []string; Subject, Body string; Attachments []Attachment }
func Encode(m Message) ([]byte, error)
type Sender interface { Send(ctx context.Context, m Message) error }
type SMTPSender struct { Addr string } // Send uses smtp.SendMail with no auth (nil)
func WriteFindingsZip(w io.Writer, findings []store.Finding) error
type Runner struct { Store *store.Store; Sender Sender; Config Config }
func (r *Runner) Run(ctx context.Context, plannedAt time.Time, kind string) (ran bool, err error)
func (r *Runner) Loop(ctx context.Context) // calls Due at start and each minute; Run(KindSchedule) when ok
```
- `Date` is `plannedAt` in `Location`, format `2006-01-02`. Subject: `Fleetcheck weekly report <Date>`. Links:
  `<PublicURL>/v1/reports/<id>/<file>`. Files: `patch-plan.csv` (`text/csv; charset=utf-8`), `findings.zip` (`application/zip`).
- `Body` lines: `Fleetcheck weekly report <Date>`; empty; `Totals: <len(Actions)> actions, <Findings> findings,
  <Assets> assets.`; empty; `Top actions:`; for each of the first 5 actions `<Rank>. <PackageName> <TargetVersion>:
  CVSS <MaxCVSS, 1 decimal>, <ProductionAssets> production assets, <Assets> assets` (no actions: `No findings.`);
  empty; `Patch plan: <PatchPlanURL>`; `All findings: <FindingsURL>`; `The files are available for 7 days.`
- `Encode`: headers `From`, `To` (comma list), `Subject`, `Date`, `MIME-Version: 1.0`, `multipart/mixed`. Part 1:
  `text/plain; charset=utf-8`, quoted-printable. Attachments: base64, `Content-Disposition: attachment; filename="<Name>"`.
- `WriteFindingsZip`: one entry `findings.csv`. Header `AssetID,SpaceID,AssetName,CVEID,PackageName,PackageVersion,
  FixedVersion,Severity,CVSS`, then one row per finding, in slice order. `CVSS`: one decimal. `GuardCell` on all cells.
- `Run` order: `ClaimReportRun` (not claimed: return `false, nil`), `ExpireReportFiles`, `ListAllFindings`, `Build`,
  `WriteCSV`, `WriteFindingsZip`, `SaveReportFiles`, `Send`, `FinishReportRun`. An error after the claim: status `failed`, error text in `error`, `Run` returns the error.

**HTTP** `GET /v1/reports/{id}/{file}`: 200 with the content type of the file and `Content-Disposition:
attachment; filename="<file>"`. 404 `not found`: bad `id`, bad `file` or `ErrNotFound`. 500: database error.

**Configuration** (`report.LoadConfig`; error conditions in brackets): `FLEETCHECK_REPORT_ENABLED` `false` (`strconv.ParseBool`
fails; `true` with no `To`); `FLEETCHECK_REPORT_DAY` `Monday` (not an English weekday name, case-insensitive);
`FLEETCHECK_REPORT_TIME` `07:00` (not `HH:MM`, 24-hour); `FLEETCHECK_REPORT_TIMEZONE` `UTC` (`time.LoadLocation` fails);
`FLEETCHECK_REPORT_TO` empty (comma list; trim spaces, drop empty items); `FLEETCHECK_REPORT_FROM` `fleetcheck@localhost`;
`FLEETCHECK_SMTP_ADDR` `localhost:1025`; `FLEETCHECK_PUBLIC_URL` `http://localhost:8080`; `FLEETCHECK_PRODUCTION_SPACE` `space-1`.

**Metrics** (`internal/metrics`): `fleetcheck_report_runs_total` (counter, label `result`: `sent`, `failed`),
`fleetcheck_report_run_duration_seconds` (histogram, `prometheus.DefBuckets`), `fleetcheck_report_zip_bytes`
(gauge, zip size of the last run), `fleetcheck_report_downloads_total` (counter, label `file`: the file name).
Buckets: slice 2 measured 0.96 s for `GET /v1/remediation?format=csv` at 40k assets. The reviewer times one run there.

## Implementation steps

1. `migrations/002_report_runs.sql`: add the table and the index. `internal/store/reports.go`: add the methods.
2. `internal/patchplan/csv.go`: rename `guardCell` to `GuardCell`. `internal/metrics/metrics.go`: add the metrics.
3. `internal/report/`: `config.go`, `email.go` (`Body`, `Encode`, `SMTPSender`), `zip.go`, `runner.go`.
4. `internal/api/api.go`, `New`: register `GET /v1/reports/{id}/{file}`. `handlers.go`: add `handleReportFile`.
5. `cmd/server/main.go`: call `report.LoadConfig`. Argument `report-now` (it ignores `Enabled`): call `Run` with
   `time.Now()` and `KindManual`, then exit 0, or 1 for an error. Else start `go runner.Loop(ctx)` only when `Enabled`.
6. `docker-compose.yml`: add `mailpit` (`axllent/mailpit`, current release tag, ports 1025, 8025). On `server`, set
   `FLEETCHECK_SMTP_ADDR=mailpit:1025` and a `FLEETCHECK_REPORT_TO` address. Keep the flag off. `README.md`: document the changes.

## Test cases

A fake `Sender` records the messages. TC-6 to TC-8 use the "TC-7 data" of the slice 2 spec. Manual check (no TC): the `report-now` steps of PLAN.md.

| TC | AC | Type | Given | Expected |
|---|---|---|---|---|
| TC-1 | AC-1 | unit | Monday 07:00 UTC; `now` 2026-12-07 07:00, 06:59, 08:59, 09:00 UTC. Monday 07:00 `Europe/Sofia`; `now` 2026-12-07 05:30 UTC | ok with 07:00 UTC; not ok; ok with 07:00 UTC; not ok. ok with 05:00 UTC |
| TC-2 | AC-2 | unit | No variables. `TO=" a@x.example, ,b@x.example"`. Each bad value: `DAY=Funday`, `TIME=7am`, `TIMEZONE=Mars/Base`, `ENABLED=yes`, `ENABLED=true` with no `TO` | The defaults of the contract. `To` = 2 addresses. An error for each bad value |
| TC-3 | AC-3 | unit | 6 actions (`Rank` 1 to 6), `Findings` 10, `Assets` 4, two URLs. Then no actions | `Totals: 6 actions, 10 findings, 4 assets.`; lines `1.` to `5.`; no line `6.`; both URLs. Then `No findings.` |
| TC-4 | AC-4 | unit | `Encode` of a message with 2 `To`, a body and 2 attachments; `net/mail` and `mime/multipart` read it | Headers match; 3 parts; part 1 = the body; parts 2 and 3: the file names and the decoded data match |
| TC-5 | AC-5 | unit | 2 findings; one has `AssetName` `=cmd`, `CVSS` 9.1 | 1 entry `findings.csv`; header + 2 rows; cell `'=cmd`; cell `9.1` |
| TC-6 | AC-6, AC-7, AC-8 | integration | (a) A `manual` row that started 8 days ago, with files. `Run` at P with `KindSchedule`. (b) `Run` at P with `KindSchedule` again. (c) `Run` 2 times at P with `KindManual` | (a) `ran`; 1 message to `To`; `patch-plan.csv` = the slice 2 TC-8 CSV; zip has 3 rows; status `sent`; files stored; old row files NULL; `runs_total{sent}` +1. (b) not `ran`; no message. (c) 2 messages |
| TC-7 | AC-9 | integration | Fake `Sender` returns `boom`; `Run` with `KindManual` | `Run` returns an error; status `failed`; `error` contains `boom`; files stored; `runs_total{failed}` +1 |
| TC-8 | AC-10 | integration | Run 1 with files, started now. Run 2 with files, started 8 days ago. GET `/v1/reports/1/patch-plan.csv`, `/1/findings.zip`, `/2/findings.zip`, `/1/other.txt`, `/99/findings.zip`, `/x/findings.zip` | 200, `text/csv; charset=utf-8`, `Content-Disposition`; 200, `application/zip`; `downloads_total` +1 for each file. 404 for the last four |

## Out of scope

- SMTP retries, the size rejection, the fallback email and the status `sent_fallback`: slice 4.
- SMTP login (`smtp.PlainAuth`, user and password variables). It is necessary before real delivery to Northwind.
- A report run that stops in `running` after a crash. The alert of PLAN.md finds it.
- An HTML body, a comparison with the previous week, signed links and authentication (PLAN.md, "Not doing").
- Dashboard panels and alert rules. A `space` filter. Changes to `web/index.html` and the seed.
