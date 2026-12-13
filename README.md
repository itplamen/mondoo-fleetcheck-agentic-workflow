# fleetcheck

Go CVE findings service with a weekly patch-plan email. Built with Claude Code, Spec-Driven Development, test-first, by a 5-agent pipeline with a human in the loop.

## How it works

```mermaid
flowchart LR
    SC["Scanner or seed"] -->|"POST /v1/scans"| API["Go server (net/http)"]
    API --> ING["ingest"] --> DB[("Postgres")]
    API -->|"GET /v1/findings"| VULN["store + vuln match"] --> DB
    API -->|"GET /v1/remediation"| PP["patchplan"]
    LOOP["report.Loop (weekly)"] --> PP
    LOOP -->|"claim run, store files"| DB
    LOOP -->|"SMTP"| MAIL["Mail server (Mailpit)"]
    MAIL --> LEAD["Security lead"]
    LEAD -->|"GET /v1/reports/{id}/{file}"| API
```

### Spec-Driven Development and Agent Pipeline

The main Claude Code session is the orchestrator. `/run-slice <N>` (`.claude/skills/run-slice/`) runs one slice in a new session and starts five agents (`.claude/agents/`)

| Agent | Model | Job |
|---|---|---|
| `spec-creator` | Opus 5.5 | Writes the slice spec. Returns open questions. |
| `qa` | Opus 5.5 | Writes failing tests and stubs before the code. |
| `developer` | Sonnet 5.5 | Writes code until the tests pass. Never edits tests. |
| `reviewer` | Opus 5.5 | Runs the checks. Compares tests and code with the spec. Changes no files. |
| `documenter` | Sonnet 5.5 | Updates README, CLAUDE.md, NOTES.md and the spend row. |

```mermaid
flowchart TD
    P["PLAN.md, slice N"] --> S[spec-creator]
    S <-->|"questions and answers"| H(["human developer"])
    S -->|"commit: docs(spec)"| Q[qa]
    Q -->|"commit: test"| D[developer]
    D -->|"commit: feat"| R[reviewer]
    R -->|"test blocker"| Q
    R -->|"code blocker"| D
    R -->|"spec blocker, human decides"| S
    R -->|"APPROVED"| W[documenter]
    W -->|"commit: docs"| E["next slice"]
```



Fleetcheck ingests scan reports from machines in a customer's fleet, matches
the installed packages against a CVE feed, and serves the resulting findings
over HTTP and a small web page.

## Running it

```
docker compose up
```

This starts Postgres, Mailpit (a test mail server) and the server. The server applies migrations on boot
and listens on `:8080`.

To seed some data once the stack is up:

```
go run ./cmd/seed --small    # 500 assets
go run ./cmd/seed --large    # 40,000 assets
```

Seeding drives generated reports through the same ingest path a real scanner
would use, across three spaces (`space-1` Production, `space-2` Staging,
`space-3` Development).

## Configuration

| Env var | Default | Purpose |
|---|---|---|
| `FLEETCHECK_DATABASE_URL` | `postgres://fleetcheck:fleetcheck@localhost:5432/fleetcheck?sslmode=disable` | Postgres connection string |
| `FLEETCHECK_ADDR` | `:8080` | HTTP listen address |
| `FLEETCHECK_SERVER_URL` | `http://localhost:8080` | Server address `cmd/seed` submits reports to |
| `FLEETCHECK_WEB_DIR` | `web` | Directory the index page is served from |
| `FLEETCHECK_MIGRATIONS_DIR` | `migrations` | Directory of `.sql` files applied on boot |
| `FLEETCHECK_LOG_LEVEL` | `info` | Zerolog level (`debug`, `info`, `warn`, ...) |
| `FLEETCHECK_PRODUCTION_SPACE` | `space-1` | Space that `ProductionAssets` counts in the patch plan (patch plan and report) |
| `FLEETCHECK_REPORT_ENABLED` | `false` | `true` starts the weekly report schedule |
| `FLEETCHECK_REPORT_DAY` | `Monday` | Day of the week of the report |
| `FLEETCHECK_REPORT_TIME` | `07:00` | Time of day of the report (`HH:MM`) |
| `FLEETCHECK_REPORT_TIMEZONE` | `UTC` | Time zone of the day and time |
| `FLEETCHECK_REPORT_TO` | empty | Recipients, separated by commas. Needed when the report is enabled |
| `FLEETCHECK_REPORT_FROM` | `fleetcheck@localhost` | Sender address |
| `FLEETCHECK_SMTP_ADDR` | `localhost:1025` | SMTP server (`host:port`) |
| `FLEETCHECK_PUBLIC_URL` | `http://localhost:8080` | Base URL of the links in the email |

An invalid report variable stops the server at start.

## API

- `POST /v1/scans` — accepts a JSON array of scan reports (asset info plus
  installed packages) and writes them to the database. Each scan report
  replaces the package list of its asset. The response is 202 `{"accepted":n}`,
  400 or 500. An unknown space fails the whole batch with 500 and stores
  nothing.
- `GET /v1/assets?space=` — lists the assets in a space.
- `GET /v1/findings?space=` — lists every vulnerable package installed on any
  asset in a space, one row per (asset, CVE, package). Each finding has the key
  `SpaceID`.
