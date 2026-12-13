# NOTES

## Cuts

- Slice 1: per-report rejection (`ingest.Result`), `fleetcheck_scans_rejected_total`, `fleetcheck_platform_unparsed_total`.
  Reason: no code without a test. Spec test cases cut from 38 to 7.
- Slice 2: spec cut from 16 TCs to 8. No HTTP test for the empty body `[]`, no test for the `CompareVersions`
  target pick, no test for a tab or CR cell. The reviewer checked the code against the contract.
- Slice 3: SMTP login (`FLEETCHECK_SMTP_USERNAME`, `FLEETCHECK_SMTP_PASSWORD`). Needed before real delivery.
- Slice 3: recovery of a run stuck in `running` after a crash. It blocks that week's scheduled run.
  The PLAN alert "no report within 2 hours" catches it. Same for "email sent, `FinishReportRun` fails".
- Slice 4: no test for `IsTemporary` on a joined error chain, none for the shutdown wait. No AC needs them.

## Rejected model outputs

- spec-creator: "38 test cases (TC-1..TC-38) for 11 ACs", with mirror cases.
  Action: the developer said "too many"; the table went to 7 TCs.
- qa (slice 4): TC-8 with "the context already cancelled" before `Run`, expected "1 message, status `failed`".
  Action: a cancelled context makes `ClaimReportRun` fail first (no row, no message). The spec-creator changed TC-8 so the fake `Sender` cancels in its first call; accepted.
- developer: `parsePlatform` loop from `i := 1`, so `-1-2` gave `{Name:"-1", Version:"2"}, true`.
  Action: the reviewer found it; the developer fixed it (loop from 0, empty name gives ok=false).

Not kept: slice 1 qa proposed 9 more TCs (the developer rejected all 9). Slice 2 repeated the pattern (16 TCs merged into 8; 7 qa TCs rejected). Slice 3 had none. Slice 4 had 2 more: a redundant qa TC and a reviewer CRLF blocker (fixed with `.gitattributes`).

## Where the plan was wrong

- `POST /v1/scans` returns only `{"accepted": n}`. Unparsed platform strings are only logged (warn).
- No metric for rejected scan reports; the rollout measure and alert use the server error logs. `fleetcheck_scans_received_total` counts after `tx.Commit`.
- Slice 2: the patch plan covers all spaces (no `space` filter). New `FLEETCHECK_PRODUCTION_SPACE`.
  Reason: the sort rule counts Production assets across spaces.
- Slice 2: the target version is the highest fixed version in the feed (openssl 1.1.1k gives 3.0.7).
- `measure-costs.js` counts parallel agent time twice. Slices 3 and 4 use a one-timeline count (70 and 64 min;
  the script gave 93 and 93). Earlier rows use the script.
- Slice 3: the zip is `findings.zip` with `findings.csv` inside. PLAN.md names no file.
- Slice 3: 2-hour missed-run window (else a Thursday start sends the Monday report). `report-now` ignores the enable flag.
- Slice 3: new variables `FLEETCHECK_REPORT_*`, `FLEETCHECK_SMTP_ADDR`, `FLEETCHECK_PUBLIC_URL`, and the endpoint
  `GET /v1/reports/{id}/{file}`. PLAN.md names none. `FLEETCHECK_SERVER_URL` has another job in the seed.
- Slice 3: files are `BYTEA` in `report_runs`, kept 7 days from run start. After that only the row stays.
- Slice 3: PLAN.md says 462,686 rows and a 3.4 MB zip at 40k. After slice 1: 482,177 findings, 3.2 MB zip.
  A full `report-now` run takes 1.5 to 2.7 s, so `prometheus.DefBuckets` stays.
- Slice 4: the fallback email goes out after any final failure, not only a 552. Some servers use another 5xx.
- Slice 4: 0 to 10% jitter on each retry wait (PLAN.md gave none). The duration metric includes the waits.
- Slice 4: no Mailpit check for retries (fake `Sender` and `Sleep`). New `.gitattributes` (`*.go text eol=lf`) fixes `gofmt` on CRLF.

## Spend

| Phase | Active time | Agent run | Output tokens | Cache read tokens | Cost |
|---|---|---|---|---|---|
| Planning 1 | 1h | 0 | 67k | 17.12M | $5.49 |
| Slice 1 | 38m | 36m | 80k | 10.23M | $5.50 |
| Slice 2 | 41m | 45m | 103k | 7.21M | $6.38 |
| Slice 3 | 1h 10m | 30m | 162k | 9.18M | $8.09 |
| Slice 4 | 1h 4m | 30m | 98k | 8.03M | $8.78 |

Total: 4h 33m active, 2h 21m agent run, 510k output, 51.77M cache read, $34.24. Left: $5.76 of $40.

- The 3 h limit was exceeded.
- The cost is an estimate from token counts at list prices, not an invoice.
- The documenter runs the script before it finishes. Each row does not include its last minutes.
- Active time is session time: it includes the developer's reading, answers and reviews, and the agent waits. A pause of 15 minutes or less counts as active. Agent run is the active time of the subagent sessions only. It is an upper bound: the script also counts the wait for the developer between two runs of a resumed agent.
