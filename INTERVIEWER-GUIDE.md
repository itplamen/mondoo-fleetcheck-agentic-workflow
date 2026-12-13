# Interviewer guide

This guide tells you how to test the service and how the agent pipeline made each slice. Read
`PLAN.md`, `NOTES.md` and `CLAUDE.md` first.

## 1. Test the service

You need Docker. Run all commands from the repo root, in bash or PowerShell.

Note: the folder `assets/` has screenshots of a test run. Compare your results with them.

| Screenshot | Step |
|---|---|
| [`Screenshot_1.png`](assets/Screenshot_1.png) | 1.1: `docker compose up -d --build`. All containers run. |
| [`Screenshot_2.png`](assets/Screenshot_2.png) | 1.1: the seed in Docker. The output shows `seeded 500 reports`. |
| [`Screenshot_3.png`](assets/Screenshot_3.png) | 1.4 and 1.5: `report-now`, then the `report_runs` rows (`manual` and `schedule`, all `sent`). |
| [`Screenshot_4.png`](assets/Screenshot_4.png) | 1.4: the report email in Mailpit, with the top 5 actions, two links and two attachments. |

### 1.1 Start the stack and load data

```
docker compose up -d --build
go run ./cmd/seed --small
```

Without Go on the host, run the seed in Docker. `mondoo_default` is the compose network: the folder name in lower case, plus `_default`. `docker network ls` shows it.

```
docker run --rm -v "$(pwd):/src" -w /src --network mondoo_default -e FLEETCHECK_DATABASE_URL="postgres://fleetcheck:fleetcheck@db:5432/fleetcheck?sslmode=disable" -e FLEETCHECK_SERVER_URL=http://server:8080 golang:1.26-alpine go run ./cmd/seed --small
```

### 1.2 New in this branch

| Slice | Item | README section |
|---|---|---|
| 1 | Correct findings: version compare, platform parse, package list of each scan report. No new endpoint. | API |
| 2 | `GET /v1/remediation?format=json\|csv` (the patch plan), `FLEETCHECK_PRODUCTION_SPACE`. | API, Configuration |
| 3 | `GET /v1/reports/{id}/{file}`, `server report-now`, `FLEETCHECK_REPORT_*`, `FLEETCHECK_SMTP_ADDR`, `FLEETCHECK_PUBLIC_URL`, table `report_runs`, service `mailpit`, metrics `fleetcheck_report_*`. | API, Weekly report, Dashboard |
| 4 | Retries after a temporary SMTP error, the fallback email, the status `sent_fallback`. | Weekly report |

### 1.3 Findings and patch plan

| Check | Command or URL | Result |
|---|---|---|
| Web page | http://localhost:8080 | The findings of `space-1`. |
| Findings | `curl "http://localhost:8080/v1/findings?space=space-1"` | A JSON array. |
| Patch plan, JSON | `curl "http://localhost:8080/v1/remediation"` | The actions, `Rank` 1 first. |
| Patch plan, CSV | `curl "http://localhost:8080/v1/remediation?format=csv"` | One row for each action, in priority order. |

In Windows PowerShell, type `curl.exe`. There, `curl` is a different command.

### 1.4 Test the report with `report-now`

`report-now` sends the report at once. It ignores the schedule. Copy only the text in the code blocks.

1. Send the report:

   ```
   docker compose exec server server report-now
   ```

   Result: the output shows `report sent`.

2. Open Mailpit at http://localhost:8025.

   Result: one email, `Fleetcheck weekly report <date>`, to `security@northwind.example`. It has a
   summary, the top 5 actions, two links, and the attachments `patch-plan.csv` and `findings.zip`.

3. Click one link in the email.

   Result: the browser downloads the same file as the attachment.

4. Show the report runs:

   ```
   docker compose exec db psql -U fleetcheck -c "select id, kind, planned_at, status from report_runs order by id desc limit 5"
   ```

   Result: a new row with `kind = manual` and `status = sent`.

### 1.5 Test the report by changing the time

The server checks the schedule each minute. Set the planned time to 2 minutes from now.

1. Show the UTC day and time:

   ```
   date -u +"%A %H:%M"
   ```

   In PowerShell:

   ```
   (Get-Date).ToUniversalTime().ToString("dddd HH:mm")
   ```

2. Make the file `docker-compose.override.yml` in the repo root. Docker Compose reads it automatically.
   Use your day, and your time plus 2 minutes:

   ```yaml
   services:
     server:
       environment:
         FLEETCHECK_REPORT_ENABLED: "true"
         FLEETCHECK_REPORT_DAY: Monday
         FLEETCHECK_REPORT_TIME: "14:04"
         FLEETCHECK_REPORT_TIMEZONE: UTC
   ```

