---
title: Semantic Search Over 65 Million Characters in One SQLite File
description: Chunk size, int8 versus PCA, a binary first pass, and sqlite-vec partition costs, measured on a 65-million-character book corpus in a single SQLite file.
publishedAt: 2026-12-02
author: Aleksei Leontev
tags:
  - search
  - sqlite
  - local-ai
  - benchmarks
draft: false
---

If you keep personal journals, reading notes, PDFs, and EPUB books on your laptop, keyword search only gets you halfway. You remember a passage about a king refusing to break a vow, or a Russian paragraph that parallels an English note from two years ago, and you do not remember the exact phrasing.

Cloud tools like Google NotebookLM or ChatGPT Projects can search uploaded documents by meaning, but they require sending private notes and books to a remote server and cap how many sources fit in a notebook. On the local side, semantic search plugins in Electron note apps hit a different limit. Storing raw JSON embeddings in folders like `.smart-env` and holding an index in JavaScript memory works fine for a few hundred short notes, then stalls the editor and pushes RAM past several gigabytes once you add a few dozen 500-page PDFs or EPUBs.

Even when the index fits in memory, long books break naive retrieval. Slicing a 600-page book into fixed 200-word or 500-word blocks packs three or four ideas into every chunk. A specific sentence gets diluted by the surrounding paragraphs, so the index surfaces broad summaries and misses the exact line you wanted.

Before building semantic search into a local workspace, we ran experiments on a real multi-language book corpus to measure what actually controls recall, disk size, and latency inside a single SQLite file.

## The 65-million-character test corpus

Synthetic text hides real indexing bugs, so we used a real library: the Mahabharata in three languages (the Ganguli English prose translation, the BORI critical edition in transliterated Sanskrit, and the Russian academic translation), plus four smaller reference texts. After dropping scans with broken OCR and duplicate editions, the corpus came to roughly 65 million characters of digital text.

We embedded the corpus with `bge-m3` at 1,024 dimensions through a hosted embedding API, not on the laptop, and stored everything in a single SQLite database using `modernc.org/sqlite` (v1.56) with bundled `sqlite-vec` (v0.1.9) in WAL mode (`synchronous = NORMAL`). Unless noted otherwise, the SQLite and CPU numbers below were recorded in August 2026 on an AMD Ryzen 7 6800U laptop (16 threads, AVX2).

Cutting the corpus into overlapping reading windows and smaller search chunks produced about 37,000 reading windows and 146,000 searchable chunks, roughly 2,200 chunks per megabyte of text. That 146,000-chunk index is the main one below; two experiments use smaller indexes, and they are labeled where they appear.

## Chunk size decides whether a passage is found at all

Most discussions of local RAG focus on which embedding model or vector database to pick. In our tests, chunk size mattered more than either.

We took one passage and one cross-language query that paraphrased a single sentence inside it, then embedded four chunks of different lengths centered on that exact sentence. Nothing about the model or the index changed between rows.

| Chunk size | Cosine similarity |
| :--- | ---: |
| 25 words | 0.75 |
| 50 words | 0.65 |
| 100 words | 0.54 |
| 200 words | 0.52 |

