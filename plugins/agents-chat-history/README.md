# Chat History

Chat History keeps a conversation in the plugin store of the vault where the question was asked. The history service saves the question before dispatch, checkpoints visible output and records the outcome of the run. A repeated request for the same run reports its state. Only the first successful start grants permission to send the question.

The store holds one record per turn. Long answers have separate text segments. The catalogue holds titles, dates and message identities for paged reads. After an interrupted write the service rebuilds the catalogue from the committed records. The store is marked private before the first record is written.

The service serializes changes for each vault within the plugin process. Multiple independent writers to one vault require host-level exclusion.

## Service

The service `md.numen.agents.chat.history` accepts JSON at `POST /md.numen.agents.chat.history/<method>`. Each request names the window's vault in `vaultId`. The service checks it against the host's `Numen-Vault` header. Request and response examples for all methods are in [testdata/api](testdata/api).

Use a lowercase UUID for the chat and fresh UUIDs for each run, question and answer. The first question has an empty `parentId`. Each continuation names the previous answer. Send the question to the agent only when `BeginTurn` returns `isStarted: true`.

Number `AppendOutput` and `FinishTurn` updates consecutively from 1. A retry of the latest update with the same content has the same effect as a single call. `FinishTurn` records `completed`, `stopped`, `failed` or `interrupted`. A failure includes an error message. After a restart, a pending answer with no active run has `isInterrupted: true`. The caller can finish the run with the next sequence number. An interrupted finish uses empty text and preserves the saved output.

`ListChats` defaults to `lastMessageAt` in descending order. It also supports `lastModifiedAt` and ascending order. The cursor belongs to the vault, sort order and catalogue revision. Start a new page sequence when the revision changes. `WatchChanges` emits the latest revision after a change.

`GetMessages` returns the last page in chronological order by default. Use `messageId` to include a specific message, or `beforeId` or `afterId` for an adjacent page. Both reads default to 20 items and accept up to 100.

`SearchChats` searches titles and visible messages in the open vault, optionally restricted to `chatId`. The search uses case-insensitive literal matching and reads the archive directly. A blank query has no hits. A query can contain up to 128 Unicode code points.

The response holds up to 50 hits, ordered by the latest message date, then chat ID. A title match precedes the matching messages of that chat, newest first. A title hit has no message ID and shows the beginning of the latest question when present. Each message hit identifies the message and shows up to 256 code points around the first match. A failed read or a changed catalog returns an error.

## Chat list tool

`chat_list` uses the same archive query as `ListChats`. The host supplies the vault. The optional arguments are `sort`, `order`, `limit` and `cursor`. For example, `{"sort":"lastModifiedAt","order":"desc","limit":10}` returns the ten most recently changed chats. Keep the sort and order when passing `nextCursor` as `cursor` for the next page.

Each entry in `chats` contains `chatId`, `title`, `createdAt`, `lastMessageAt`, `lastModifiedAt` and a `link` to the whole chat. Dates are UTC. The host checks `vault:read`. The **Chat tools** setting controls whether the plugin offers its tools to agents and MCP clients. Turning it off also blocks calls from clients that kept an earlier listing.
