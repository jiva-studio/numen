# Numen Compute

Connects Numen to the Numen Compute server for embeddings and chat, so that a device without a model of its own can search by meaning and run the agent. The device holds no key of a provider: it signs in with its identity and calls only the Compute server.

<!-- more -->

## What You Can Do

- **Search by meaning with the vectors of the server**: Add a connection of the type Numen Compute in Connections, then choose Connection as the source of Vector Embeddings and pick it there. Vector Embeddings then has the server turn the text of each chunk and each search query into a vector. Only those texts leave the device; their paths and ids stay.
- **Run the agent on the phone**: The phone finds the connection on its own and the Numen agent chats through it. On a computer, add the connection to the rows of the Numen agent, or of any other plugin that chats.

## How it works

The connection type serves the operations `llm.embed`, `llm.profile`, `llm.chat` and `llm.models`, as the OpenAI-compatible server of Language model services does, so Vector Embeddings and the agent use it the way they use any other connection. Every device detects one connection of the type, named Numen Compute, so a shell that declares no rows for an operation finds it.

The plugin signs in to the sign-in server with the identity of this device, as Numen Sync does, but for a session of its own: the host signs the challenge under the id of this plugin, so the session is one for Compute and is never shared with Numen Sync. A session lasts an hour. The plugin renews it when a call comes within a minute of its end, and signs in again once when the Compute server refuses it. Without an identity on this device the process does not run.

The plugin calls the OpenAI-compatible embeddings endpoint of the server, `/v1/embeddings`, with the session as the bearer; the server passes the request to the embedding provider as it is and counts its tokens. The profile of the connection is the model of the server, `intfloat/multilingual-e5-large` (1024 values, 512 tokens), with the prefixes `query: ` and `passage: ` the e5 models expect; Vector Embeddings adds them to the texts. Vectors of another model are refused: the plugin needs an update when the server changes its model.

A chat goes to the OpenAI-compatible chat completions endpoint, `/v1/chat/completions`, streamed, with the model of the row; a row that names none asks `google/gemini-3.8-flash`. The models a row can choose are those the server lists at `/v1/models`, the default first.

A call over a limit of the account is answered 429 with `reset_at` in the body; the connection fails as rate limited with the wait until then, and Vector Embeddings pauses the indexing until it ends. The plugin then shows the health item "Numen Compute chat limit reached until <date>", or the search limit for embeddings, on its page and on the phone in the menu of vaults; the next call of that service the server answers clears it. A server that does not answer, or refuses the session after a new sign-in, sets the connection aside for a while.

## Settings

- **Compute server**: The address of the Numen Compute server, `https://compute.numen.md` by default.
- **Sign-in server**: The address of the server this device signs in to for Compute, `https://sync.numen.md` by default.

Both addresses must be `https`, or `http` on this computer, and the plugin follows no redirect: the session never goes to another host in clear text. A session is used only for the addresses it was opened for; after a change of either, the plugin signs in again.

The connection has one field, **Parallel requests**, 1 by default. A row of it has one, **Model**, the chat model.

## Privacy

What leaves the device, who receives it and what the server keeps is in the [Numen Compute Privacy Policy](https://numen.md/compute/privacy).