<figure>
<svg viewBox="0 0 680 240" xmlns="http://www.w3.org/2000/svg" role="img" aria-label="Bar chart showing cosine similarity dropping as chunk size grows from 25 to 200 words, falling below the 0.64 best competing passage threshold">
<text x="56" y="18" fill="var(--ink)" font-size="12" font-weight="700">Cosine similarity by chunk size</text>
<text x="648" y="18" fill="var(--muted)" font-size="10.5" text-anchor="end">Same passage, same cross-language query</text>
<line x1="56" y1="40" x2="648" y2="40" stroke="var(--border)" stroke-width="1" />
<line x1="56" y1="80" x2="648" y2="80" stroke="var(--border)" stroke-width="1" />
<line x1="56" y1="120" x2="648" y2="120" stroke="var(--border)" stroke-width="1" />
<line x1="56" y1="160" x2="648" y2="160" stroke="var(--border)" stroke-width="1" />
<line x1="56" y1="200" x2="648" y2="200" stroke="var(--border-strong)" stroke-width="1.25" />
<text x="48" y="44" fill="var(--muted)" font-family="var(--font-mono)" font-size="10" text-anchor="end">0.80</text>
<text x="48" y="84" fill="var(--muted)" font-family="var(--font-mono)" font-size="10" text-anchor="end">0.60</text>
<text x="48" y="124" fill="var(--muted)" font-family="var(--font-mono)" font-size="10" text-anchor="end">0.40</text>
<text x="48" y="164" fill="var(--muted)" font-family="var(--font-mono)" font-size="10" text-anchor="end">0.20</text>
<text x="48" y="204" fill="var(--muted)" font-family="var(--font-mono)" font-size="10" text-anchor="end">0</text>
<rect x="92" y="50" width="76" height="150" rx="3" fill="var(--rust)" />
<rect x="240" y="70" width="76" height="130" rx="3" fill="var(--lime)" />
<rect x="388" y="92" width="76" height="108" rx="3" fill="var(--chip)" stroke="var(--border-strong)" stroke-width="1.25" />
<rect x="536" y="96" width="76" height="104" rx="3" fill="var(--chip)" stroke="var(--border-strong)" stroke-width="1.25" />
<line x1="56" y1="72" x2="648" y2="72" stroke="var(--rust)" stroke-width="1.5" stroke-dasharray="5 4" />
<text x="644" y="64" fill="var(--rust)" font-size="10.5" font-weight="600" text-anchor="end">Best competing passage (0.64)</text>
<text x="130" y="44" fill="var(--rust)" font-family="var(--font-mono)" font-size="11" font-weight="700" text-anchor="middle">0.75</text>
<text x="278" y="64" fill="var(--ink)" font-family="var(--font-mono)" font-size="11" font-weight="700" text-anchor="middle">0.65</text>
<text x="426" y="86" fill="var(--muted)" font-family="var(--font-mono)" font-size="11" font-weight="700" text-anchor="middle">0.54</text>
<text x="574" y="90" fill="var(--muted)" font-family="var(--font-mono)" font-size="11" font-weight="700" text-anchor="middle">0.52</text>
<text x="574" y="116" fill="var(--muted)" font-size="10" text-anchor="middle">rank 401</text>
<text x="574" y="129" fill="var(--muted)" font-size="10" text-anchor="middle">of 36,560</text>
<text x="130" y="220" fill="var(--ink)" font-size="11.5" font-weight="600" text-anchor="middle">25 words</text>
<text x="278" y="220" fill="var(--ink)" font-size="11.5" font-weight="600" text-anchor="middle">50 words</text>
<text x="426" y="220" fill="var(--muted)" font-size="11.5" text-anchor="middle">100 words</text>
<text x="574" y="220" fill="var(--muted)" font-size="11.5" text-anchor="middle">200 words</text>
</svg>
<figcaption>At 25 and 50 words, the target passage scores above the best competing passage (0.64). At 100 and 200 words, surrounding prose dilutes its vector below that line; at 200 words it ranks 401st.</figcaption>
</figure>

The highest score any other chunk in the corpus reached for that query was about 0.64. At 25 words (0.75), the right passage would rank first by a wide margin; at 50 words (0.65) it would still lead, but only just. At 200 words, its score dropped to 0.52 and it ranked **401st of 36,560 chunks** (this ranking used a set of 36,560 chunks, not the full 146,000-chunk index). No reader scrolls to result 401.

The same dilution showed up when we mixed personal notes with books. We placed 157 note vectors alongside 146,000 book chunks (roughly a thousand-to-one ratio) and recorded the best rank each of six queries reached. Ranking is purely by similarity with no corpus weighting, so the imbalance alone did not bury the notes. Notes cut into the same small chunks as books ranked 2, 7, 19, 1, 91, and 7,865, which is uneven too. Indexing the same notes whole (283 to 357 words each) was worse on five of the six queries: 2,045, 4, 318, 3, 127, and 14,510. Indexing note titles alone ranked near-randomly.

Non-Latin scripts and transliteration add a second constraint: token budgets. Dense transliterated Sanskrit cost up to three times as many tokens as English for the same text, and at 350 words per chunk more than a fifth of the chunks overflowed a 512-token model window. Cutting on existing section boundaries:

| Chunk size | Chunks | Median tokens | Over 512 tokens |
| :--- | ---: | ---: | ---: |
| 350 words | ~9,100 | 488 | 22.6% |
| 250 words | ~13,200 | 350 | 0.6% |
| 200 words | ~16,400 | 281 | 0.2% |

One practical failure also turned up during extraction: splitting chunks by line breaks looks reasonable until an EPUB stores an entire book on four lines, producing a single chunk of a million characters. Chunking has to respect character and word budgets regardless of how the source file uses newlines.

## Dimensions cost more than bits

At full `float32` precision, 1,024 dimensions take 4,096 bytes per vector. Across roughly 146,000 chunks, raw vectors alone take 597 MB, and the working SQLite file grew to about 1.6 GB on disk. On a personal laptop, an index that size competes for disk and page cache with everything else the user has open.

To shrink the index, you can either keep all dimensions and reduce precision per number, or keep precision and reduce dimensions (through PCA or truncation). We measured both across all ~146,000 vectors by checking top-20 agreement against the same model's full `float32` ranking.

| Representation | Bytes / vector | Vector data size | Top-20 agreement |
| :--- | ---: | ---: | ---: |
| `float32`, 1,024 dims | 4,096 | 597 MB | 1.00 |
| **`int8`, 1,024 dims** | **1,024** | **149 MB** | **0.98** |
| PCA to 512 dims | 2,048 | 299 MB | 0.74 |
| PCA to 256 dims | 1,024 | 149 MB | 0.73 |
| First 256 dims (truncated) | 1,024 | 149 MB | 0.48 |
| 1-bit binary, 1,024 dims | 128 | 19 MB | 0.53 |
| PCA to 64 dims | 256 | 37 MB | 0.37 |
| First 64 dims (truncated) | 256 | 37 MB | 0.13 |

