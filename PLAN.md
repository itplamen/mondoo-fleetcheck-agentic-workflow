# Plan: Ticket #4417, weekly findings report for Northwind

## Slices, in ship order

1. **Correct the findings data.** The server compares versions by number and letter segments, not as
   text. It accepts reports with any platform string. It logs and counts the platform strings that it
   cannot parse. Each scan replaces the package list of the asset. `POST /v1/scans` returns the counts
   of accepted and rejected reports.
2. **Patch plan.** The server groups the findings by package and target version. The target version is
   the lowest version that closes all open CVEs. `GET /v1/remediation?format=json|csv` returns the plan.
3. **Weekly email.** The server sends the report each Monday at 07:00 UTC. You can change the day, the
   time and the time zone. The email body shows the 5 most important actions and the totals. The
   attachments are `patch-plan.csv` and a zip file of all findings. The server keeps the two files for
   1 week, and the email has links to them. The command `server report-now` sends the report
   immediately. It is for tests only. Run `docker compose exec server server report-now`, then open
   Mailpit at `http://localhost:8025`.
4. **Fallback delivery.** The server retries temporary SMTP errors 3 times, after 1, 4 and 16 minutes
   (exponential backoff with jitter). After a size rejection or 3 failed retries, it sends a short email
   with the links only. If this email also fails, the server marks the run as failed.

## Decisions

- **Send a patch plan and the full CSV.** Rejected: the full CSV only. Why: at 40k assets, the full CSV
  has 462,686 rows (45 MB). The patch plan has 11 rows, one for each action.
- **Correct the data before the export.** Rejected: export the data as it is. Why: the server compares
  versions as text. This hides the critical containerd CVE-2025-4517 on 35% of the assets, and it
  adds 10% incorrect findings. The ingest also does not store 4% of the assets.
- **Sort by the highest CVSS, then by Production assets, then by all assets.** Rejected: CVSS × number
  of assets. Why: many medium findings can go above one critical finding. Rejected: the severity label.
  Why: some labels do not agree with the CVSS (CVE-2016-10009 is "medium" with 7.0).
- **Attach the zip file and link to stored copies.** Rejected: links only, and files that the server
  makes again for each click. Why: at 40k assets, the zip file is 3.4 MB. The fallback email links to
  the same stored files. The stored files are also an audit record.
- **Run the scheduler in the server, with a claim in `report_runs`.** Rejected: a separate reporter
  service. Why: both options need the claim, because each option can start two runs. One weekly report
  does not need one more container.
- **Keep the settings in environment variables, and use a `report-now` command.** Rejected: a
  subscriptions table and API, and an HTTP trigger. Why: one customer has one schedule, so a table is
  not necessary. An HTTP trigger needs authentication, and the service has none.
- **Retry only temporary SMTP errors.** Rejected: retry all errors. Why: a permanent error (550, 552)
  fails in the same way each time.

## Not doing

- Authentication and signed links, and a zip file with a password.
- A comparison with the previous week, and UI changes.
- An on-demand CSV export. The email links give the files of the current week.

## Rollout

- **Flag:** the feature flag `FLEETCHECK_REPORT_ENABLED` turns the weekly email on and off. It is off
  by default, so the server sends no email after the deployment. The fixes of slice 1 have no flag,
  because the old data hides a critical CVE.
- **Measure:** the number of reports for each result (`sent`, `sent_fallback`, `failed`). The duration
  and the zip size of each report run. The number of rejected scan reports. The number of findings
  before and after the deployment of slice 1. The number of downloads from the email links.
- **Alert:** the server sends no report within 2 hours of the planned time. A report run fails. The
  server rejects scan reports for more than one hour.
