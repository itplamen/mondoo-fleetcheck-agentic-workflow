---
name: ste-writing
description: ASD-STE100 Simplified Technical English rules and the Fleetcheck terms. Use when you write or change project documents (PLAN.md, docs/specs/, README.md, CLAUDE.md, NOTES.md). Not for chat answers or code.
---

# ASD-STE100 writing rules

Write all document text in the ASD-STE100 Simplified Technical English style:

- Short sentences: 25 words or fewer. Procedures and steps: 20 words or fewer.
- One instruction or one fact in each sentence.
- Active voice. Simple present tense.
- Approved words with one meaning. Use the same term for the same thing.
- Direct statements. No hedging ("should", "might", "generally"), no idioms, no filler.
- Lists and tables for parallel facts.
- Keep code identifiers, configuration keys, table names and product names exactly as they are.
- Refer to other documents. Do not copy them.
- Do not rewrite text that you do not change.
- Keep the text short, clear, clean and readable.

## Fleetcheck terms

Use these terms, and no synonyms for them:

| Term | Meaning |
|---|---|
| asset | One machine in the fleet. |
| space | A group of assets (`space-1` Production, `space-2` Staging, `space-3` Development). |
| scan report | One asset and its installed packages, sent to `POST /v1/scans`. |
| package | A name and an installed version on an asset. |
| advisory | One CVE for one package, with the fixed version. |
| finding | One advisory that applies to one installed package on one asset. |
| patch plan | The findings grouped by package and target version, in priority order. |
| target version | The lowest version that closes all open CVEs of a package. |
| action | One row of the patch plan. |
| report | The weekly email with the patch plan and the findings. |
| report run | One attempt to make and send the report of one week (`report_runs`). |
| fallback email | The short email with links only, after the report email fails. |

Chat answers to the developer or the orchestrator use plain short English, not these rules.
