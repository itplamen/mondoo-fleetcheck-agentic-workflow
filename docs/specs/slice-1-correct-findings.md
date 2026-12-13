# Slice 1: Correct the findings data

Plan: [PLAN.md](../../PLAN.md), slice 1.

## Goal

The findings are not correct. The server compares versions as text. The ingest drops scan reports with
some platform strings, and it keeps old package versions after an upgrade. This slice corrects these
defects, so the patch plan and the report show correct data.

## Acceptance criteria

- **AC-1.** `vuln.CompareVersions` orders two versions with the segment rules of the contract.
- **AC-2.** `GET /v1/findings` gives a finding only when the installed version is lower than the fixed
  version (AC-1).
- **AC-3.** `parsePlatform` splits a platform string with the platform rule of the contract.
- **AC-4.** The ingest stores a scan report with a platform string that has more than one `-`, and
  `fleetcheck_scans_received_total` counts it.
- **AC-5.** A database error, for example an unknown `SpaceID`, stops the full batch. The handler
  returns 500. The database and `fleetcheck_scans_received_total` do not change.
- **AC-6.** An accepted scan report replaces the package list of its asset.
- **AC-7.** `POST /v1/scans` returns 400 for a body that does not decode.

## Contract

**Package `vuln`** (`internal/vuln/compare.go`). `IsVulnerable(installed, fixed string) bool` keeps its
signature and its empty check. New: `func CompareVersions(a, b string) int` returns -1, 0 or 1. Rules:
1. A segment is a run of ASCII digits or a run of ASCII letters. All other characters are separators.
2. Compare the segments from left to right. The first difference gives the result.
3. Two number segments: compare the integer values. Leading zeros have no effect. Length has no limit.
4. Two letter segments: compare as bytes. A number segment is higher than a letter segment.
5. A missing segment is equal to the number `0`, and lower than a letter segment.

**Package `ingest`:**
- `func parsePlatform(s string) (p Platform, ok bool)` (unexported). `Name` is the text before the first
  `-` that has an ASCII digit after it. `Version` is the text after this `-`. If there is no such `-`,
  or `Name` is empty, then `ok` is false and `p` is `Platform{Name: s, Version: ""}`. The ingest stores `p`.
- `Ingest(ctx context.Context, reports []Report) error` keeps its signature. It stores each report.
- The package list of a report replaces the list of the asset. A report with no packages leaves the
  asset with no packages. The `DELETE` of step 4 gives this result. It needs no other code.

**HTTP** `POST /v1/scans` keeps its responses:
- 202 `{"accepted":<number of reports in the batch>}`.
- 400 `invalid request body`: the body does not decode.
- 500 `internal server error`: database error. An unknown `SpaceID` breaks the foreign key, so it gives 500.

**Metrics.** `fleetcheck_scans_received_total` (counter, no labels, `metrics.ScansReceived`) counts each
stored report. The ingest adds the count only after `tx.Commit` succeeds.

## Implementation steps

1. `internal/vuln/compare.go`: add `CompareVersions`. `IsVulnerable` uses it.
2. `internal/ingest/platform.go`: change `parsePlatform` to the new rule and signature.
3. `internal/ingest/ingest.go`, `Ingest`: store each report. For `ok == false`, write a warn log with
   `asset` and `platform`.
4. `internal/ingest/ingest.go`, `upsertPackages`: run `DELETE FROM asset_packages WHERE asset_id = $1`
   before the inserts.
5. `internal/ingest/ingest.go`, `Ingest`: move the `ScansReceived` increment to after `tx.Commit`.
6. `internal/api/handlers.go`: no change.

## Test cases

Integration TCs insert the spaces `space-1` and `space-2`. TC-3 also inserts the two containerd
advisories. Metric TCs compare the value in `GET /metrics` before and after the call. Keep the 6
existing cases of `TestIsVulnerable`.

| TC | AC | Type | Given | Expected |
|---|---|---|---|---|
| TC-1 | AC-1 | unit | `CompareVersions`: `1.10.0`, `1.9.0`; `9.3p10`, `9.3p2`; `7.4`, `7.4.0` | 1; 1; 0 |
| TC-2 | AC-3 | unit | `parsePlatform`: `windows-server-2022`; `ubuntu-24.04-arm64`; `macos-sonoma` | `windows-server`, `2022`, true; `ubuntu`, `24.04-arm64`, true; `macos-sonoma`, `""`, false |
| TC-3 | AC-2 | integration | asset in `space-1` with `containerd 1.9.0`; CVE-2025-4517 (fixed `1.10.0`), CVE-2024-40635 (fixed `1.7.19`) | `GET /v1/findings?space=space-1`: 1 finding, `CVEID` CVE-2025-4517 |
| TC-4 | AC-4 | integration | POST `a-1` in `space-1`, platform `windows-server-2022` | 202 `{"accepted":1}`; `assets` row `windows-server`, `2022`; received counter +1 |
| TC-5 | AC-5 | integration | POST `a-1` in `space-1`, `a-2` in `space-9` | 500; no `assets` row for `a-1` or `a-2`; received counter no change |
| TC-6 | AC-6 | integration | POST `a-1` with `nginx 1.10.3`; then POST `a-1` with `nginx 1.20.1` | `PackagesForAsset("a-1")`: `nginx 1.20.1` only |
| TC-7 | AC-7 | integration | POST body `{` | 400 |

## Out of scope

- Rejection of single scan reports, and the counts of rejected reports. The response keeps `accepted`.
- Counters for rejected reports and for unparsed platform strings. The warn log records the platform.
- A 4xx status for a batch with an unknown `SpaceID`.
- The N+1 query of `ListFindings`. Validation of package fields. A size limit for a batch.
- Pre-release, epoch and tilde forms (`1.0~rc1`, `2:1.0`). The CVE feed has none.
- Removal of `packages` rows that no asset uses. Dashboard panels and alert rules.
- Changes to the seed (it checks only the status 202). The patch plan and the CSV: slice 2.
