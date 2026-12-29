# Chat History

Chat History keeps a conversation in the plugin store of the vault where the question was asked. The history service saves the question before dispatch and writes the full answer when the run ends. Only the first successful start grants permission to send the question.

| File                            | Contents                                                                      | Written                                            |
| ------------------------------- | ----------------------------------------------------------------------------- | -------------------------------------------------- |
| `chat-<chatId>-<runId>.json`    | a question and its answer                                                     | once, when the answer ends                         |
| `chat-<chatId>-name.json`       | the name a person gave the chat                                               | on each rename                                     |
| `pending-<chatId>-<runId>.json` | a question without its answer                                                 | when it is asked, and removed when the answer ends |
| `chat-retention.json`           | how long the chats are kept: `{"unit": "months", "count": 6}`                 | when a person changes the setting                  |
| `catalog.json`                  | the list of the chats: titles, dates, message identities and deletion records | on each change                                     |

The manifest declares the `chat-*.json` files as data of the vault, so they are on every device with the vault. Two devices never write the same turn, and the turns of a chat are ordered by the time of the question. The other files belong to one device. The service compares the catalogue with the files when it opens a vault, after a failed write and when the host reports changed files, and builds a missing or damaged catalogue again. A deletion that was interrupted is finished on the next read.

A chat that is deleted or expires on one device is deleted on the others. A turn added on another device in the meantime stays, as a chat of that turn.

`chat-retention.json` is the **Keep chats** setting of the vault, common to its devices, and the last change wins. Without the file, and with a damaged one, chats are kept forever. Each check of the expiry reads the file again. **Delete data** keeps it.

An expired chat is not deleted at once: newer turns or a longer period from another device may not have arrived yet. The service notes in `catalog.json` when it first found the chat expired, and deletes it when all of these hold:

- the chat is still expired by the turns and the setting of that moment. The note is removed when it is not;
- the note is at least 24 hours old. It starts again when the device made no check for more than 48 hours;
- the service has checked the chats for at least two minutes without a pause. A sleep of the device or a stop of the service starts this time again.

The chat stays in the list meanwhile. A period that a person confirms in **Keep chats** deletes the counted chats at once.

The service serializes changes for each vault within the plugin process. Multiple independent writers to one vault require host-level exclusion.

## Service

The service `md.numen.agents.chat.history` accepts JSON at `POST /md.numen.agents.chat.history/<method>`. Each request names the window's vault in `vaultId`. The service checks it against the host's `Numen-Vault` header. Request and response examples for all methods are in [testdata/api](testdata/api).

Use a lowercase UUID for the chat and fresh UUIDs for each run, question and answer. The first question has an empty `parentId`. Each continuation names the previous answer. Send the question to the agent only when `BeginTurn` returns `isStarted: true`.

Keep visible text in client memory during generation. Call `FinishTurn` once with sequence 1 and all text received, including on stop or failure. An identical retry has the same effect as one call. A failure includes an error message. A crash before the final write leaves the question and loses the streamed text. A window that closes or reloads while the agent answers sends `interrupted` for its unfinished runs. A pending answer with no active run has `isInterrupted: true`. Finish it with `interrupted` and empty text before continuing.

`ListChats` defaults to `lastMessageAt` in descending order. It also supports `lastModifiedAt` and ascending order. The cursor belongs to the vault, sort order and catalogue revision. Start a new page sequence when the revision changes. `WatchChanges` emits the latest revision after a change. The TypeScript client yields a result for each revision or a final failure. Cancelling closes the stream.

`GetMessages` returns the last page in chronological order by default. Use `messageId` to include a specific message, or `beforeId` or `afterId` for an adjacent page. Both reads default to 20 items and accept up to 100.

## Chat list tool

`chat_list` uses the same archive query as `ListChats`. The host supplies the vault. The optional arguments are `sort`, `order`, `limit` and `cursor`. For example, `{"sort":"lastModifiedAt","order":"desc","limit":10}` returns the ten most recently changed chats. Keep the sort and order when passing `nextCursor` as `cursor` for the next page.

Each entry in `chats` contains `chatId`, `title`, `createdAt`, `lastMessageAt`, `lastModifiedAt` and a `link` to the whole chat. Dates are UTC. The host checks `vault:read`. The **List chats** setting controls whether the plugin offers its tools to agents and MCP clients. Turning it off also blocks calls from clients that kept an earlier listing.
