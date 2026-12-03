# Contributing

## Contributor License Agreement

Numen is licensed under the GNU AGPL v3.0. Because app stores such as the Apple App Store impose terms that conflict with the AGPL v3.0, all contributors must sign the [Contributor License Agreement](CLA.md) before a pull request can be merged.

You keep the copyright to your code and it stays AGPL v3.0 — the agreement only grants permission to distribute official Numen builds through app stores and link them with required platform SDKs. When you open your first pull request, CLA Assistant posts a link to sign it with your GitHub account.

## Layout

The repository root is organized into top-level directories:

- `apps/`: User-facing applications (`desktop`, `mobile`, `docs`, `landing`).
- `libs/`: Shared foundational libraries (`core`, `ui`, `protocol`, `notes`).
- `plugins/`: Extensible plugins for agents, engines, tools, and UI views.
- `tools/`: Development, linting, code generation, and CI scripts.
- `tests/`: End-to-end suites and test fixtures.

The repo is mixed-language by design. Each Go module has its own build and its own tests. Frontend packages share a unified npm workspace at the repository root.

## Setup

```bash
npm install
```

That is the whole setup. The repository root is the npm workspace root, so one install fetches workspace dependencies across the repository — the interface libraries, desktop editor & flashcards windows, documentation sites, and development tools. It also configures git hooks through husky and sets `commit.template` to the message template.

## Contributing UI Features and Plugins

Numen's desktop core shell is minimal and domain-agnostic. New UI features, panels, view modes, external integrations, or specialized editors should be built as **plugins** under `plugins/` (using TypeScript/Vue and `@numen/plugin-sdk`), rather than coupling domain logic directly into `apps/desktop`. Each plugin in `plugins/` is an independent package with its own `manifest.json`.

## Issue labels

An issue has exactly one Type, set in the issue's Type field (Bug, Feature, Task or Tech debt) and not as a label, and at least one area label, which is finer than the Area field of the project ([`process.md`](.agents/rules/process.md) section 7) and is set beside it. The bug and task issue forms set the Type.

- **Kind**: `perf` (it works, but is too slow or too heavy), `epic` (tracks a set of issues).
- **Area**: `desktop`, `mobile`, `core`, `domain`, `protocol`, `ui`, `wire`, `vault`, `docs`, `ci`, `repo`.
- **Decision**: `needs-decision` (blocked on a decision, not on work).

Dependabot sets `dependencies`, `go`, `javascript` and `github_actions` on its own pull requests.

## Commit messages

[Conventional Commits](https://www.conventionalcommits.org).

Merges are squash-only: the PR title becomes the subject and the PR body becomes the body of the single commit that is added to `main`. How the body and an issue are written is in [`.agents/rules/writing-changes.md`](.agents/rules/writing-changes.md).

```
<type>(<scope>): <subject>

<body>

<footer>
```

- **subject** — imperative, no trailing dot.
- **types** — `feat`, `fix`, `docs`, `refactor`, `perf`, `test`, `build`, `ci`, `chore`, `revert`.
- **scopes** — follow the module layout: `desktop`, `mobile`, `landing`, `core`, `domain`, `protocol`, `ui`, `wire`, `docs`, `vault`, `ci`, `deps`, `repo`.
- **breaking change** — `!` after the scope, or a `BREAKING CHANGE:` footer.

```
feat(domain): resolve wikilinks by name with priority rules
fix(protocol): keep note:// links untouched on rename
feat(domain)!: drop path-based note identity
```

## Checks on other platforms

The core suite runs on Linux for every pull request. A Windows runner costs twice a Linux one and a macOS runner ten times, so those two run only when a commit in the branch has a `Run-On:` trailer, or when the **Core** workflow is started by hand with the platform ticked. Every commit in the branch is read for the trailer, so it goes on the commit that needed the platform.

```
fix(core): roll back an append that writes fewer bytes than requested

Run-On: macos
```

The values are `windows`, `macos`, the two of them separated by a comma, or `all`. The Windows and macOS results are reported and do not block the pull request.

## Architecture

Architecture conventions and technical constraints are in [`AGENTS.md`](AGENTS.md) and [`.agents/rules/`](.agents/rules/). Before proposing a significant architectural change, read those and update them in the same pull request that changes what they describe.

## Development workflow

1. **Fork and branch**: Create a feature branch from `main`.
2. **Commit conventions**: Use [Conventional Commits](https://www.conventionalcommits.org) format (`<type>(<scope>): <subject>`).
3. **Run checks locally**:
   - `make desktop` — build the desktop application locally.
4. **Submit Pull Request**: Open a pull request against `main` with the title and body that [`.agents/rules/writing-changes.md`](.agents/rules/writing-changes.md) describes.