3. Start the server with the new settings, and watch its log:

   ```
   docker compose up -d server
   docker compose logs -f server
   ```

   Result: in the minute after the planned time, the log shows `weekly report sent`. Stop the log with
   Ctrl+C.

4. Open Mailpit at http://localhost:8025.

   Result: a new email.

5. Show the report runs with the query of section 1.4, step 4.

   Result: a new row with `kind = schedule`, `status = sent` and your planned time.

6. Restart the server, and wait 2 minutes:

   ```
   docker compose restart server
   ```

   Result: no second email. Only one report run can claim a week.

7. Delete `docker-compose.override.yml`. Then start the server again:

   ```
   docker compose up -d server
   ```

   Result: the schedule is off again (default).

A server that starts in the 2 hours after the planned time sends the report at once. A server that
starts later skips that week.

### 1.6 Test the retry

1. Stop the mail server, and send the report:

   ```
   docker compose stop mailpit
   docker compose exec server server report-now
   ```

   Result: the output shows `report email failed, retry later`. The command waits 1 minute.

2. In a second terminal, in that minute, start the mail server:

   ```
   docker compose start mailpit
   ```

   Result: the next attempt sends the report. The first terminal shows `report sent`.

A stop of Mailpit deletes its emails. The tests TC-3 to TC-6 of slice 4 cover the fallback email.

### 1.7 Metrics

```
curl -s http://localhost:8080/metrics
```

- `fleetcheck_report_downloads_total` increases for each file download.
- `fleetcheck_report_runs_total` counts only scheduled report runs (section 1.5). `report-now` runs in
  its own process, so the server does not count it.

### 1.8 Automated tests

```
docker compose exec -T db createdb -U fleetcheck fleetcheck_test
docker run --rm -v "$(pwd):/src" -w /src golang:1.26-alpine sh -c 'test -z "$(gofmt -l .)" && go vet ./... && go test ./...'
docker run --rm -v "$(pwd):/src" -w /src --network mondoo_default -e FLEETCHECK_TEST_DATABASE_URL="postgres://fleetcheck:fleetcheck@db:5432/fleetcheck_test?sslmode=disable" golang:1.26-alpine go test -p 1 ./...
```

The first command makes the test database once. `docker compose down -v` deletes all data.

## 2. Agent pipeline

The pipeline runs in Claude Code. The main session is the orchestrator. It runs `/run-slice <N>`
(`.claude/skills/run-slice/SKILL.md`) and starts five agents (`.claude/agents/`). The human developer
answers all questions, reviews each step and makes all commits. No agent commits.

| Agent | Model | Job | Changes |
|---|---|---|---|
| `spec-creator` | Opus | Writes the spec of one slice from `PLAN.md`. | `docs/specs/` |
| `qa` | Opus | Writes failing tests and stubs before the code. | Tests, stubs |
| `developer` | Sonnet | Writes the code until all tests pass. | Code, not tests |
| `reviewer` | Opus | Runs all checks. Compares tests and code with the spec. | No files |
| `documenter` | Sonnet | Updates the documents and the spend. | `README.md`, `CLAUDE.md`, `NOTES.md` |

Why:

- The test author is not the code author.
- The reviewer does not get the summary of the developer agent. It reads the code with no bias.
- Opus does the judgment work. Sonnet writes code and documents. This keeps the spend low.
- All documents use ASD-STE100 (skill `ste-writing`).
- `scripts/measure-costs.js` gives the time, tokens and cost of each slice.

To run the pipeline, add a slice to `PLAN.md`. Then type `/run-slice <N>` in a new Claude Code session.

## 3. Workflow of one slice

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

The review loop runs 3 times or fewer. The human developer makes each commit. No agent commits.

| Step | Agent | Result | Commit |
|---|---|---|---|
| 1. Spec | `spec-creator` | Draft and open questions. The developer answers. | `docs(spec): slice <N> <name>` |
| 2. Tests | `qa` | Failing tests. The developer accepts or rejects proposed tests. | `test: slice <N> failing tests` |
| 3. Code | `developer` | All tests pass. | `feat: slice <N> <summary>` |
| 4. Review | `reviewer` | `APPROVED`, or blockers and nits. Blockers go back to `qa`, `developer` or, after the human decides, `spec-creator`. 3 loops maximum. | `test: ... fix tests`, `fix: ... review findings` |
| 5. Documents | `documenter` | README, CLAUDE.md, NOTES.md, spend row. | `docs: slice <N>` |

The orchestrator logs each cut, rejected model output and plan change in `.claude/slice-log.md`. The
documenter moves them to `NOTES.md`.
