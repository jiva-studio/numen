# Chat History

Chat History keeps a conversation in the plugin store of the vault where the question was asked. The history service saves the question before dispatch and writes the full answer when the run ends. Only the first successful start grants permission to send the question.

Each pair occupies one file named `turn-<chatId>-<position>.json` with a 16-digit position. The catalogue holds titles, dates, message identities, deletion records and the current operation. Recovery checks the intended replacement against the committed pair and finishes pending deletions. Manual deletion and expiry hide the chat before removing its pairs and asking Numen Agent to forget its context. The catalogue keeps each deleted identity and retries unacknowledged cleanup on subsequent reads. A damaged catalogue or a missing catalogue with remaining pairs returns an error.

The service serializes changes for each vault within the plugin process. Multiple independent writers to one vault require host-level exclusion.

## Service

The service `md.numen.agents.chat.history` accepts JSON at `POST /md.numen.agents.chat.history/<method>`. Each request names the window's vault in `vaultId`. The service checks it against the host's `Numen-Vault` header. Request and response examples for all methods are in [testdata/api](testdata/api).

Use a lowercase UUID for the chat and fresh UUIDs for each run, question and answer. The first question has an empty `parentId`. Each continuation names the previous answer. Send the question to the agent only when `BeginTurn` returns `isStarted: true`.

Keep visible text in client memory during generation. Call `FinishTurn` once with sequence 1 and all text received, including on stop or failure. An identical retry has the same effect as one call. A failure includes an error message. A crash before the final write leaves the question and loses the streamed text. A pending answer with no active run has `isInterrupted: true`. Finish it with `interrupted` and empty text before continuing.

`ListChats` defaults to `lastMessageAt` in descending order. It also supports `lastModifiedAt` and ascending order. The cursor belongs to the vault, sort order and catalogue revision. Start a new page sequence when the revision changes. `WatchChanges` emits the latest revision after a change. The TypeScript client yields a result for each revision or a final failure. Cancelling closes the stream.

`GetMessages` returns the last page in chronological order by default. Use `messageId` to include a specific message, or `beforeId` or `afterId` for an adjacent page. Both reads default to 20 items and accept up to 100.

## Chat list tool

`chat_list` uses the same archive query as `ListChats`. The host supplies the vault. The optional arguments are `sort`, `order`, `limit` and `cursor`. For example, `{"sort":"lastModifiedAt","order":"desc","limit":10}` returns the ten most recently changed chats. Keep the sort and order when passing `nextCursor` as `cursor` for the next page.

Each entry in `chats` contains `chatId`, `title`, `createdAt`, `lastMessageAt`, `lastModifiedAt` and a `link` to the whole chat. Dates are UTC. The host checks `vault:read`. The **List chats** setting controls whether the plugin offers its tools to agents and MCP clients. Turning it off also blocks calls from clients that kept an earlier listing.
