# Worked examples

Each example shows the placement the skill states, in code that follows it.

## A small backend: `plugins/tools-updater`

The plugin asks a release feed for the newest build, compares it with the running one and serves the result to its frontend.

```text
backend/
├── main.go                         # server.Run(service.Mount)
├── service/                        # Mount and mount (mount.go), one handler per method (check.go, status.go)
├── api/                            # the JSON messages, the service name and the method names
├── usecase/updates/                # Checker: asks for the newest build and decides what the status is
├── domain/release/                 # what a release is and how builds are compared (manifest.go, evaluate.go)
└── internal/adapter/
    ├── feed/                       # fetches the manifest over HTTP
    └── environment/                # reads the installation from the environment of the process
```

- `usecase/updates` declares `Fetcher`, the interface it needs from the outside. `Mount` builds the real adapters (`feed.New()`, `environment.GetInstallation()`) and passes them to `mount`; a test calls `mount` with a fake `Fetcher`.
- `domain/release` holds the rules of comparing builds, which are tested with no network.
- `feed` is the adapter to the network. It imports the domain it fills and nothing of `service`.
- A handler (`newCheckHandler`) decodes the request, calls the `Checker` and converts its status into the message of `api`.
- The permission is `link:open`, consent to open external links; it does not gate the requests of the backend.
- The settings `channel` and `endpoint` are declared in the manifest and reach `Checker.Configure` through `SetUpdateConfig`.

Placing a new feature here: a new rule about builds goes in `domain/release`; a new source of manifests is a new adapter behind `Fetcher`; a new message goes in `api` and in the fixtures of `testdata/api/`.

## A backend over the vault: `plugins/views-flashcards-studio`

The plugin runs scenarios over notes in a vault: cards, decks, review, schedules.

- `backend/ports` declares what the scenarios require, in their vocabulary: `Clock`, `Entropy`, `VaultReader`, the writers, the queries and the stores. A use case does not depend on how the host implements them.
- `backend/domain` holds `format`, `projection` and `review`; `backend/usecase` holds the scenarios (`cards`, `flashcards`, `presets`, `neighborhood` and the others).
- `backend/internal/adapter/hostports` builds the vault ports over the host clients. The clock, the machine and the JSON of the review log are adapters beside it.
- `backend/assembly` builds the use cases from their ports, which keeps `service` within its size limit.
- `backend/wire` holds the conversions to `api` (`cardwire`, `presetwire`, `reviewwire`, `filewire`, `apierror`) and the command and tool bindings (`cardcommands`, `cardtools`).
- `service` holds the handlers and is the only package that calls `hostports.New`, so a use case is tested with a fake port.

Placing a new feature here: a new question the scenarios ask of the vault is a method of a port in `ports`, answered in `hostports`, with a fake in the tests; a new scenario is a function of a package under `usecase` that takes ports.

## Host clients and closing: `plugins/readers-pdf/backend/service/mount.go`

- `App.Mount` builds each host client from the environment, once: `host.NewTextClientFromEnv`, `NewStoreClientFromEnv`, `NewHostFromEnv`, `NewQueueClientFromEnv`.
- It passes them to the use cases as narrow interfaces such as `host.FileReader` and `document.LiveTexts`, so fakes replace them in tests.
- It registers the API (`s.NewAPI(api.Service)`), the page route, the commands (`command.Mount`) and what to close (`s.AddCloser`).
- The engine is the adapter `internal/adapter/pdfium`; `backend/pdf` holds the types of what is read from a PDF. The use cases `document` and `extract` know neither the engine nor `service`.
- The manifest declares `vault:read` and `vault:write`, the permissions the vault calls need; the host rejects a call of a backend without them.

Placing a new feature here: a new host call is a client built in `Mount` and passed down as an interface; a new permission is added in the manifest in the change that adds the call.

## A frontend and its segments: `plugins/tools-updater/frontend`

```text
frontend/
├── index.ts          # UpdateParts (the api and the timer), activate: creates the model, registers the view
├── api/updater.ts    # the JSON messages, matching backend/api
├── api/wire.ts       # createApi(SERVICE) behind the UpdateApi interface
├── model/updates.ts  # createUpdates(deps): state and actions; imports UpdateApi as a type only
├── lib/release.ts    # pure: formatReleaseDate, getPlatformMessage
├── lib/t.ts          # t: the texts of locales/ beside frontend/, one file per language
├── ui/               # the humble views: UpdateIndicator.vue, UpdatePopover.vue
└── types.ts, styles.css
```

- The direction is `ui` to `model` to `api` to `lib`: `model/updates.ts` imports the types of `api`; `lib/release.ts` imports `../types` and `./t` and none of the other segments.
- `activate` takes `UpdateParts` with the real parts as the default, so `index.test.ts` and `model/updates.test.ts` pass fakes.
- `api/updater.test.ts` reads the JSON files of `testdata/api/`, which the Go tests of the backend read as well. The frontend never imports a Go package, and the backend never imports a TypeScript file.
- The plugin imports `@numen/plugin-sdk` and `@numen/ui` and nothing else of the repository.

For a slice inside a larger frontend, `plugins/readers-pdf/frontend/reader` has `lib/hand.ts`, `model/scroll.ts` importing `../lib/hand`, and `ui/Reader.vue`; the direction is the same.

Placing a new feature here: a new calculation goes in `lib` with its test, a new piece of state in `model`, a new backend call in `api` (type, wire method, fixture), and a new component in `ui`; `index.ts` changes only when a registration or a real part is added.