<figure>
<svg viewBox="0 0 680 260" xmlns="http://www.w3.org/2000/svg" role="img" aria-label="Scatter plot of vector index size in megabytes versus top-20 agreement percentage with float32, highlighting int8 1024d at 149 MB and 98 percent agreement">
<text x="58" y="18" fill="var(--ink)" font-size="12" font-weight="700">Index size vs. top-20 agreement</text>
<text x="647" y="18" fill="var(--muted)" font-size="10.5" text-anchor="end">~146,000 chunks, vs. full float32</text>
<line x1="58" y1="42" x2="647" y2="42" stroke="var(--border)" stroke-width="1" />
<line x1="58" y1="84.5" x2="647" y2="84.5" stroke="var(--border)" stroke-width="1" />
<line x1="58" y1="127" x2="647" y2="127" stroke="var(--border)" stroke-width="1" />
<line x1="58" y1="169.5" x2="647" y2="169.5" stroke="var(--border)" stroke-width="1" />
<line x1="58" y1="212" x2="647" y2="212" stroke="var(--border-strong)" stroke-width="1.25" />
<line x1="58" y1="42" x2="58" y2="212" stroke="var(--border-strong)" stroke-width="1.25" />
<line x1="153" y1="42" x2="153" y2="212" stroke="var(--border)" stroke-width="1" />
<line x1="248" y1="42" x2="248" y2="212" stroke="var(--border)" stroke-width="1" />
<line x1="343" y1="42" x2="343" y2="212" stroke="var(--border)" stroke-width="1" />
<line x1="438" y1="42" x2="438" y2="212" stroke="var(--border)" stroke-width="1" />
<line x1="533" y1="42" x2="533" y2="212" stroke="var(--border)" stroke-width="1" />
<line x1="628" y1="42" x2="628" y2="212" stroke="var(--border)" stroke-width="1" />
<text x="50" y="46" fill="var(--muted)" font-family="var(--font-mono)" font-size="10" text-anchor="end">100%</text>
<text x="50" y="88.5" fill="var(--muted)" font-family="var(--font-mono)" font-size="10" text-anchor="end">75%</text>
<text x="50" y="131" fill="var(--muted)" font-family="var(--font-mono)" font-size="10" text-anchor="end">50%</text>
<text x="50" y="173.5" fill="var(--muted)" font-family="var(--font-mono)" font-size="10" text-anchor="end">25%</text>
<text x="50" y="216" fill="var(--muted)" font-family="var(--font-mono)" font-size="10" text-anchor="end">0%</text>
<text x="58" y="229" fill="var(--muted)" font-family="var(--font-mono)" font-size="10" text-anchor="middle">0</text>
<text x="153" y="229" fill="var(--muted)" font-family="var(--font-mono)" font-size="10" text-anchor="middle">100</text>
<text x="248" y="229" fill="var(--muted)" font-family="var(--font-mono)" font-size="10" text-anchor="middle">200</text>
<text x="343" y="229" fill="var(--muted)" font-family="var(--font-mono)" font-size="10" text-anchor="middle">300</text>
<text x="438" y="229" fill="var(--muted)" font-family="var(--font-mono)" font-size="10" text-anchor="middle">400</text>
<text x="533" y="229" fill="var(--muted)" font-family="var(--font-mono)" font-size="10" text-anchor="middle">500</text>
<text x="628" y="229" fill="var(--muted)" font-family="var(--font-mono)" font-size="10" text-anchor="middle">600</text>
<text x="352" y="249" fill="var(--muted)" font-size="10.5" text-anchor="middle">Vector index size (MB)</text>
<polyline points="76,121.9 200,45.4 625,42" fill="none" stroke="var(--border-strong)" stroke-width="1.25" stroke-dasharray="3 3" />
<line x1="200" y1="45.4" x2="200" y2="212" stroke="var(--rust)" stroke-width="1.25" stroke-dasharray="4 3" opacity="0.65" />
<text x="207" y="201" fill="var(--rust)" font-family="var(--font-mono)" font-size="9.5" font-weight="600">149 MB</text>
<text x="252" y="201" fill="var(--muted)" font-size="9.5">same storage</text>
<circle cx="625" cy="42" r="4.5" fill="var(--ink)" />
<text x="615" y="56" fill="var(--ink)" font-size="10.5" font-weight="600" text-anchor="end">float32 1024d</text>
<text x="615" y="69" fill="var(--muted)" font-family="var(--font-mono)" font-size="9.5" text-anchor="end">597 MB · 100%</text>
<circle cx="200" cy="45.4" r="9" fill="var(--rust)" opacity="0.16" />
<circle cx="200" cy="45.4" r="5.5" fill="var(--rust)" stroke="var(--paper)" stroke-width="1.5" />
<text x="213" y="54" fill="var(--rust)" font-size="11.5" font-weight="700">int8 1024d</text>
<text x="213" y="67" fill="var(--rust)" font-family="var(--font-mono)" font-size="10" font-weight="600">149 MB · 98%</text>
<circle cx="342" cy="86.2" r="4.5" fill="var(--muted)" />
<text x="352" y="96" fill="var(--ink)" font-size="10.5" font-weight="600">PCA 512</text>
<text x="352" y="109" fill="var(--muted)" font-family="var(--font-mono)" font-size="9.5">299 MB · 74%</text>
<circle cx="200" cy="87.9" r="4.5" fill="var(--muted)" />
<text x="211" y="97" fill="var(--ink)" font-size="10.5" font-weight="600">PCA 256</text>
<text x="211" y="110" fill="var(--muted)" font-family="var(--font-mono)" font-size="9.5">149 MB · 73%</text>
<circle cx="200" cy="130.4" r="4.5" fill="var(--muted)" />
<text x="211" y="139" fill="var(--ink)" font-size="10.5" font-weight="600">First 256</text>
<text x="211" y="152" fill="var(--muted)" font-family="var(--font-mono)" font-size="9.5">149 MB · 48%</text>
<circle cx="76" cy="121.9" r="4.5" fill="var(--lime)" stroke="var(--paper)" stroke-width="1" />
<text x="86" y="128" fill="var(--ink)" font-size="10.5" font-weight="600">1-bit coarse</text>
<text x="86" y="140" fill="var(--muted)" font-family="var(--font-mono)" font-size="9.5">19 MB · 53%</text>
<circle cx="93.2" cy="149.6" r="4.5" fill="var(--muted)" />
<text x="104" y="160" fill="var(--ink)" font-size="10.5" font-weight="600">PCA 64</text>
<text x="104" y="172" fill="var(--muted)" font-family="var(--font-mono)" font-size="9.5">37 MB · 37%</text>
<circle cx="93.2" cy="189.4" r="4.5" fill="var(--muted)" />
<text x="104" y="188" fill="var(--ink)" font-size="10.5" font-weight="600">First 64</text>
<text x="104" y="200" fill="var(--muted)" font-family="var(--font-mono)" font-size="9.5">37 MB · 13%</text>
</svg>
<figcaption>At the same 149 MB footprint (vertical dashed guide), keeping all 1,024 dimensions at int8 preserves 98% top-20 agreement, while PCA 256 drops to 73% and truncating to the first 256 dimensions falls to 48%.</figcaption>
</figure>