- `GET /v1/remediation?format=json|csv` — the patch plan for all spaces. One
  action for each package, with the target version. The `format` value is
  case-sensitive. A missing or empty `format` gives JSON. JSON is an array of
  actions with the keys `Rank`, `PackageName`, `TargetVersion`, `CVEIDs`,
  `MaxCVSS`, `ProductionAssets`, `Assets` and `Findings`. CSV has the content
  type `text/csv; charset=utf-8` and the file name `patch-plan.csv`. An invalid
  `format` gives 400. An internal error gives 500.
- `GET /v1/reports/{id}/{file}` — a file of a report run. `file` is
  `patch-plan.csv` or `findings.zip` (one file `findings.csv` inside). The
  response is 200 for 7 days after the report run started. After that it is 404
  `not found`, also before the next run clears the file. A bad `id` or `file`
  gives 404. A database error gives 500.
- `GET /metrics` — Prometheus metrics.
- `GET /` — a findings table for `space-1`, fetched client-side from
  `/v1/findings`.

## Data model

```
spaces(id, name)
assets(id, space_id, name, platform, platform_version, last_scanned_at)
packages(id, name, version, arch)
asset_packages(asset_id, package_id)
cves(id, summary, severity, cvss)
cve_affects(cve_id, package_name, fixed_version)
report_runs(id, planned_at, kind, status, error, started_at, finished_at,
            patch_plan_csv, findings_zip)
```

`report_runs` has one row for each report run. A unique index
`report_runs_schedule_idx` on `planned_at` (for `kind = 'schedule'`) lets only
one server make the scheduled run of a week. The files are `BYTEA` columns. The
next run clears the files that are older than 7 days. The row stays.

Findings aren't a stored table — `GET /v1/findings` computes them by joining
each asset's installed packages against `cve_affects` at request time.

Migrations live in `migrations/` and run automatically on server and seed
startup.

## Project layout

```
cmd/server/       http entrypoint; `server report-now` sends one report
internal/report/  weekly report: schedule (Loop), runner, email, SMTP
cmd/seed/         --small (500 assets) | --large (40,000 assets)
internal/ingest/  scan report ingest
internal/vuln/    package/CVE matching, version comparison
internal/patchplan/ patch plan (Build) and CSV output (WriteCSV)
internal/testdb/  migrated test database for integration tests
internal/store/   postgres
internal/metrics/ prometheus collectors
internal/api/     http handlers
web/index.html    findings page
deploy/grafana.json  dashboard
```

## Weekly report

The server sends the report by email each week (default: Monday 07:00 UTC) when
`FLEETCHECK_REPORT_ENABLED=true`. The email has a summary and two links: the
patch plan (`patch-plan.csv`) and all findings (`findings.zip`).

- `Assets` in the summary is the number of distinct assets with a finding.
- The `Top actions:` line stays when the patch plan has no actions.
- A scheduled report is sent only if less than 2 hours have passed since the
  planned time. A server that starts later skips that week.
- The email encoder rejects CR and LF in header values.
- A shutdown does not leave a report run in `running`. On SIGTERM or Ctrl+C the
  server waits for the report loop. A run in a retry wait ends `failed`.

Retries and fallback email:

- The server retries the report email after a temporary error only: an SMTP 4xx
  reply, a `net.Error`, `io.EOF` or `io.ErrUnexpectedEOF`.
- The waits are 1, 4 and 16 minutes. Each wait has a random addition of 0 to 10%.
- A permanent error (for example SMTP 5xx) gives no retry.
- After the final failure, the server sends the fallback email once. It has the
  same body as the report email, no attachments, and the subject
  `<report subject> (links only)`. It does not retry.
- The status of the report run is `sent` (report email sent), `sent_fallback`
  (fallback email sent) or `failed` (no email sent).
- `report-now` also retries. It can wait 23 minutes or more. Ctrl+C stops it,
  and the report run ends `failed`.

Manual run, with the compose stack up. It ignores `FLEETCHECK_REPORT_ENABLED`.
Exit code 0 is success, 1 is error.

```
docker compose exec server server report-now
```

Then open Mailpit at http://localhost:8025 (SMTP on `:1025`). The compose file
sets `FLEETCHECK_SMTP_ADDR` and `FLEETCHECK_REPORT_TO`
(`security@northwind.example`). It leaves `FLEETCHECK_REPORT_ENABLED` unset, so
the schedule is off.

## Dashboard

`deploy/grafana.json` has panels for scan ingest rate and findings-query
latency. `fleetcheck_scans_received_total` counts only the scan reports of
committed batches.

Report metrics (no panel yet):

- `fleetcheck_report_runs_total{result}` with `result` = `sent`, `sent_fallback` or `failed`.
- `fleetcheck_report_run_duration_seconds`. It includes the retry waits.
- `fleetcheck_report_zip_bytes`.
- `fleetcheck_report_downloads_total{file}`. A 404 does not count.

`report-now` runs in its own process. Only scheduled runs count in the
`fleetcheck_report_run*` and `fleetcheck_report_zip_bytes` metrics of the
server. Downloads count in the server.

## Support

Open items are tracked as tickets under `docs/`. See `docs/TICKET-4417.md`
for the current one.
