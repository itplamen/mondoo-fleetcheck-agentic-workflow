# Slice 2: Patch plan

Plan: [PLAN.md](../../PLAN.md), slice 2.

## Goal

The security lead of Northwind uses a spreadsheet each Monday to find what to patch. This slice adds
the patch plan. The server groups the findings of all spaces by package and target version, and sorts
the actions in priority order. `GET /v1/remediation` returns the patch plan as JSON or CSV. Slice 3
attaches the same CSV to the report.

## Acceptance criteria

- **AC-1.** `patchplan.Build` gives one action for each pair of package name and target version.
- **AC-2.** Each action has the counts and the CVE list of the contract.
- **AC-3.** `patchplan.Build` sorts the actions with the sort rule of the contract. `Rank` starts at 1.
- **AC-4.** `store.ListAllFindings` returns the findings of all spaces. Each finding has its `SpaceID`.
- **AC-5.** `GET /v1/remediation` without `format`, or with `format=json`, returns the patch plan as JSON.
- **AC-6.** `GET /v1/remediation?format=csv` returns the patch plan as CSV.
- **AC-7.** The CSV writer puts `'` before a cell that starts with `=`, `+`, `-`, `@`, tab or CR.
- **AC-8.** `GET /v1/remediation` returns 400 for a `format` value that is not `json` or `csv`.
- **AC-9.** `FLEETCHECK_PRODUCTION_SPACE` sets the space that `ProductionAssets` counts.
- **AC-10.** `GET /v1/findings` gives the key `SpaceID` in each finding.

## Contract

**Package `store`.** `Finding` gets the new field `SpaceID string`, after `AssetID`. `ListFindings`
fills it. New: `func (s *Store) ListAllFindings(ctx context.Context) ([]Finding, error)`. It returns
the findings of the assets of all spaces. It uses the match rule of `ListFindings` (`vuln.IsVulnerable`).

**Package `patchplan`** (new, `internal/patchplan`):

```go
type Action struct {
    Rank             int      // 1 is the most important action
    PackageName      string
    TargetVersion    string
    CVEIDs           []string // distinct, sorted ascending
    MaxCVSS          float64
    ProductionAssets int
    Assets           int
    Findings         int
}
func Build(findings []store.Finding, productionSpaceID string) []Action
func WriteCSV(w io.Writer, actions []Action) error
```

- Target version. Take the findings of one asset, one package name and one `PackageVersion`. The
  target version is the highest `FixedVersion` of these findings (`vuln.CompareVersions`).
- `Assets`: the number of distinct `AssetID` values in the action. `ProductionAssets`: the same count
  for the findings with `SpaceID == productionSpaceID`. `Findings`: the number of findings in the
  action. `MaxCVSS`: the highest `CVSS` of these findings.
- Sort rule: `MaxCVSS` descending, then `ProductionAssets` descending, then `Assets` descending, then
  `PackageName` ascending, then `TargetVersion` ascending (`vuln.CompareVersions`).
- `Build` returns an empty slice, not nil, for no findings.
- `WriteCSV` uses `encoding/csv`. Row 1 is the header
  `Rank,PackageName,TargetVersion,CVEIDs,MaxCVSS,ProductionAssets,Assets,Findings`. Then one row for
  each action, in slice order. `CVEIDs` is the IDs joined with one space. `MaxCVSS` has one decimal
  (`9.1`). The `'` rule of AC-7 applies to all cells.

**HTTP** `GET /v1/remediation?format=json|csv`. The handler checks `format` before it calls the store.

- 200 `application/json`: a JSON array of `Action`. No actions gives `[]`. Missing or empty `format`
  gives JSON.
- 200 `text/csv; charset=utf-8`, with `Content-Disposition: attachment; filename="patch-plan.csv"`.
- 400 `invalid format`: `format` is not empty, `json` or `csv`. The values are case-sensitive.
- 500 `internal server error`: database error.

**Configuration.** `FLEETCHECK_PRODUCTION_SPACE`, default `space-1`. `api.New` reads it with `env()`.

## Implementation steps

1. `internal/store/findings.go`: add `SpaceID` to `Finding`. `ListFindings` sets it.
2. `internal/store/findings.go`: add `ListAllFindings`. Use one query that joins `assets`,
   `asset_packages` and `packages`. Do not use `PackagesForAsset` for each asset.
