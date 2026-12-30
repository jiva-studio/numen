# Mutation testing

A mutant is a small change to the code: a condition inverted, a statement removed, a constant shifted. A mutant the tests still pass is a line whose behaviour no test defends.

`.github/workflows/mutation.yml` mutates every target each night, split into shards that run in parallel.

## Targets

Targets are found in the tracked tree, and a new module or package is included the night after it is merged:

- **Go:** every Go module under `./` with a `_test.go` of its own. [gomutants](https://github.com/gomutants/gomutants) applies each mutant through `go test -overlay`, runs the tests that cover the mutated line, and compiles each survivor to drop the ones whose machine code is unchanged.
- **TypeScript:** every workspace package with a `vitest.config.ts` and source under `src/`, and every plugin under `plugins/` with a `vitest.config.ts` and source under `frontend/`. [Stryker](https://stryker-mutator.io) runs with its Vitest runner against the package's projects that do not run in a browser, through a config written at run time into `./.mutation/vitest/`. Test data the tests and their helpers read from outside the package is found from the relative paths in their source and kept in Stryker's sandbox: the folder a path names, or the folder of the file it names.

A target is named by its path under `./` with dashes (`libs-core-kernel`, `apps-desktop-notes-ui`, `plugins-views-plex-graph`), with `-go` or `-ts` appended where one folder holds both (`plugins-todos-go`, `plugins-todos-ts`). A renamed target starts with no cache and opens a new issue; the issue of the old name is no longer updated and is closed by hand. It takes one shard per 2000 lines of Go or 3000 lines of TypeScript, up to 48. Files are placed heaviest-first into the lightest shard, breaking ties by path. A TypeScript file weighs its lines. A Go file weighs the milliseconds the target's cache records for its mutants, and a file the cache has no mutant of weighs its lines at the milliseconds per line of the files it has; with no cache every file weighs its lines. A Go mutant costs what the tests that can kill it take, and a survivor runs the whole suite of every package that covers it, so a package used across the module can take longer than one shard: its files are spread over several, and a shard mutates the files it holds and excludes the others of their packages.

```bash
node tools/ci-mutation/shards.mjs          # every target and its shards
```

Neither tool writes to the checked-out source.

## The cache

Each target has one cache, the artifact `merged-cache-<target>` of the last run on `main` that saved it, kept 30 days: the gomutants cache of a Go module, or the Stryker incremental report of a package. It is no Actions cache, which evicts the entries read longest ago once the repository passes 10 GB, and a cache read once a night is always among them. Every shard starts from it and measures again only the mutants whose code or covering tests changed, and uploads the cache it ends with, renamed `<shard>.gomutants.json` or `<shard>.stryker.json`, as the artifact `cache-<shard>`.

After the shards, `cache.mjs` merges the target's cache. Each file is taken from the shard that holds it under the current shard count and the weights of the previous cache, which every shard read, and kept from the previous cache when that shard uploaded nothing. A shard that runs out of time uploads what it measured, and continues from there the next night. A change in shard count moves files between shards and keeps their results.

- **gomutants** keys a file by its path under the import path prefix its packages share, so a run of one package keys a file by its name alone. A shard keeps the entries of its own files, keyed as its run keys them, and writes `<shard>.paths.json` beside its cache with the module path of each key; the merge keys the shard's entries by module paths again and takes those of its own files. The merged cache keeps the identity gomutants checks before reusing anything (schema, module, tool version, tags, test flags, toolchain) and drops the coverage profile, which belongs to one shard's packages. An entry's test hash covers same-named tests in the other packages of the shard that wrote it, so after a change in shard count some entries miss and are measured again.
- **Stryker** renumbers its tests in each report, so the merge renames every test by its file, position and name. A test is kept, and a mutant still names it, only where the test file's recorded source is the file's source now; a mutant whose killing test is dropped is measured again. Stryker reports every file its incremental report holds, and a shard's report keeps the files the shard mutated.

On Sunday the shards read the cache only to place the files (`NUMEN_MUTATION_FRESH=true`) and measure every mutant again, which finds what reuse misses: an edit in a package a Go mutant's package imports, or a change Stryker's coverage does not detect. Their result is merged and saved as on any other night.

The Go shards read the build cache their module's own CI saves (`go-build-core-ubuntu-latest-`, `go-build-apps/desktop-`, `go-build-apps/mobile/notes-`) and write none.

## Efficacy

The lower bound is the number of kills divided by the sum of kills, survivors and timeouts. A timeout leaves the outcome unresolved. At 5% timeouts or more, the report marks efficacy as unmeasured and shows the lower bound. Below 5%, the lower bound is the score. The badge applies the same rule to the combined counts of all reports. A plugin target with unmeasured efficacy keeps its previous score and measurement date.

## The issues

Each target has at most one open issue labelled `mutation`, titled `Mutation survivors: <target>`. Every night its body is rewritten with the current survivors and the count of the run before, and a comment names the survivors that are new. The issue closes when efficacy reaches 85% or when no survivor or timeout is left. A run with unmeasured efficacy and no survivors keeps the issue unchanged. A closed issue is never reopened. A new issue with survivors names the closed one (`Follows #N`). A target with a shard that did not finish keeps its issue unchanged.

A survivor is killed by a stronger or new test: strengthen the test that already covers the line before you add one ([`process.md`](../../.agents/rules/process.md) §5). For the survivor `budget.go:42 CONDITIONALS_BOUNDARY: a > b → a >= b`, a test calls the function with `a == b` and asserts the result; the pull request is `test(flashcards-studio): ...` and changes `budget_test.go` only.

When no test can kill a survivor, the mutant is equivalent or the code is dead:

- an equivalent mutant behaves like the code on every input. It gets an inline directive with the reason, in the test pull request. Stryker reads `// Stryker disable next-line <Mutator>: <reason>` (also `disable all` and `restore`); gomutants reads `// gomutants:disable <MUTATOR> reason="<reason>"` on the same line, the next line, a function doc comment, or as a regexp. A directive whose reason is under three words or admits a missing test fails the checks `go/lint-config` and `ts/discipline`; the number of directives has no ceiling.
- dead code is removed in a separate `refactor` pull request, which leaves the test pull request as it is.

Production code does not change in a test pull request. CI fails a pull request of type `test` that changes a file other than tests, test support, `testdata`, `tests/`, `features/` and the Stryker config; a diff that only adds directives, or only changes the `"version"` of a `manifest.json` or `package.json`, passes (`tools/git-hooks/check-test-files.mjs`).

Interface copy is not mutated: it is in the JSON files of `locales/`, which Stryker does not read.

Test support is not mutated: files under `testing/`, `testsupport/` and `fixtures/` folders, `*_test.go`, `*.test.ts`, `*.stories.ts` and `testdata/`.

## Checking one file

```bash
node tools/ci-mutation/mutate.mjs --file apps/desktop/cards/ui/src/app/usePanels.ts
```

mutates one source file with the target that contains it, uses no cache, and prints each mutant that its tests do not detect. It is the check after writing tests against the survivors an issue lists.

## Running on a branch

```bash
gh workflow run mutation.yml --ref <branch> -f target=libs-core-kernel -f packages=./domain/vector/...
gh run list --workflow mutation.yml --branch <branch> --limit 1   # the run id
gh run watch <run id>
gh run download <run id> --name mutation-libs-core-kernel --dir .mutation/run
```

`packages` takes Go package patterns relative to the target, split by spaces or commas (`.`, `./usecase/vault`, `./domain/vector/...`), and mutates them in one shard named as the target; empty mutates the whole target in its usual shards. It applies to Go targets only. A package run measures cached timeouts again.

A run on a ref other than `main`, or of some packages, restores the target's cache and saves none, leaves the issues and the plugin scores as they are, and runs in the concurrency group `mutation-<ref>`, so it neither waits for the nightly nor replaces a run on another branch.

Each shard's job summary counts the mutants and lists the ones the tests do not notice, up to 1000. The artifact `mutation-<shard>` holds the gomutants (or Stryker) report `<shard>.json` in the Stryker schema and its HTML page, kept 14 days.

## Running a shard by hand

```bash
node tools/ci-mutation/mutate.mjs libs-core-kernel --shard 3/12   # writes ./.mutation/reports/libs-core-kernel-3-of-12.json
node tools/ci-mutation/issue.mjs libs-core-kernel --dry-run       # prints the issue body from the reports present
```

`NUMEN_MUTATION_WORKERS` sets the parallelism; it defaults to every core. A TypeScript target needs `@numen/ui`, `@numen/workbench` and `@numen/mobile-ui` built first.
