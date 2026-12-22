# Numen Compute

Connects Numen to the Numen Compute server for embeddings, chat and transcription, so that a device without a model of its own can search by meaning, run the agent and transcribe recordings. The device holds no key of a provider: it signs in with its identity and calls only the Compute server.

<!-- more -->

## What You Can Do

- **Search by meaning with the vectors of the server**: Add a connection of the type Numen Compute in Connections, then choose Connection as the source of Vector Embeddings and pick it there. Vector Embeddings then has the server turn the text of each chunk and each search query into a vector. Only those texts leave the device; their paths and ids stay.
- **Run the agent on the phone**: The phone finds the connection on its own and the Numen agent chats through it. On a computer, add the connection to the rows of the Numen agent, or of any other plugin that chats.
- **Transcribe a recording**: Choose **Transcribe with Numen Compute** on the menu of an audio file. The plugin sends the file to the server and writes what the server heard as the transcript of the recording, with the time of each stretch of speech. The task list shows the transcription while it runs, and the reason when it fails.

## How it works

The connection type serves the operations `llm.embed`, `llm.profile`, `llm.chat` and `llm.models`, as the OpenAI-compatible server of Language model services does, so Vector Embeddings and the agent use it the way they use any other connection. Every device detects one connection of the type, named Numen Compute, so a shell that declares no rows for an operation finds it.

The plugin signs in to the sign-in server with the identity of this device, as Numen Sync does, but for a session of its own: the host signs the challenge under the id of this plugin, so the session is one for Compute and is never shared with Numen Sync. A session lasts an hour. The plugin renews it when a call comes within a minute of its end, and signs in again once when the Compute server refuses it. The plugin runs on a device without an identity: its first chat, embedding or transcription creates the identity of the device through the host call GetOrCreateIdentity before it signs in; signing and the list of models create none. The session keeps the account it was opened for, and the plugin signs in again when the identity of the device changes.

While **Transcribe with Numen Compute** is on, the plugin reads the identity of the device and its live session as soon as it starts and every minute, as the host sends no event for the identity; it never signs in for that and creates no identity. It offers the agent `transcript_create` while the device holds an identity and the last sign-in, which a use of Numen Compute made, gave it a session; a missing identity or a sign-in the server refuses takes the tool away; no live session, as in a process just started, and a server that does not answer change nothing. The plugin calls the host call ReportToolsChanged each time the answer differs from the last one the host was notified of, so the host lists its tools again, and then keeps the answer in its data folder; a process starts from that answer, and a listing in a process just started waits up to 5 seconds for the first check. A check that got no answer, or whose report the host did not take, is repeated at the next minute.

The plugin calls the OpenAI-compatible embeddings endpoint of the server, `/v1/embeddings`, with the session as the bearer; the server passes the request to the embedding provider as it is and counts it against the allowance. The profile of the connection is the model of the server, `intfloat/multilingual-e5-large` (1024 values, 512 tokens), with the prefixes `query: ` and `passage: ` the e5 models expect; Vector Embeddings adds them to the texts. Vectors of another model are refused: the plugin needs an update when the server changes its model.

A chat goes to the OpenAI-compatible chat completions endpoint, `/v1/chat/completions`, streamed, with the model of the row; a row that names none asks `google/gemini-3.1-flash-lite`, the free model of the server, which an account without a plan may use too. The models a row can choose are those the server lists at `/v1/models`: the default first, then the others the list marks free, then the rest. A model outside the plan of the account is refused with 403 `MODEL_NOT_IN_PLAN`: the chat is sent once more, without a new sign-in, with the first model the account may use that the server marks free, and only where it lists none the call stops as needing payment. The list never signs in and creates no identity: while a session lives it is asked with the session and names the models the account may use; without one, or when the server ended it, it is asked with no bearer and names the public list.

The type also serves `speech.dictate`, a dictation: the plugin reads the sound of the audio session of the core the call names, which needs the permission `audio:read` and which the core gives only to the plugin it routed the call to, and streams it to the streaming recognition of the server, `/v1/listen` over WebSocket, in the protocol of Deepgram as it is. The call sends the text while the person dictates, each part first as an interim text and then as a final one, and the call ends once the session is closed and the server has sent the rest. A session the server refuses when the stream opens signs in again once.

The plugin serves `GetUsage` of its service `md.numen.compute`: the used part of the monthly allowance in whole percent and the time it resets, which it reads from `/v1/usage` of the server. The phone asks for it when the list of vaults or the subscription page opens. The read creates no identity: a device without one gets an error and no server is asked. With an identity the plugin signs in for a session kept for this read alone, so a look at the usage does not count as a use of Numen Compute: the agent is offered no `transcript_create` for it, and the server is not asked for its models.

Chat, search by meaning, dictation and transcription share one monthly allowance of the account, which starts again on the day of purchase, or without a subscription on the day the account was created. A call over it is answered 429 with `reset_at` in the body; the connection fails as rate limited with the wait until then, and Vector Embeddings pauses the indexing, for at most an hour before one new try. The plugin then shows the health item `limit`, "Monthly limit reached until <date>", or "Free use is paused until <date>" for the code `FREE_POOL_EXHAUSTED`, with the local date, on its page and on the phone in the menu of vaults. The next call of any of them the server answers clears it. A server that does not answer, or refuses the session after a new sign-in, sets the connection aside for a while.

The handler of the shared command `app:file.createText` is titled **Transcribe with Numen Compute** and covers every `audio/*` file. It sends the file as it is, in any format, as the body of `/v1/listen` of the server with the session as the bearer: the server passes it to Deepgram's pre-recorded API unchanged, with Nova-3 in its many-language mode, punctuation and the speech cut into utterances. Nothing is decoded, cut or converted on the device. Each utterance becomes a segment of a text version of kind `transcript`, kept in the plugin's folder of the vault's store as `<hash of the recording>.jsonl`; a recording whose bytes were transcribed before is not sent again. A call over the limit fails the task with the date the limit ends and shows the limit item.

With **Transcribe automatically** on, the plugin declares `onFilesChanged:audio/*` and transcribes, in the background, every recording the file change feed names as added or changed that has no transcript of this plugin. On its first run, and when the feed resets, it reads every recording of the vault. Audio Transcription is another plugin and keeps its own transcripts: with both set to transcribe automatically, each recording is transcribed twice, and with both on, the menu of a recording shows both handlers.

## Settings

- **Compute server**: The address of the Numen Compute server, `https://compute.numen.md` by default.
- **Sign-in server**: The address of the account server this device signs in to for Compute, `https://account.numen.md` by default.
- **Transcribe automatically**: Transcribe every recording in the vault that has no transcript of Numen Compute. Off by default.
- **Transcribe with Numen Compute**: The agent transcribes recordings in Numen Compute instead of on this device: it is offered the tool `transcript_create` of this plugin in place of the one of Audio Transcription. On by default. The tool is offered only while this device holds an identity and a session opened by using Numen Compute; the plugin never signs in to offer it. Otherwise the agent keeps the tool of Audio Transcription.

Both addresses must be `https`, or `http` on this computer, and the plugin follows no redirect: the session never goes to another host in clear text. A session is used only for the addresses it was opened for; after a change of either, the plugin signs in again.

The connection has one field, **Parallel requests**, 1 by default. A row of it has one, **Model**, the chat model.

## Privacy

What leaves the device, who receives it and what the server keeps is in the [Numen Compute Privacy Policy](https://numen.md/compute/privacy).
