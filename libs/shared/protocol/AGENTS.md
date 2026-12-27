# Protocol Schemas and Contracts

The conventions shared across all languages in this repository are in `AGENTS.md` at
the root. This file defines specific rules for `libs/shared/protocol`. Where wire types and clients belong, and which library a client goes to, is the skill [`nm-place-library`](../../../.agents/skills/nm-place-library/SKILL.md).

Protocol architecture requires one service per subject domain, with clients
generated automatically from `.proto` definitions.

## Generated code is never edited

`*.pb.go` and `*_pb.ts` come from `buf generate`. A change is made in the
`.proto`, and the code is generated again; `make generate-check` fails on a tree whose
generated code is out of date with the schema it came from.

A window's own type that mirrors a message is written by hand and mapped field
by field. Where a window passes a structural type directly to the client, the
two match by their field names alone and a rename breaks the match.

## A service is one subject

A subject is what a client queries, named in one word. A query about a
subject belongs to that single service, and a binary mounts a service whole.

A file path is a storage location, not a domain subject. Two separate concepts
associated with the same file remain two distinct subjects.

A subject a window and a plugin both ask about is one service, mounted whole on
the window and on the host endpoint, and the host endpoint has no copy of it
under another name (`VaultsService`, `ConnectionCallService`, `SearchService`). The host endpoint
names the plugin by its token and checks the permission of each call there; a
request that names a plugin names only the one the token names. A service only
one of them serves keeps its name (`Host...` for the host endpoint).

## Callers and paths are not message content

Who calls is metadata of the transport: the bearer token of a plugin, or the header
`Numen-Caller` of a window. An interceptor or the handler reads it there and never learns
it from a field of the request.

A message names a file of a vault by its path inside the vault, with slashes. An
absolute path stands only where the message is about the place on this machine: the
folder of a vault or the settings file.

## Pairs that stay two

A pair of window and host methods merges when one handler answers both from the same request and response. These stay two, because the sides ask different questions:

- `NoteService.RenameNote` renames the note a window has open and answers a conflict with prose the caller never saw and `is_index_outdated`. `HostNoteService.RenameNote` renames a path of the vault the plugin's identity works through the arranger and has neither.
- `VaultService.GetVaultState` and `GetCurrentVault` answer for one window: its vault, its scan and its id by `window_id`. `HostVaultService.GetHostVault` answers for the plugin's identity, with the vault unset when none is shown. Mounting `VaultService` whole on the host endpoint would need a host `WatchVaultChanges`, which no plugin asks for.
- `NoteService.ResolveAddresses` resolves addresses and the wikilinks of a text across vaults (`vault_id`, `is_crossed`). `HostLinkService.ResolveLinks` resolves the links of one note path into `HostLink`s. `MediaService.ResolveAddress` resolves a media address and is another subject.
- `FileService.ReadTextFile` and `WriteTextFile` move the UTF-8 text of a file of the vault the window shows, with a size limit and `is_index_outdated`. `HostFileService.ReadFile` and `WriteFile` move the bytes of a file of the vault the plugin's identity works in.
- `WorkspaceService.ReadOpenTabs` gives a window back the tabs and the layout written for its vault, so it opens them again. `HostWindowService.ReadOpenTabs` tells a plugin which tabs the window shows and which one is active, as `OpenTab`s without the layout.
- `FileService.MoveFile` and `RemoveFile` act on the vault the window shows and answer with the move, the trash path, the notes left dangling and `is_index_outdated`. `HostFileService.MoveFile` and `RemoveFile` act on the vault the plugin's identity works in, against a `baseline` of the file, and answer with a count.
- `NoteService.ListBacklinks` answers a window with `Backlink`s: the note each link is written in and its role on both sides. `HostLinkService.ListBacklinks` answers a plugin with `HostLink`s, resolved as its other link calls answer, and an error code.
- `ProviderConnectionService.ListRowOptions` serves the Connections page: any connection by id, for the operations the page names, with the provider's detail when the list fails. `ConnectionCallService.ListRowOptions` serves a plugin: a connection among the rows of one of its operations, and nothing about a connection outside them.

## A service the core answers through a provider shares its method names

A window or host service that the core answers by calling a plugin's provider service names each method as the provider service does, so one call reads the same at both ends: `FileService` and `FileProviderService` (`FetchFile`, `DropDownload`, `GetDownloadProgress`), `RemoteVaultService` and `VaultProviderService` (`ListRemoteVaults`), `ConnectionCallService` and `ProviderService` (`Call`). Their messages carry the service prefix on the provider side (`FileProviderServiceFetchFileRequest`). Any other method name two services share is a pair listed above.

## An error code is a successful response; a status code is not

A call that cannot be served at all — nothing mounts it, the transport is
shutting down — fails with a status code. A call that was served and returned a negative result —
a name already taken, a vault not in the list — sets the `ErrorCode`
field on the response message instead, and the result field stays unset. A client reading the status to tell the two apart is
reading the wrong signal. This is a convention expressed in the shape of each
response message; no lint checks it yet.

## Names

A method is a verb and a noun — `GetSettings`, `WriteNote`, `ListReviewDays`.
Where the subject the service names is the object of the verb, the method is the verb alone:
`PluginLifecycleService.Ping`, `Shutdown` and `Configure` act on the plugin, and
`ConnectionCallService.Call` and `ProviderService.Call` call the connection and the provider.
A reference field is named after the message it points at. An enum's zero value
either means nothing or is one of the meanings, and which it is is written down.

## Totality

An enum added to the schema does not compile until every place that handles it
has a case for the new value. `libs/core/kernel/internal/testsupport/totality.go` iterates over
an enum's own descriptor and provides `CheckHandled`, `CheckProduced` and `RoundTrip`; a
hand-written union keyed against a generated enum is what this replaces.

## A list that grows with time is paged

A list bounded by the person's own disk over an in-process transport needs no
paging. One that grows with time — a day added for every day reviewed — does.
