# CLAUDE.md

This file gives guidance to Claude Code (claude.ai/code) for the code in this repository.

## Context

Fleetcheck is a Go service. It receives scan reports (an asset and its installed packages). It matches
the packages against a CVE feed. It serves the findings over HTTP and on `web/index.html`. The README
gives the API, the environment variables, the data model and the layout.

The repository is a hiring exercise. The task is to respond to `docs/TICKET-4417.md`: Northwind wants a
CSV export of the findings each Monday, if possible by email. `EXERCISE.md` gives the hand-in rules.
These rules apply to the daily work:

- Commit `PLAN.md` before the first code commit. The reviewers check the order in the git history.
- `NOTES.md` must list the cuts, three rejected model outputs (pasted, with the action taken), where the
  plan was wrong, and the spend against the $40 budget. Keep each file under a page.
- The first slice must run with `docker compose up`.
- Work on the local branch `feature/ticket-4417`. Do not push to origin. Push only when the user asks.

## Workflow

Run each slice in a new session with `/run-slice <N>` (`.claude/skills/run-slice/SKILL.md`). The main
session is the orchestrator. It starts the agents in `.claude/agents/` in this order: `spec-creator`,
`qa` (failing tests first, TDD), `developer`, `reviewer` (3 loops or fewer), `documenter`. The developer
reviews and commits after each step. The agents never commit. All project documents follow the
`ste-writing` skill (ASD-STE100). The documenter writes the spend of each slice in `NOTES.md`. It uses
`node scripts/measure-costs.js`.

## Commands

The host has no Go toolchain. Run Go in Docker, from PowerShell. Do not use Git Bash: it changes the
`/src` paths, and then `-w` fails.

```powershell
# vet + all tests (no database necessary)
docker run --rm -v "${PWD}:/src" -w /src -v gomodcache:/go/pkg/mod -v gobuildcache:/root/.cache/go-build golang:1.26-alpine sh -c "go vet ./... && go test ./..."

# integration tests: the compose stack must run (database fleetcheck_test on the compose db)
docker run --rm -v "${PWD}:/src" -w /src -v gomodcache:/go/pkg/mod -v gobuildcache:/root/.cache/go-build --network mondoo_default -e FLEETCHECK_TEST_DATABASE_URL="postgres://fleetcheck:fleetcheck@db:5432/fleetcheck_test?sslmode=disable" golang:1.26-alpine go test -p 1 -v ./...

# one test or subtest: the same prefix, then
golang:1.26-alpine go test ./internal/vuln -run 'TestIsVulnerable/older_patch'
```

Stack:

- `docker compose up --build` (`make up`) starts Postgres on :5432 and the server on :8080. The server
  image builds from the source. Build it again after each code change.
- The compose stack also starts Mailpit (SMTP :1025, web UI and API :8025). The server sends the report
  email there. Send one report at once with `docker compose exec server server report-now`. Then open
  http://localhost:8025.
- `docker compose down -v` (`make down`) also deletes the database data.
- Seed: the stack must run. `make seed` needs Go on the host, so use Docker on the compose network:

```powershell
docker run --rm -v "${PWD}:/src" -w /src -v gomodcache:/go/pkg/mod -v gobuildcache:/root/.cache/go-build --network mondoo_default -e FLEETCHECK_DATABASE_URL="postgres://fleetcheck:fleetcheck@db:5432/fleetcheck?sslmode=disable" -e FLEETCHECK_SERVER_URL=http://server:8080 golang:1.26-alpine go run ./cmd/seed --small   # or --large (40,000 assets)
```

The name `mondoo_default` comes from the compose project name (the folder name). The seed writes the
spaces and the CVEs directly to the database. Then it sends the scan reports to the server, so it uses
the real ingest path. Its random seed is fixed (42), so each run gives the same data. The repository has
no linter configuration. Use `gofmt` and `go vet`.

## Architecture

- `POST /v1/scans` calls `ingest.Ingestor.Ingest`. It uses one transaction for each batch. It inserts or
  updates `assets` and `packages`. It deletes the `asset_packages` rows of the asset, then links the
  packages of the scan report again. A scan report for an unknown space
  breaks the foreign key, and the full batch fails. Only the seed creates spaces (`space-1` Production,
  `space-2` Staging, `space-3` Development).
- `GET /v1/findings?space=` calls `store.ListFindings`. The database does not store findings. Each
  request calculates them:
  1. It loads all advisories.
  2. It lists the assets of the space.
  3. It runs one `PackagesForAsset` query for each asset (N+1).
  4. It matches in memory with `vuln.IsVulnerable`.

  This path is slow at 40k assets. The metric `fleetcheck_findings_query_duration_seconds` gives its
  latency. An empty `space` gives `[]`.
- `GET /` serves `web/index.html`. The page gets `/v1/findings?space=space-1` (a fixed value) in the
  browser.
- `GET /v1/remediation?format=json|csv` calls `store.ListAllFindings` (one join query, all spaces). Then
  `patchplan.Build` makes the patch plan, and `patchplan.WriteCSV` writes the CSV. The space in
  `FLEETCHECK_PRODUCTION_SPACE` (default `space-1`) sets `ProductionAssets`.

- The report path: `report.Loop` runs in the server (`internal/report`). It claims the scheduled run of a
  week with an insert in `report_runs` (unique index on `planned_at`). It sends the email through SMTP
  and stores `patch-plan.csv` and `findings.zip` as `BYTEA` in the row. `server report-now` makes one
  manual run in its own process. The email send retries a temporary error after 1, 4 and 16 minutes
  (plus up to 10% jitter). After the final failure, one fallback email (links only, no attachments) goes
  out, and the run ends `sent_fallback`. On SIGTERM the server waits for `report.Loop`. `GET /v1/reports/{id}/{file}` serves the files for 7 days after the
  run started. `FLEETCHECK_REPORT_ENABLED=false` (default) turns off only the schedule.

Conventions that are not easy to see:

- `.gitattributes` sets `*.go text eol=lf`, so `gofmt` passes on Windows with `core.autocrlf=true`.
- The response structs have no JSON tags, so the JSON keys are the Go field names (`AssetName`,
  `CVEID`). `web/index.html` uses these keys.
- `store.Migrate` runs each `migrations/*.sql` file at each start of the server and the seed. It uses one
  transaction and no version table, so each new migration must be idempotent (`IF NOT EXISTS`).
- `config.Load` reads the database URL, the listen address, the server URL and the log level. Separate
  `env()` helpers in `internal/api` and `cmd/*` read `FLEETCHECK_WEB_DIR` and
  `FLEETCHECK_MIGRATIONS_DIR`. In the image, the server runs in `/`, so the relative defaults point to
  `/migrations` and `/web`.
- The metrics register in the `init()` of `internal/metrics`, on the default Prometheus registry.
  `deploy/grafana.json` is the dashboard.

## Known defects in the base code (d73b2b8)

Slice 1 fixed all three defects. No known defects remain.
