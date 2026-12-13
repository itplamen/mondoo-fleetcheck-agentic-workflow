# Fleetcheck — Engineering Exercise

Thanks for making time for this. Please don't spend more than **three hours** on
it — we'd rather you stopped with something coherent than kept going.

## What you're working with

`fleetcheck` is a small Go service we use internally. It ingests scan reports
from machines in a customer's fleet — each report is an asset plus the list of
packages installed on it — matches those packages against a CVE feed, and serves
the resulting findings over HTTP and on a (rough) web page.

```
docker compose up            # service on :8080, Postgres on :5432
go run ./cmd/seed --small    # 500 assets
go run ./cmd/seed --large    # 40,000 assets
```

The README covers the rest.

## Your task

You have one support ticket. Respond to it.

> ### Ticket #4417 — Northwind Logistics
> **Reported by:** Dana Osei, Customer Success
> **Customer:** 3 spaces, ~40,000 assets
>
> Their security lead exports all findings to CSV every Monday and spends the
> morning in a spreadsheet working out what the team should patch that week.
> They've asked whether we can add a scheduled CSV export so they don't have to
> click through the UI — ideally emailed to them Monday mornings.
>
> They've asked about this twice now. Anything we can do?

Interpret it. Decide what to build. Build it.

## Constraints

- **No more than three hours**, from when you first open the repo. Timebox it honestly.
- **$40 of model credits.** This is a real budget and we'd like you to report
  what you actually spent. If you don't have access to a paid account, tell us
  before you start and we'll sort one out.
- Use whatever tools you like. We all work with Claude here; assume we expect
  you to. There's no credit for doing it by hand.
- Any libraries you want. Don't rewrite the service in another language.

## What to hand back

A branch or a zip containing the repo, with:

**`PLAN.md`, committed before your first code commit.** We want to see the
ordering in the git history. Keep it under a page:

- the slices you intend to ship, in the order you'd ship them
- the decisions you made, with the alternative you rejected and why
- what you are explicitly **not** doing
- a short note on rolling this out: what you'd flag-gate, what you'd measure,
  what you'd alert on

**Working code.** At least your first slice has to actually run — we will bring
it up with `docker compose up` and use it. If you get further, great; if you
don't, that's expected and fine.

**`NOTES.md`.** Bullets, under a page, not graded on prose:

- what you cut, and why
- three moments where the model produced something you didn't accept — paste
  what it gave you and say what you did about it
- where your plan turned out to be wrong once you started
- what you actually spent

## How we'll read it

We are not grading code formatting, test coverage percentage, or how much you
got done. We're interested in how you scoped the problem, the calls you made and
whether you can defend them, and whether the thing you built is the thing the
customer actually needed.

**We do not expect you to finish everything in your plan.** Deciding what to
leave out, and saying so clearly, counts for more than volume.

## Afterwards

If we move forward, we'll book **45 minutes** to walk through it together. You'll
talk us through your decisions, we'll push back on a couple of them, and we'll
make one small change to the code live. Nothing to prepare — bring the repo.
