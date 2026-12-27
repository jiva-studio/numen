# The plugin registry

The plugin catalog of numen.md (`/plugins`) is built from one JSON file, the registry, which `.github/workflows/plugin-registry.yml` collects every night and publishes at `https://dl.numen.md/plugins/registry/latest.json`, with a copy kept under the date (`https://dl.numen.md/plugins/registry/<YYYY-MM-DD>.json`). It lists the plugins of this repository and the plugins published from their own GitHub repositories, each with its manifest fields, its README, its screenshots, its changelog, its third-party dependencies and their known vulnerabilities, the checks the registry runs and its test numbers.

## Plugins of this repository

Every folder of `plugins/` with a `manifest.json` is in the registry, except a folder whose manifest says `"isPublic": false`; an external plugin whose manifest at its latest release says so is left out too, and the id and repository of both still count in the collision check. The manual at docs.numen.md leaves out a plugin whose manifest says `"isPublic": false`, too. Its entry takes:

- the manifest, read against the schema of `manifest.proto`: besides its id, name and permissions, the settings, commands, tab kinds, file types of its readers, text kinds, themes, slots, connection types and search functions it contributes; a slot entry is titled by its own title, else by the title of the plugin's command or handler it runs, else by the title of the shared command in `libs/shared/protocol/commands.json`;
- the downloads: the `dependencies` of the manifest, each with the size of its file for every platform, read from the Content-Length of a HEAD request, else from the Content-Range total of a GET of the first byte, at each source URL in turn until one answers; a file whose SHA-256 the previous registry has a size for is not asked again, and `--offline` asks none;
- `README.md`: the text before `<!-- more -->` is the introduction the catalog search and the page description use, and the whole README is the Overview of the plugin page; its relative links and images, outside code, point at the file in the repository it was read from (`blob` for a link, `raw` for an image), at `main` for a plugin of this repository and at the release commit or tag for one of another;
- `screenshots/<name>-light.webp` and `screenshots/<name>-dark.webp`, one pair per screenshot;
- the version and the changelog: each commit that changed the plugin is a version, numbered as its build numbers it ([`version`](README.md#manifest-fields)); the version of the entry is that of the last one up to the commit the latest Numen release was built from, the version that release ships, and of the last one on `main` for a plugin no release ships yet; the changelog lists the versions whose commit is a feature or a fix, with its subject;
- the contributors: the people who wrote the commits that touched the folder, one per email address as `.mailmap` maps it, named as in their newest commit, with their commit counts, bots left out; online with a GitHub token, each also gets the login and avatar of their GitHub account from the commits API;
- the mutation score and the coverage of the nightly `mutation.yml` and `coverage.yml`, which merge their numbers into each plugin's quality file at `https://dl.numen.md/plugins/catalog/<id>/quality.json` ([quality file](#quality-file)), the file the registry reads;
- the tests of the folder, counted from the syntax trees of the source without running them, so commented-out code and text in strings do not count: the Go functions `go test` runs, `TestXxx(*testing.T)` and `FuzzXxx(*testing.F)` in `*_test.go`, read by `tools/plugin-registry/gosource` (a Go program on `go/parser`), TypeScript cases `it(` and `test(` in `*.test.ts` (an `.each` table counts once), and the stories exported from `*.stories.ts`, which run as browser tests; `node_modules`, `dist` and `testdata` are left out;
- the dependencies and their vulnerabilities, below.

## Dependencies

The Quality tab lists the third-party dependencies of a plugin, each with its version and SPDX license:

- the Go modules the `require` lines of its `go.mod` name without `// indirect`; the indirect ones are counted, not listed. The license is read from the license files (`LICENSE*`, `LICENCE*`, `COPYING*`, `UNLICENSE*`) at the root of the module, which `go mod download -json` puts in the module cache, by `tools/plugin-registry/licenses`, a Go program that classifies them with `github.com/google/licensecheck` and keeps the licenses that cover at least 75 percent of a file. `--offline` sets GOPROXY=off, so only modules already in the cache have a license; where Go is not installed none has;
- the npm packages of the `dependencies` of its `package.json`, not `devDependencies` or `peerDependencies`, at the version and with the `license` the root `package-lock.json` resolves them to; the packages those install, followed through `dependencies` and `optionalDependencies` as Node resolves them, are counted as indirect.

The modules and packages of this repository, `github.com/jiva-studio/numen/...` and `@numen/*`, are the Numen SDK and are not listed.

The vulnerabilities are those osv-scanner (`osv-scanner scan source --lockfile <file> --format json`) reports for the `go.mod` of the plugin, all its modules included, and those it reports in the root `package-lock.json` for the npm packages the plugin installs, one per group of aliases, each linked to its page on osv.dev. The Go standard library and the toolchain, which the go line of `go.mod` names, belong to the Go release and are left out.

Every entry, internal or external, has an `icon`: the lucide name its manifest gives in `contributes.icon`, else the first icon its manifest declares on a tab kind, a command, a slot or a setting, else the icon of its category (`agents` bot, `connections` plug, `engines` cpu, `readers` book-open, `themes` palette, `tools` wrench, `views` layout-panel-left). A name that has no icon file in `@lucide/vue` fails the collection; an external plugin whose manifest names an unknown icon keeps its previous entry, or is left out when it has none.

## Featured plugins

`featured` in `tools/plugin-registry/registry.json` lists the ids the catalog shows first, in order: the first three as cards with a screenshot, the first seven as the icons above the title. An id that is not in the registry fails the collection.

## Plugins of other repositories

`tools/plugin-registry/registry.json` lists the external plugins, each `{ "id", "repo", "author" }`: the plugin id, the GitHub repository as `owner/name` and the author's name. An id or a repository name equal to an id or a folder of `plugins/` is rejected, and only repositories of `jiva-studio` may use ids under `md.numen.`.

A repository of a plugin holds, at the tag of its latest GitHub release:

- `manifest.json`, whose `id` is the id listed in `tools/plugin-registry/registry.json`;
- `README.md`, with an introduction before `<!-- more -->`;
- `screenshots/<name>-light.webp` and `screenshots/<name>-dark.webp`;
- optionally `quality.json`, a [quality file](#quality-file), whose numbers the site shows as reported by the author;
- a LICENSE that GitHub recognizes.

The release carries one artifact per platform, named with the system (`darwin` or `macos`, `linux`, `windows`) and the architecture (`amd64`, `arm64`), for example `word-count-linux-amd64.tar.gz`. The notes of the releases are the plugin's changelog. A release is asked for with the ETag of the previous registry, and a release with the same tag and publication time keeps its previous entry and is not downloaded again; only its source is fetched again, so the vulnerabilities of its dependencies are scanned on every collection.

## Quality file

Every plugin, of this repository or another, has one quality file in the same format, at `https://dl.numen.md/plugins/catalog/<id>/quality.json`: the nightly `mutation.yml` and `coverage.yml` write those of this repository's plugins, and the registry copies the `quality.json` of an external plugin's latest release there after reading it.

```json
{
  "pluginId": "org.example.word-count",
  "measuredAt": "2026-12-06T04:00:00Z",
  "targets": [
    { "kind": "go", "mutationScore": 84.2, "coverage": 78.5, "measuredAt": "2026-12-06T04:00:00Z" },
    { "kind": "ts", "mutationScore": null, "coverage": 66.7, "measuredAt": "2026-12-06T04:00:00Z" }
  ],
  "tests": { "go": 40, "typescript": 120, "stories": 12 }
}
```

- `pluginId` is the id of the manifest; a file naming another plugin is ignored;
- each target is the Go code (`"go"`), the TypeScript code (`"ts"`) or the whole plugin (`null`), with a mutation score and a statement coverage in percent from 0 to 100, either `null` when not measured; a target with another kind, a second target of the same kind, and a target with neither number are left out;
- `tests` is optional and read only for external plugins: the tests of this repository's plugins are counted in their folders; a count that is not a non-negative integer is 0;
- a file with no target and no test is ignored.

## Checks

The registry runs these checks itself and shows them on the Quality tab of each plugin page, above the vulnerabilities, the dependencies and the tests. The permissions are on the Contributions tab and the dates of the changes on the Changelog tab, not here.

| Check                                                                                                                                                            | Internal                                                                                                                                                                                                                                                                | External                                        |
| ---------------------------------------------------------------------------------------------------------------------------------------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ----------------------------------------------- |
| `manifest`: the manifest matches the schema                                                                                                                      | yes                                                                                                                                                                                                                                                                     | yes                                             |
| `license`                                                                                                                                                        | the repository's                                                                                                                                                                                                                                                        | the repository's, from GitHub                   |
| `readme`: README with an introduction                                                                                                                            | yes                                                                                                                                                                                                                                                                     | yes                                             |
| `screenshots`: at least one, in light and dark                                                                                                                   | yes                                                                                                                                                                                                                                                                     | yes                                             |
| `permissions`: a warning when the current version added permissions                                                                                              | yes                                                                                                                                                                                                                                                                     | yes                                             |
| `artifacts`: a SHA-256 for each artifact                                                                                                                         |                                                                                                                                                                                                                                                                         | yes                                             |
| `attestation`: `gh attestation verify --format json` of each artifact against `trustedSigners`, `github-hosted` runner and release commit SHA                    | latest Numen release, online where gh is installed: each build its feed names, downloaded once and verified again only when the release commit, the builds or the policy change; a plugin it ships takes its provenance, and a feed that cannot be read fails the check | where gh is installed                           |
| `tests`: passed, or a warning when no test was counted; the counts are in the tests section                                                                      | yes                                                                                                                                                                                                                                                                     | from `quality.json`                             |
| `mutation`: passed when every measured mutation score is at least 80 percent, else a warning; not run when none is measured; the scores are in the tests section | yes                                                                                                                                                                                                                                                                     | from `quality.json`                             |
| `stories`: every Vue component is shown by a story                                                                                                               | yes                                                                                                                                                                                                                                                                     | in the source at the tag                        |
| `manual`: a page of the manual names the plugin                                                                                                                  | yes                                                                                                                                                                                                                                                                     |                                                 |
| `network`: whether the plugin makes network requests (information, never a failure)                                                                              | yes                                                                                                                                                                                                                                                                     | in the source at the tag                        |
| `vulnerabilities`: no known vulnerability in the dependencies                                                                                                    | online, where osv-scanner is installed                                                                                                                                                                                                                                  | online, where osv-scanner and git are installed |

`stories`: a Vue component is a `.vue` file under `frontend/`, and it has a story when a `*.stories.ts` of the plugin imports or re-exports that file by a relative path, read from its syntax tree. Not run for a plugin without a `frontend/` folder or without components.

`manual`: a page of `apps/docs/src/content/docs` (`.md` and `.mdx`) names the plugin when its text has the manifest `name` or the `id`, as a whole word and in the same case. The blocks `apps/docs/tools/manual.mjs` generates between the BEGIN AUTOGEN and END AUTOGEN marks list every plugin and are left out. The check lists the addresses of the pages on docs.numen.md.

`network`: whether the plugin makes requests that can reach the internet, read statically from the syntax trees of the code that is not a test, story, fixture or test data (Go by `tools/plugin-registry/gosource`, TypeScript and the `<script>` blocks of `.vue` files by the `typescript` package; comments do not count), and from the manifest; calls made inside dependencies are not traced. A request to the app's own server or to the person's own machine is not a network request. It lists:

- the Go client calls: `http.Client`, `http.Transport`, `http.DefaultClient`, `http.Get`, `http.Head`, `http.Post`, `http.PostForm`, `http.NewRequest`, `net.Dial`, `net.Dialer`, `tls.Dial`, `websocket.Dial` and `grpc.Dial` or `grpc.NewClient`, each resolved by the import path of its package (`net/http`, `net`, `crypto/tls`, `google.golang.org/grpc`, and `github.com/gorilla/websocket`, `github.com/coder/websocket`, `nhooyr.io/websocket` or `golang.org/x/net/websocket`), under any import name (a plugin that only serves HTTP makes no request). The calls of a file count unless every `http://`, `https://`, `ws://` or `wss://` string literal and every `host:port` string literal of a loopback host of that file names a loopback host; a file with no such literal calls an address it is given (a server the person configures, as in connections-llm), so its calls count;
- the frontend calls under `frontend/`: `fetch(…)` of the global function, `new XMLHttpRequest`, `new WebSocket(…)` and `new EventSource(…)`. A call counts when its target is a string or template literal that starts with an absolute `http(s)://`, `ws(s)://` or `//` URL of a host that is not loopback, and that host is listed. A relative path (`/…`, `./…`) and a URL of `localhost`, `*.localhost`, `127.x.x.x`, `[::1]` or `0.0.0.0` do not count. A call whose target is not a literal (a variable, or a template literal that starts with `${`) counts when the plugin's frontend code names a host in a URL literal, and does not otherwise;
- the hosts of the `http://` and `https://` string literals of that code, without IP addresses, `localhost`, the reserved names (`.test`, `.example`, `.invalid`, `.localhost`, `.local`, `example.com`, `example.org`, `example.net`) and the XML namespace hosts `www.w3.org`, `purl.org`, `www.idpf.org` and `www.daisy.org`;
- the `frameOrigins` of the manifest and the hosts its `dependencies` are downloaded from;
- "Opens links in your browser" for the `link:open` permission: the link opens in the person's browser, not in the plugin, so it is no request of the plugin.

The answer is yes when there is a counted client call, a framed origin or a download.

For an external plugin, the source is fetched at the commit of its release tag by `tools/plugin-registry/revision.mjs`: a shallow fetch into a bare repository without git config, credentials, hooks, submodules or LFS, its regular files written from the object database (symbolic links and submodules left out) within 10,000 files, 64 MiB in all and 8 MiB per file. Where git is not installed, the fetch fails or the source breaks a limit, `stories` and `network` are left out, the vulnerabilities are not scanned and no dependency is listed.

The security audit (`tools/plugin-audit`) reads the same source of the latest release of each external plugin, as it reads a folder of `plugins/`, and records the release commit. It reads each plugin of this repository at the commit the latest Numen release was built from, the commit its tag and its attestation name, and records it under the version that commit gives the plugin; a version that has a record is not audited again, and a record whose commit does not give the plugin the version it names is dropped. A release without a `manifest.json` of the listed id, or one whose source breaks a limit, gets a failing audit record for that commit.

## Building it locally

```
node tools/plugin-registry/collect.mjs --out .registry --offline
NUMEN_PLUGIN_REGISTRY_FILE=$PWD/.registry/latest.json npm run build --prefix apps/landing
```

The collect needs Go, which reads the Go code of each plugin, and the `typescript` package. `--offline` also skips the vulnerability scan and reads Go licenses from the module cache only. `--quality <dir or https URL>` reads `catalog/<id>/quality.json` of each plugin under it; `tools/plugin-registry/quality-from-run.mjs` writes that folder from the artifacts of a `mutation.yml` run and a `coverage.yml` run. `--quality-out <dir>` writes `catalog/<id>/quality.json` of each external plugin fetched under it, the folder the workflow publishes at `plugins/`. Without NUMEN_PLUGIN_REGISTRY_FILE the site reads the published registry, and a registry it cannot read fails the build.