Look at the three rows that all cost 1,024 bytes per vector (149 MB total). Keeping every dimension at one byte (`int8`) preserved 98% agreement with `float32`. Spending the same 149 MB on 256 PCA-projected dimensions dropped agreement to 73%. Truncating to the first 256 numbers dropped it to 48%, because `bge-m3` does not sort its dimensions by importance.

The 1-bit binary row looks weak on its own (53% top-20 agreement), yet it only takes about 19 MB for the entire 65-million-character corpus. That makes it useful as a first-stage filter rather than a final ranker.

## Two-stage search in a single SQLite file

Instead of scanning 149 MB of `int8` vectors on every keystroke, we split semantic retrieval into two stages inside the same SQLite database.

First, `sqlite-vec` scans the binary vectors (a `bit[1024]` column of a `vec0` table, about 19 MB) and pulls an oversized candidate pool. On a separate index of 65,261 chunks (the Ganguli translation plus a few hundred notes) tested across 18 queries, pulling 8 candidates per requested result (160 candidates for a top-20 query) recovered on average 94% of the exact `int8` top 20, and 69% on the worst query. Pulling 12× or 16× candidates nudged the average to 97%, while the coarse scan cost grew roughly linearly with `k` (from about 12 ms at `k = 40` to 32 ms at `k = 200` and 116 ms at `k = 800`). Numen uses the same factor of eight.

Second, SQLite fetches the 160 corresponding `int8` blobs and computes exact dot products in Go to rerank them, taking under half a millisecond. Separately, replacing `float32` with `int8` in the working index of the full corpus shrank the SQLite file from about 1.6 GB to 613 MB, cut cold load time in half (10 seconds to 5), and trimmed search latency from 36 ms to about 32 ms, with identical top-6 results across the acceptance set.

In October 2026 we measured the whole hybrid query on the Ryzen 7 6800U: the lexical, name, and meaning searches together took about 32 ms when run one after another and about 12 ms when run in parallel. That 32 ms is a coincidence with the vector-only figure above, not the same measurement. On the embedding side, a pool of ONNX Runtime sessions with batches sorted by token length (less padding) raised throughput 4.6 times over a single session with naive padding.

## Dead ends

Two ideas that looked obvious on paper failed when we measured them.

### Partition keys in `sqlite-vec` charge per partition walked

A natural way to organize a library is to partition vectors by book or by cluster using `sqlite-vec` partition keys. To test the overhead, we kept about 16,000 vectors and the same unfiltered query constant, changing only the number of partitions.

| Partitions | Vectors / partition | Build time | Unfiltered search |
| :--- | ---: | ---: | ---: |
| None | 16,382 | 0.2 s | 1.9 ms |
| 18 | 911 | 0.2 s | 2.1 ms |
| 64 | 256 | 0.3 s | 6.1 ms |
| 256 | 64 | 0.4 s | 24 ms |
| 1,024 | 16 | 1.0 s | 92 ms |
| 4,096 | 4 | 3.3 s | 276 ms |
| 16,382 | 1 | 48.7 s | 1,067 ms |

The cost is flat at roughly 65 microseconds per partition walked, regardless of how many vectors each partition holds. A partition per book across 10,000 books would spend about two-thirds of a second walking partition metadata before comparing a single vector. Storing the cluster or book ID in a regular metadata column had no walk penalty (under 2 ms whether filtered or not). Partition keys only pay off when every query filters to a small number of partitions; for a global library search, they are a trap.

### CoreML on Apple M4 ran nearly 13 times slower than CPU