3. `internal/patchplan/patchplan.go`: add `Action` and `Build`.
4. `internal/patchplan/csv.go`: add `WriteCSV` and the cell guard of AC-7.
5. `internal/api/api.go`, `New`: read `FLEETCHECK_PRODUCTION_SPACE` into `server`. Register
   `GET /v1/remediation`.
6. `internal/api/handlers.go`: add `handleRemediation`. It calls `ListAllFindings`, `Build`, and
   `writeJSON` or `WriteCSV`.
7. `web/index.html`, `migrations/`: no change.

## Test cases

Unit TCs for `Build` give `[]store.Finding` directly. A TC with more than one check can use subtests.

The integration data set ("TC-7 data") has these rows:
- Spaces `space-1` and `space-2`.
- CVE-2025-4517 (containerd, fixed `1.10.0`, 9.1) and CVE-2024-40635 (containerd, fixed `1.7.19`, 5.9).
- `a-1` in `space-1`, `a-2` and `a-4` in `space-2`, all with `containerd 1.9.0`.
- `a-3` in `space-1`, with `curl 8.10.1`.

| TC | AC | Type | Given | Expected |
|---|---|---|---|---|
| TC-1 | AC-1 | unit | `a-1` `openssl 1.1.1k`: CVE-2022-3602 (`3.0.7`), CVE-2021-3711 (`1.1.1l`), CVE-2022-0778 (`1.1.1n`). `a-2` `openssl 1.1.1n`: CVE-2022-3602. `a-3` `nginx 1.0.0`: fixed `1.20.1`. `a-4` `nginx 1.0.0`: fixed `1.9.15` | 3 actions: `openssl` `3.0.7` with `CVEIDs` CVE-2021-3711, CVE-2022-0778, CVE-2022-3602 (this order); `nginx` `1.20.1`; `nginx` `1.9.15` |
| TC-2 | AC-2 | unit | The `openssl` findings of TC-1, `a-1` in `space-1`, `a-2` in `space-2`. `a-1` has CVE-2022-3602 two times (two arch rows). Production `space-1` | `Assets` 2, `ProductionAssets` 1, `Findings` 5, `MaxCVSS` 9.8; CVE-2022-3602 is in `CVEIDs` one time |
| TC-3 | AC-3 | unit | Actions with (MaxCVSS, Production, All): A (9.8, 1, 1), B (9.1, 5, 5), C (9.1, 5, 7), D (9.1, 2, 9), `zlib` (5.3, 1, 1), `bash` (5.3, 1, 1) | Order A, C, B, D, `bash`, `zlib`; `Rank` 1 to 6 |
| TC-4 | AC-3 | unit | No findings | `Build` returns a non-nil slice with length 0 |
| TC-5 | AC-7 | unit | `WriteCSV`: `PackageName` `=cmd`, `+x`, `-x`, `@x`; `TargetVersion` `1.0` | Cells `'=cmd`, `'+x`, `'-x`, `'@x`; `1.0` has no change |
| TC-6 | AC-8 | unit | Handler from `New(nil, nil)`; `format=xml`; `format=CSV` | 400 for each |
| TC-7 | AC-4, AC-5, AC-9, AC-10 | integration | TC-7 data. (a) `ListAllFindings`. (b) `GET /v1/remediation`. (c) `FLEETCHECK_PRODUCTION_SPACE=space-2` before `New`, then `GET /v1/remediation`. (d) `GET /v1/findings?space=space-1` | (a) 3 findings, all CVE-2025-4517; `SpaceID` `space-1`, `space-2`, `space-2`; none for `a-3`. (b) 200, `application/json`; 1 action: `containerd`, `1.10.0`, `ProductionAssets` 1, `Assets` 3. (c) `ProductionAssets` 2, `Assets` 3. (d) 1 finding with `"SpaceID":"space-1"` |
| TC-8 | AC-6 | integration | TC-7 data; `GET /v1/remediation?format=csv` | 200, `text/csv; charset=utf-8`, the `Content-Disposition` of the contract; body = header + `1,containerd,1.10.0,CVE-2025-4517,9.1,1,3,3` |

## Out of scope

- A `space` filter on `GET /v1/remediation`. The patch plan always covers all spaces.
- The N+1 query of `ListFindings`. A metric for the duration of `GET /v1/remediation`.
- Installed versions in the action. A severity label in the action.
- Changes to `web/index.html`. An on-demand export link in the UI (PLAN.md, "Not doing").
- The weekly email, the zip file of all findings and the stored files: slice 3.
- SMTP retries and the fallback email: slice 4.
