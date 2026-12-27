---
name: nm-implement
description: Implementation methodology for taking red tests to green and implementing features according to spec.md. Trigger with "/nm-implement", "implement", or when executing implementation tasks.
---

# Implementation Skill (`/nm-implement`)

The `/nm-implement` skill guides the implementation of features from a validated specification (`spec.md`), its feature file and the red tests into clean, green code following all repository rules.

```mermaid
flowchart TD
    ReadSpec["1. Read spec.md & Rules
    (Identify frozen contracts & target files)"] --> VerifyRed["2. Verify Red Acceptance Tests
    (Run targeted test, confirm expected failure)"]
    VerifyRed --> Implement["3. Implement Changes
    (Write domain, adapters, or UI components)"]
    Implement --> InnerTDD["3.1 Fast Inner Loop
    (vitest related --run / go test ./pkg)"]
    InnerTDD -->|Fails| Implement
    InnerTDD -->|Passes| RunChecks["4. Run Local Gate Checks
    (go test ./..., typecheck, lint, vitest unit, format:check)"]
    RunChecks -->|Errors| Implement
    RunChecks -->|All Pass| Handover["5. Handover: draft pull request, then ready for review"]
```

---

## Core Rules for Implementation

1. **Never edit scenarios or acceptance files**: the scenarios and the tests written for them are the independent verification contract. If a test fails unexpectedly, find the bug in your code or ask the human. If a scenario looks wrong or the feature grew, propose the change to the feature file in a commit of its own whose message says so, and list it in the final report.
2. **Frozen contracts**: Domain models, wire protocols, ports, and migrations are frozen. Do not alter them without human consent.
3. **Internal unit tests**: You may write narrow unit tests for your internal helper functions and unexported logic.
4. **Targeted testing first (Inner Loop)**: While iterating on code, run only tests related to the changed files (`vitest related --run` or `go test ./pkg`). Do not run blanket heavy suites or `-race` until final verification.
5. **Follow language rules**:
   - Backend (Go): [`.agents/rules/coding-style-backend.md`](../../rules/coding-style-backend.md)
   - Frontend (Vue/TS): [`.agents/rules/coding-style-frontend.md`](../../rules/coding-style-frontend.md)
   - Architecture & Layers: [`.agents/rules/architecture.md`](../../rules/architecture.md)
   - Rule 13 of `AGENTS.md`: plain technical names — nouns for values (`entries`, `request`, `draft`), base-form verbs for functions (`listCommands`). Run `make lint_narrative` before committing.

---

## Step-by-Step Execution

### Step 1: Read Spec & Verify Initial State
- Read `spec.md` in the task folder (or the task description).
- Verify the red acceptance tests exist and fail with expected errors using a targeted test runner.

### Step 2a: Fix the placement before the first line

Take the placement table of the spec (what, where, why: [`nm-specify`](../nm-specify/SKILL.md)). When the task has no spec, write the table in the plan first. Write code only into the rows of the table; a new row is added to the table before its code.

### Step 2: Implement Code (Fast Inner Loop)
- Match the style of surrounding files.
- Place files on their correct architectural layer. Load the placement skill the spec names for each area ([`nm-place-core`](../nm-place-core/SKILL.md), [`nm-place-window`](../nm-place-window/SKILL.md), [`nm-place-plugin`](../nm-place-plugin/SKILL.md) or [`nm-place-library`](../nm-place-library/SKILL.md)) before writing code, and place every file as it says.
- Use imperative verb phrases for function names and predicate phrases (`is...`, `has...`) for booleans.
- **Fast feedback loop during edits:**
  - **Frontend:** `npx vitest related <changed-file> --run --project unit` or `npx vitest run --changed --project unit` (without `--run`, vitest waits in watch mode)
  - **Backend:** `go test ./path/to/package` (or `go test -run TestName ./path/to/package`)

### Step 3: Run Local Validation Gates (Final check before handover)

From the touched module:

**Go modules (`libs/core/kernel`, `apps`):**
```bash
go vet ./...
go test ./...
make checks CHANGED=1          # the checks whose files the change touches
```

**Frontend modules (`apps/desktop/*/ui`, `libs/ui/components`):**
```bash
npm run lint
npm run typecheck
npm run test:unit
npm run format:check   # a change that is not Prettier-clean is rejected
```

*(Note: If touching `@numen/ui`, run `npm run build` in `libs/ui/components` before running desktop window suites).*

### Step 3b: Read your own diff before the pull request

Read `git diff origin/main` once more before opening the pull request and before each fix of a review round:

- A rule you changed is worded once, in its own file, and the other files link to it. Search the repository (`AGENTS.md`, `.agents/`, module `AGENTS.md`) for the old wording.
- Every claim in the pull request body is in the diff, and every line of the diff is explained by the body.
- Your diff matches your own placement table; a type belongs to the layer that owns it (an error type is domain, not a port). Each doc comment says what the code under it does.
- A test passes on Linux, macOS and Windows and does not depend on timing: no sleep, no file name made from arbitrary characters, a request is sent whole or waited for.
- After a fix, re-read the whole function, not the changed lines.

---

## Step 4: Next Step Handover & Pull Request Pipeline

When local gates pass:

1. If opening a pull request, create it as a draft (`gh pr create --draft`) and wait for CI checks to pass (`gh pr checks --watch`), fixing any CI failures while the pull request remains in draft.
2. Mark the pull request ready for review (`gh pr ready`). Leaving draft starts the Claude review workflow, which runs the review pipeline (Gatekeeper, Bug Hunter, Adversary, and the feature conformance check) and approves or requests changes as github-actions[bot]. Fix any findings, push, and comment `/nm-review` to review again until it approves, with CI green.
3. Once CI is green and the review workflow has approved, stop and report once. The session that coordinates the pull requests requests CodeRabbit (`gh pr comment --body "@coderabbitai review"`) and, after its findings are fixed, CI is green and the review workflow has approved the new commits, requests it once more. That session enables auto-merge (`gh pr merge --squash --auto`) when claude and CodeRabbit have approved, never `--admin`. An implementation agent does not request CodeRabbit and does not enable auto-merge.

Prompt the user clearly when all tests are green:

> 💻 **Implementation complete and verified.**  
> - All tests passing (green).  
> - Local typecheck and lint gates passed with exit 0.  
>  
> *Next step:* Open the draft pull request and, once CI is green, mark it ready for review to start the review workflow.
