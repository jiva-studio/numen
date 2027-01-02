# Search by meaning

Search finds passages about an idea even when they use other words. The notes, books and recordings are indexed into vectors in the background. Search by words works meanwhile.

## Settings of Vector Embeddings

- **Source**: **Local model** (default; runs on this computer, no service) or **Connection** (a service added on the **Connections** page; it may charge).
- **Model** (local): E5 small (default, 118 MB), Harrier 270M (344 MB), BGE-M3 (569 MB).
- **Smallest piece of text to index for meaning**: 40 characters by default. Shorter pieces are found by words only.
- **Longest chunk of a note, in tokens**: 256 by default.

Changing the model or connection indexes the vault again. For a large vault this takes hours.

## Problems

- A rejected key or a required payment stops indexing; the status bar names the connection and the reason.
- A rate limit pauses indexing until the service allows more.
- A result that is missing can be below the threshold: see the **Search relevance** settings.
