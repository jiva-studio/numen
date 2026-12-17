# Numen Compute

Transcribes recordings and finds notes by meaning on the Numen Compute server, so that a computer or a phone without the models of its own can do both. The device holds no key of a provider: it signs in with its identity and calls only the Compute server.

<!-- more -->

## What You Can Do

- **Transcribe recordings on the server**: The plugin adds a connection of the type **Numen Compute** to the Connections page. A plugin that transcribes through its connections can use it for `speech.transcribe`. A recording is sent as a WAV file; the plugin refuses any other file, and one longer than the call allows, before it sends anything.
- **Search by meaning with the vectors of the server**: The plugin is a search source. Chosen as the search source, it has the server turn the text of each chunk into a vector, and each search query too. The vectors stay on this device, and the index of Numen finds the chunks nearest a query. Only the texts of the chunks, in order, and the queries leave the device; their paths and ids stay.

## How it works

The plugin signs in to the sign-in server with the identity of this device, as Numen Sync does, but for a session of its own: the host signs the challenge under the id of this plugin, so the session is one for Compute and is never shared with Numen Sync. A session lasts an hour. The plugin renews it when a call comes within a minute of its end, and signs in again once when the Compute server refuses it. Without an identity on this device the process does not run.

Each call names itself with a random request id, sent again when the call is retried after a new sign-in, so the server counts it once. The texts of chunks go in batches of at most 32, each cut to 8 KiB at a whole character, and the source answers one call of the index at a time. A text gets the prefix `passage: ` and a query `query: `, as the e5 models expect; the prefixes are part of the recipe of the vectors, `compute|intfloat/multilingual-e5-large|1024|512|mean|e5-prefixes`. Vectors of another model are refused: the plugin needs an update when the server changes its model.

A call over a limit of the account fails until the limit allows it again: `speech.transcribe` lets the core try the next connection, with the wait. A search without the server leaves Numen with the search by words.

## Settings

- **Compute server**: The address of the server that transcribes and embeds, `https://compute.numen.md` by default.
- **Sign-in server**: The address of the server this device signs in to for Compute, `https://sync.numen.md` by default.

Both addresses must be `https`, or `http` on this computer: the session never goes to another host in clear text.

## Privacy

What leaves the device, who receives it and what the server keeps is in the [Numen Compute Privacy Policy](https://numen.md/compute/privacy).