On Apple Silicon, enabling the CoreML execution provider in ONNX Runtime feels like a free speedup. We tested `Xenova/multilingual-e5-small` (INT8, 118 MB plus a 17 MB tokenizer) on a MacBook Air M4 (10 cores, 24 GB RAM, macOS 26.6.2, ONNX Runtime 1.23.0) over 30 passages and 20 English and Russian queries.

| Provider (M4) | Cold time | Peak RSS | Accuracy |
| :--- | ---: | ---: | :--- |
| CPU (`libonnxruntime`) | 0.95 s | 430 MB | 20/20 rank #1 or #2 |
| CoreML EP | 12.2 s | 1.3 GB | 20/20 rank #1 or #2 |

CoreML was nearly **13 times slower** and used almost **3 times more RAM** than plain CPU execution. The runtime logged repeated `E5RT` exceptions across transformer layers because the quantized model takes dynamic, unbounded sequence lengths that CoreML's compiler could not map cleanly, causing fallback thrashing. On the same M4 machine, CoreML also failed to compile our quantized speech and document-layout ONNX models outright. Plain CPU execution via ONNX Runtime's NEON kernels was faster, leaner, and predictable.

## What the measurements leave out

The acceptance set for the representation table is six questions wide (and 18 questions for the coarse-pool recall sweep), which is enough to separate `int8` from truncated vectors, not enough to promise a universal recall rate across other domains.

Agreement compares quantized vectors against `bge-m3` at full precision, not against a human reader. Where the base model misses a passage, `int8` reproduces the miss. No query in the acceptance set surfaced a passage from the transliterated Sanskrit critical edition under any configuration; whether that stems from model coverage, transliteration tokenization, or verse chunking is still open.

Embedding all ~146,000 chunks of this corpus with `bge-m3` through a hosted API took about 10 minutes and cost roughly ten cents. Embedding on a laptop CPU is much slower, and its speed depends on the model and the chunk length. We have not measured a corpus of this size with the ONNX Runtime pipeline Numen now uses, so we give no local figure here.

Finally, the 12 ms to 32 ms figures cover lexical plus two-stage vector search only. Adding a neural cross-encoder reranker on CPU improves ordering on ambiguous queries, at the cost of extra latency per query.

## Where NotebookLM or cloud RAG is the better tool

Local semantic search is a trade-off, not a universal upgrade. If privacy and offline access are not constraints, and you want immediate synthesis across 20 to 50 PDFs with a frontier model, NotebookLM or a hosted workspace takes zero setup and gives you stronger multi-document reasoning than a local retrieval index.

Cloud tools also fit better when your questions are broad and analytical ("compare how these four papers define causality") rather than locating a specific paragraph in a personal archive. And on a machine with tight storage, keeping hundreds of megabytes of local vector indexes and ONNX weights for occasional queries is rarely worth the disk space.

## How this shaped Numen

These numbers dictated how search works in [Numen](/), our local-first workspace for Markdown notes, PDFs, EPUBs, and audio transcripts.

Numen stores exact match, FTS5 lexical search, and two-stage `sqlite-vec` semantic search in one local SQLite file, with no separate vector server and no JSON embedding folders stalling the editor. Following the chunk-size results above, a note is split into sections at its headings, and each section is cut into 50-word search chunks (10 words of overlap) inside 200-word windows (40 words of overlap). A chunk whose text did not change keeps its vector, so editing one section re-embeds at most the chunks of that section, and identical chunks reuse vectors by SHA-256 content hash.

The model that ships by default is smaller than the one measured above: `multilingual-e5-small`, quantized, 384 dimensions, 118 MB plus a 17 MB tokenizer. Harrier 270M (344 MB) and `bge-m3` (1,024 dimensions, 569 MB) are one setting away for libraries where recall matters more than embedding speed, and any embedding endpoint can take over through a connection.

Lexical search is ready immediately while local ONNX embeddings build in the background on CPU. Embedding a hundred full-length books on local CPU is long background work, and cross-script retrieval over niche languages still depends on the model's training data. Whether text leaves your machine depends on that setting: with a local embedding model, nothing does; with a remote embedding endpoint, the text of each chunk and of each query is sent to it. Once the vectors exist, searching the 613 MB index of this corpus by meaning took about 32 ms on the Ryzen 7 laptop.
