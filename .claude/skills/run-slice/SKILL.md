---
name: run-slice
description: Orchestrates one PLAN.md slice through the agent pipeline (spec-creator, qa, developer, reviewer, documenter), with developer review and commits between the steps. Start it in a new session with /run-slice <N>.
argument-hint: <slice number>
disable-model-invocation: true
---

# Run slice $ARGUMENTS

You are the orchestrator. You run the pipeline for slice `$ARGUMENTS` of `PLAN.md`. The agents do the
work. The developer reviews and commits. Talk to the developer in plain short English.

## Hard rules

- Do not write specs, tests, code or documents yourself. Start the agent for each step.
- Never commit or push. At each commit point, suggest a message, stop, and wait for "committed".
  Then check the commit with `git log -1 --oneline`.
- Commit messages are short, readable and clean (Conventional Commits). No body unless the developer
  asks.
- Ask the developer questions as a numbered list in the chat, each with your recommendation.
- Write each item for NOTES.md to `.claude/slice-log.md` at once (section "Log" below).
- To continue an agent with its context, use `SendMessage` with the agent ID. Load it with
  `ToolSearch` (`select:SendMessage`) if needed.

## 0. Start checks

Stop and tell the developer if one check fails:

1. The branch is `feature/ticket-4417`.
2. `git status --porcelain` shows no changes (`.claude/slice-log.md` is excluded from git).
3. For slice 2 and later, the commit `docs: slice <N-1>` exists (`git log --oneline --grep`).
4. The compose `db` runs. If not, start it: `docker compose up -d db`.

Write down `BASE` = the `HEAD` commit. The documenter measures the slice spend from `BASE`.

## 1. Spec

1. Start `spec-creator` in draft mode with the slice number.
2. Ask the developer the open questions. Send the answers to the same agent. Repeat until there are
   no open questions.
3. If the agent needs a measurement, run it and send the result. Ask the developer first if the run
   takes long (for example `seed --large`).
4. Log each plan change. Log each part of the draft that the developer rejects, as a rejected output.
5. Show the spec path and a short summary. Suggest `docs(spec): slice <N> <name>`. Wait.
6. Write down `SPEC` = the spec commit.

## 2. Tests

1. Start `qa` in write mode with the slice number and the spec path.
2. **Spec problems:** stop. The developer decides. `spec-creator` changes the spec, the developer
   commits it again, and `qa` runs again.
3. **Proposed TCs:** ask the developer. If accepted, `spec-creator` adds them, the developer commits
   the spec, and `qa` writes the tests.
4. **Passing on stub:** show them to the developer. The developer decides.
5. Suggest `test: slice <N> failing tests`. Wait.
6. Write down `TESTS` = the tests commit. Update it after each later commit of test fixes.

## 3. Code

1. Start `developer` in implement mode with the slice number.
2. **Blocked, `test` problem:** start `qa` in test finding mode. The developer commits the fix as
   `test: slice <N> fix tests`. Then continue the developer agent.
3. **Blocked, `spec` problem:** stop. The developer decides. Continue as in step 2.2.
4. Keep the "Deviations" and the "For the documenter" lists of the developer agent.
5. Suggest `feat: slice <N> <short summary>`, or `fix:` for a defect fix. Wait.

## 4. Review

1. Start `reviewer` with the slice number, `SPEC`, `TESTS` and only the "Deviations" list. Do not
   send the summary of the developer agent.
2. `APPROVED`: show the nits to the developer, who decides. Go to step 5.
3. `CHANGES REQUIRED`: log each blocker as a rejected output. Then:
   - `test` blockers: `qa` in test finding mode. The developer commits `test: slice <N> fix tests`.
   - `code` blockers: `developer` in code finding mode. The developer commits
     `fix: slice <N> review findings`.
   - `spec` blockers: stop. The developer decides.
4. Start `reviewer` again. Count the loops. After 3 loops without `APPROVED`, stop and ask the
   developer.

## 5. Documents and timebox

1. Start `documenter` with:
   - the slice number;
   - `BASE`, as the last commit of the previous slice (for slice 1, the last setup commit);
   - the "For the documenter" list;
   - all items of `.claude/slice-log.md`.
2. Show the changes and the timebox row. Suggest `docs: slice <N>`. Wait.
3. Empty `.claude/slice-log.md`.
4. Report to the developer: the commits of the slice, the timebox row, the budget left. The next
   step is `/run-slice <N+1>` in a new session.

## Log

`.claude/slice-log.md` keeps the NOTES.md items until the documenter writes them. Add each item when
it occurs:

```markdown
## Slice <N>
- cut: <what> | <why>
- rejected: <agent> | <short paste, 5 lines or fewer> | <what the developer did>
- plan change: <what> | <why>
```
