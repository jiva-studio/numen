# The target layout

The tree below is the target of `libs/core/kernel`, `libs/shared/note` and the Go side of `apps/desktop`. A new package goes where the tree says; a package that sits elsewhere in main moves here when it is touched for another reason.

```text
libs/shared/note/                      the domain; imports nothing of this repository and does no I/O
├── domain/                      entities, value objects, identifiers, refusals, rules over values
├── markdown/                    reading and editing the text of a note's file
├── edit/                        edit operations over a note's text
├── textfile/                    the format of a text version's file
└── ulid/                        the identifiers of notes; time and entropy come in as arguments

libs/core/kernel/                       the hexagon
├── domain/<area>/               small packages of the core's own concepts (settings, theme, connections, the index and its chunking and vector shapes, search sources, plugin information) and their sentinel errors; never imported by a plugin or the SDK
├── port/<name>port/             the interfaces use cases require, interfaces several use cases share, at most five methods each; an interface with one consumer is in that use case's package
├── usecase/<noun>/              a bounded context that holds several use cases, one scenario per file, each isolated from the others, with its request and result types and the interfaces only it consumes
├── adapter/
│   ├── cli/                     driving: the command line; parses arguments, calls use cases, prints
│   ├── window/                  driving: cut by wire service, one adapter type per RPC service; no object holds them all
│   ├── index/                   driven: the SQLite index; stores and reads, never cuts or ranks
│   ├── settings/                driven: the settings file, its lock and its on-disk layout
│   ├── keychain/                driven: the system keychain and the credentials file beside the settings
│   ├── plugin/                  driving: the calls a plugin makes to the core (hostendpoint, hosttext, hostvault, hostsearch, hostevents, indexsweep)
│   └── plugindirs/              the folders of this machine that plugins are discovered from
├── internal/
│   ├── adapter/
│   │   ├── filesystem/          driven: vault reader, writer, watcher, identity files
│   │   ├── clock/               driven: the machine clock and a settable clock for tests
│   │   ├── trash/               driven: the operating system's trash
│   │   ├── plugin/              the plugin host: its roles, the processes of the plugins, and the *bridge packages that call a plugin for the core
│   │   ├── themefiles/          driven: the theme files of this machine and of the plugins
│   │   └── (one folder per other technology: provision, appstate, machine, entropy)
│   ├── adapterlib/              code several adapters share and that is not a port (broadcast, watchhub, wire)
│   └── testsupport/             helpers for tests
└── container/                   the composition root, wiring only: entry points here, its parts in internal/

libs/core/platform/              what this machine supplies to the core of a desktop process: data paths, the key store, the plugin host; the windows and the command line start from it

apps/cli/                        the command line: cmd/numen/ parses the locations and calls container

apps/desktop/                    thin shells
├── <window>/cmd/<binary>/       main: flags, then app.Run (notes and cards)
├── notes/app/                   the window application: options, toolkit, menus, quit, wiring of the toolkit to the container
└── shell/                       pieces only this application uses (shutdown, version)
```

## What each folder may import

- `libs/shared/note/*` imports the standard library and its own siblings only, along the edges the `go/note-library` check lists.
- `domain/<area>` imports the standard library, `libs/shared/note/domain`, its sibling areas, `libs/plugin/catalog/manifest`, `libs/plugin/catalog/when` and `libs/shared/pathscope`; `go/domain-layer` holds the list.
- `port/*` imports `domain/<area>`, `libs/shared/note/domain` and the standard library.
- `usecase/*` imports `port`, `domain/<area>`, `libs/shared/note` and no other use case.
- A driven adapter imports `port`, `libs/shared/note` and its technology; it imports no other adapter.
- A driving adapter imports `usecase`, `libs/shared/note` and the generated protocol; it imports nothing under `port/`.
- `container` imports everything and returns no adapter type.
- `apps/desktop` and `apps/cli` import `container`, the toolkit and the types `container` hands out.

## Where a type is declared

- A fact about notes, vaults, links, cards or text, or a value both a use case and a port exchange: `libs/shared/note/domain`.
- The vocabulary of a port that is not about notes (a stored vector, a plugin's information), and the errors a caller tests: `domain/<area>`.
- The request and result of one scenario: its use case package.
- A shape that exists only to cross a wire: the generated protocol, mapped in the driving adapter.
