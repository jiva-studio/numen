---
title: "Pure-Go SQLite FTS5 at 100,000 Notes: The Tuning That Made It Slower"
description: "Benchmarks of a pure-Go SQLite FTS5 index over 1,000 to 100,000 notes: bulk-load advice that slowed indexing 1.7x, and a fifth of CPU in the SQL parser."
publishedAt: 2026-12-01
author: "Aleksei Leontev"
tags:
  - sqlite
  - fts5
  - golang
  - benchmarks
draft: false
---

Plain Markdown files in a folder are easy to back up, diff, and open ten years from now. They stop feeling fast once a vault grows past ten thousand notes, or after you import a few thousand book clippings and research excerpts. Opening the app turns into a multi-second pause while something re-walks and re-parses the folder, and typing into a search box stalls while the filesystem gets scanned or a background job holds a lock.

The standard fix is to treat the `.md` files on disk as the only source of truth and maintain a single local SQLite database as a disposable index. If the database is deleted or falls behind, the application rebuilds it from the folder without losing a byte of user data. For a desktop application written in Go, `modernc.org/sqlite` makes that index pure Go: no CGO, no C cross-compiler matrix for macOS, Linux, and Windows, and a single build pipeline.

We wanted to know where pure-Go SQLite in WAL mode (`synchronous = NORMAL`, single writer connection) actually holds up and where it bends across 1,000, 10,000, and 100,000 Markdown notes. Along the way, the most repeated SQLite FTS5 bulk-load advice on the internet made our indexer 1.7x slower, and SQLite turned out to spend over a fifth of a scan's CPU time parsing the same SQL statements again and again.

## What happens at 1,000, 10,000, and 100,000 notes

We measured the indexing and query layer on 2026-12-09 on two laptops: a MacBook Air with an Apple M4 (10 cores, 24 GB RAM, macOS 26.6.2, Go 1.26) and a Linux laptop with an AMD Ryzen 7 6800U (8 cores / 16 threads, 13 GB RAM, Go 1.26).

| Operation | M4 (1k) | M4 (10k) | Ryzen 7 (1k) | Ryzen 7 (10k) |
| --- | ---: | ---: | ---: | ---: |
| Cold scan (read, parse, index all files) | 0.41 s | 4.8 s | 0.82 s | 9.9 s |
| Warm scan (nothing changed, no file opened) | 3.1 ms | 39 ms | 7.2 ms | 53 ms |
| Search, term matching every note (top 20) | 4.5 ms | 45 ms | 5.6 ms | 65 ms |
| Outgoing links for one note | 0.04 ms | 0.03 ms | 0.10 ms | 0.11 ms |
| Backlinks for one note | 0.12 ms | 0.17 ms | 0.21 ms | 0.43 ms |

Cold scans grow roughly linearly from 1,000 to 10,000 notes, at about half a millisecond per note on the M4 and one millisecond per note on the Ryzen 7, slightly more per note at the larger size. That cost is paid once, when a vault is opened for the first time or after a schema rebuild.

What startup actually pays is the warm scan. At 10,000 notes, a warm scan finishes in 39 ms on the M4 and 53 ms on the Ryzen 7. An earlier profile on the same Ryzen 7, of a 50 ms warm scan, splits it into roughly 13 ms to read the stored file metadata out of SQLite and 34 ms to walk the directory tree and `stat` each file. The walker checks the `.md` extension from the directory entry before opening anything, so unchanged files are never read. Once the app is running, a filesystem watcher delivers edited paths directly, avoiding full walks altogether; in a load test on 2026-09-01, the path from a saved edit to a client notification took about 66 ms. It has not been re-measured since passage chunking was added.

Going from 1,000 to 10,000 notes moves the link and backlink queries by fractions of a millisecond, because both hit B-tree indexes directly.

The search row is the expensive case: generated notes are built from a 20-word vocabulary, so every query matches every note and the whole vault has to be ranked. Real queries look like the rare-term case below.

To test the upper end of realistic personal archives, we ran the 100,000-note load test on the Apple M4 on 2026-12-09. Each note is indexed both at the note level and as tiled passage chunks so search can jump straight to a paragraph inside a long document. A cold scan of all 100,000 notes took 1 minute 27 seconds (0.87 ms per note, against 0.47 ms per note in the same test at 10,000), the finished index is 428 MB, and a warm scan, with nothing changed, took 1.39 s.

The load test also checks whether background indexing blocks search. Four concurrent reader goroutines ran full-text queries while a writer continuously rewrote the vault in the background. Because WAL mode lets readers query a consistent snapshot without waiting on the single writer connection, a rare term (planted in about 100 of the 100,000 notes) came back in 1 ms at the median and the 95th percentile and 2 ms at the 99th, against a 50 ms target. A query that matches every note in the generated vault is a different matter: ranking all 100,000 matches took 671 ms at the median, against 47 ms for the same query at 10,000 notes.

<figure>
<svg viewBox="0 0 680 215" role="img" aria-label="Horizontal bar chart showing rare-term search latency on 100,000 notes under concurrent writes (p50 1 ms, p95 1 ms, p99 2 ms) compared against a 50 ms target line, alongside 10,000-note warm startup scan times on Apple M4 (39 ms) and AMD Ryzen 7 (53 ms).">
<text x="4" y="18" font-size="12.5" font-weight="700" fill="var(--ink)">100k-note search under concurrent writes and 10k-note warm startup</text>
<text x="674" y="18" text-anchor="end" font-size="10.5" font-weight="700" font-family="var(--font-mono)" fill="var(--muted)">ms</text>
<line x1="200" y1="42" x2="200" y2="188" stroke="var(--border)" stroke-width="1" />
<line x1="297.5" y1="42" x2="297.5" y2="188" stroke="var(--border)" stroke-width="1" stroke-dasharray="2 3" />
<line x1="395" y1="42" x2="395" y2="188" stroke="var(--border)" stroke-width="1" stroke-dasharray="2 3" />
<line x1="492.5" y1="42" x2="492.5" y2="188" stroke="var(--border)" stroke-width="1" stroke-dasharray="2 3" />
<line x1="590" y1="42" x2="590" y2="188" stroke="var(--border)" stroke-width="1" stroke-dasharray="2 3" />
<line x1="525" y1="38" x2="525" y2="118" stroke="var(--muted)" stroke-width="1.25" stroke-dasharray="4 3" />
<text x="525" y="33" text-anchor="middle" font-size="10.5" font-family="var(--font-mono)" fill="var(--muted)">50 ms target</text>
<text x="190" y="57" text-anchor="end" font-size="11.5" font-weight="600" fill="var(--ink)">Search p50 (100k notes)</text>
<rect x="200" y="45" width="6.5" height="16" rx="3" fill="var(--rust)" />
<text x="674" y="57" text-anchor="end" font-size="11.5" font-weight="700" font-family="var(--font-mono)" fill="var(--rust)">1 ms</text>
<text x="190" y="83" text-anchor="end" font-size="11.5" font-weight="600" fill="var(--ink)">Search p95 (100k notes)</text>
<rect x="200" y="71" width="6.5" height="16" rx="3" fill="var(--rust)" />
<text x="674" y="83" text-anchor="end" font-size="11.5" font-weight="700" font-family="var(--font-mono)" fill="var(--rust)">1 ms</text>
<text x="190" y="109" text-anchor="end" font-size="11.5" font-weight="600" fill="var(--ink)">Search p99 (100k notes)</text>
<rect x="200" y="97" width="13" height="16" rx="3" fill="var(--rust)" />
<text x="674" y="109" text-anchor="end" font-size="11.5" font-weight="700" font-family="var(--font-mono)" fill="var(--rust)">2 ms</text>
<line x1="4" y1="124" x2="674" y2="124" stroke="var(--border)" stroke-width="1" stroke-dasharray="2 3" />
<text x="190" y="148" text-anchor="end" font-size="11.5" fill="var(--muted)">Warm scan, 10k (Apple M4)</text>
<rect x="200" y="136" width="254" height="16" rx="3" fill="var(--border-strong)" />
<text x="674" y="148" text-anchor="end" font-size="11.5" font-family="var(--font-mono)" fill="var(--muted)">39 ms</text>
<text x="190" y="174" text-anchor="end" font-size="11.5" fill="var(--muted)">Warm scan, 10k (Ryzen 7)</text>
<rect x="200" y="162" width="345" height="16" rx="3" fill="var(--border-strong)" />
<text x="674" y="174" text-anchor="end" font-size="11.5" font-family="var(--font-mono)" fill="var(--muted)">53 ms</text>
<line x1="200" y1="188" x2="590" y2="188" stroke="var(--border)" stroke-width="1" />
<text x="200" y="205" text-anchor="middle" font-size="10.5" font-family="var(--font-mono)" fill="var(--muted)">0</text>
<text x="297.5" y="205" text-anchor="middle" font-size="10.5" font-family="var(--font-mono)" fill="var(--muted)">15</text>
<text x="395" y="205" text-anchor="middle" font-size="10.5" font-family="var(--font-mono)" fill="var(--muted)">30</text>
<text x="492.5" y="205" text-anchor="middle" font-size="10.5" font-family="var(--font-mono)" fill="var(--muted)">45</text>
<text x="590" y="205" text-anchor="middle" font-size="10.5" font-family="var(--font-mono)" fill="var(--muted)">60 ms</text>
</svg>
<figcaption>Rare-term FTS5 search latency on 100,000 notes (428 MB index) with four concurrent readers and continuous background writes, measured 2026-12-09 on the Apple M4. Below: warm startup scans on 10,000 notes, measured 2026-12-09. The 50 ms target applies to search only.</figcaption>
</figure>

## Tuning that backfired, and a fifth of the CPU in the SQL parser

Earlier, when saving a note was still a handful of SQL statements, we tried the standard SQLite and FTS5 bulk-loading tuning knobs recommended across forums and documentation snippets. Every benchmark ran against 10,000 notes written in 500-note transactions on the Ryzen 7.

The two most popular FTS5 bulk-load recommendations actively hurt performance. Disabling FTS5 background merging (`automerge = 0`) during the load made indexing **1.7x slower**. Raising the FTS5 page size (`pgsz = 8000`) also made it **1.7x slower**. Adjusting merge thresholds in either direction (`automerge` at 8 or 16, `crisismerge` at 8) produced no measurable change. Expanding SQLite's page cache from 4 MB to 64 MB or 256 MB produced no measurable change either.

Larger write batches barely moved the needle: jumping from 500-note transactions to 5,000-note transactions shaved 7% off wall time while consuming ten times the memory. Setting `synchronous = OFF` gave a 13% speedup, which is a poor trade when a power loss can leave a corrupt database file instead of a merely stale one.

After we added passage-level chunking, cold scans slowed down, and this time we took a CPU profile of a 10,000-note scan (2026-09-06, Ryzen 7). Reading `.md` files off disk accounted for about 1% of samples, and Markdown parsing took only a few percent. Over **22% of all CPU samples** were spent inside SQLite's SQL parser (`sqlite3RunParser`), compiling the same two dozen statements roughly 150,000 times during a single scan.

Two separate issues were causing that waste:

1. **Every `.sql` file ended in a trailing newline.** We keep SQL statements in embedded `.sql` files, and standard POSIX text files end with a `\n` after the closing semicolon. In `modernc.org/sqlite`, preparing a statement compiles the SQL text up front, but the driver only keeps the compiled statement when the string contains a single statement with nothing after it. Any trailing character after `;`, including a single newline, makes the driver classify the string as a multi-statement script and recompile it from scratch on every `Exec` and `Query`. Trimming trailing whitespace when loading the SQL files cut the parser's share of the profile in half, from 22.5% to 11.5%, and dropped total CPU samples for a 10,000-note scan from 32.9 s to 21.6 s.
2. **Statements were not cached across the transaction.** Each 500-note transaction was preparing and closing the same chunk and link statements on every note. Caching prepared statements for the lifetime of each transaction took the parser out of the profile and brought total CPU samples down to 20.7 s. Both fixes were necessary: caching prepared statements without trimming the trailing newline only reduced the parser's share from 22.5% to 17.9%, because the driver still recompiled every cached script on each execution.

Together the two changes cut total CPU samples from 32.9 s to 20.7 s, a **37% reduction**. That is more than the parser's 22.5% share predicts (about 7.4 s of 32.9 s), because `sqlite3RunParser` is only part of what a recompile costs: the rest of preparing a statement, finalizing it, and the driver's own per-call work sit outside that frame.

<figure>
<svg viewBox="0 0 680 209" role="img" aria-label="Horizontal diverging bar chart showing the wall time of bulk-indexing tuning changes on 10,000 notes relative to baseline. Disabling FTS5 automerge and setting FTS5 pgsz to 8000 were both 70 percent slower. Page cache from 4 to 256 MB had 0 percent change. Setting synchronous to OFF was 13 percent faster but unsafe.">
<text x="4" y="18" font-size="12.5" font-weight="700" fill="var(--ink)">Bulk-load tuning on 10,000 notes (wall time vs. baseline)</text>
<text x="342" y="38" text-anchor="end" font-size="10.5" font-family="var(--font-mono)" fill="var(--muted)">&#8592; faster</text>
<text x="358" y="38" text-anchor="start" font-size="10.5" font-family="var(--font-mono)" fill="var(--muted)">slower &#8594;</text>
<line x1="225" y1="46" x2="225" y2="175" stroke="var(--border)" stroke-width="1" stroke-dasharray="2 3" />
<line x1="287.5" y1="46" x2="287.5" y2="175" stroke="var(--border)" stroke-width="1" stroke-dasharray="2 3" />
<line x1="350" y1="44" x2="350" y2="175" stroke="var(--muted)" stroke-width="1.25" />
<line x1="412.5" y1="46" x2="412.5" y2="175" stroke="var(--border)" stroke-width="1" stroke-dasharray="2 3" />
<line x1="475" y1="46" x2="475" y2="175" stroke="var(--border)" stroke-width="1" stroke-dasharray="2 3" />
<line x1="537.5" y1="46" x2="537.5" y2="175" stroke="var(--border)" stroke-width="1" stroke-dasharray="2 3" />
<text x="212" y="66" text-anchor="end" font-size="11.5" fill="var(--muted)">Disable FTS5 automerge</text>
<rect x="350" y="53" width="175" height="18" rx="3" fill="var(--border-strong)" />
<text x="674" y="66" text-anchor="end" font-size="11" font-family="var(--font-mono)" fill="var(--muted)">+70%</text>
<text x="212" y="97" text-anchor="end" font-size="11.5" fill="var(--muted)">FTS5 pgsz = 8000</text>
<rect x="350" y="84" width="175" height="18" rx="3" fill="var(--border-strong)" />
<text x="674" y="97" text-anchor="end" font-size="11" font-family="var(--font-mono)" fill="var(--muted)">+70%</text>
<text x="212" y="128" text-anchor="end" font-size="11.5" fill="var(--muted)">Page cache 4–256 MB</text>
<rect x="348.5" y="115" width="3" height="18" rx="1.5" fill="var(--muted)" />
<text x="674" y="128" text-anchor="end" font-size="11" font-family="var(--font-mono)" fill="var(--muted)">0%</text>
<text x="212" y="159" text-anchor="end" font-size="11.5" fill="var(--muted)">synchronous = OFF</text>
<rect x="317.5" y="146" width="32.5" height="18" rx="3" fill="var(--border-strong)" />
<text x="674" y="159" text-anchor="end" font-size="11" font-family="var(--font-mono)" fill="var(--muted)">-13% (unsafe)</text>
<line x1="225" y1="175" x2="537.5" y2="175" stroke="var(--border)" stroke-width="1" />
<text x="225" y="193" text-anchor="middle" font-size="10.5" font-family="var(--font-mono)" fill="var(--muted)">-50%</text>
<text x="287.5" y="193" text-anchor="middle" font-size="10.5" font-family="var(--font-mono)" fill="var(--muted)">-25%</text>
<text x="350" y="193" text-anchor="middle" font-size="10.5" font-family="var(--font-mono)" fill="var(--muted)">0%</text>
<text x="412.5" y="193" text-anchor="middle" font-size="10.5" font-family="var(--font-mono)" fill="var(--muted)">+25%</text>
<text x="475" y="193" text-anchor="middle" font-size="10.5" font-family="var(--font-mono)" fill="var(--muted)">+50%</text>
<text x="537.5" y="193" text-anchor="middle" font-size="10.5" font-family="var(--font-mono)" fill="var(--muted)">+75%</text>
</svg>
<figcaption>Wall time of each tuning change against the untuned baseline, on 10,000 Markdown notes in 500-note transactions, measured before passage chunking was added. The SQL parser fixes are not on this chart: they were measured later, as CPU profile samples, and are given in the text above.</figcaption>
</figure>

### Bugs that looked fine in code review

Two other scaling traps passed normal code review and only surfaced once we tested at 10,000+ notes and inspected query plans.

The first was deleting FTS5 rows by a content column instead of `rowid`. An FTS5 virtual table has no primary key other than its `rowid`. Selecting a row to delete by any other column forces SQLite to scan the full-text index on every update, turning a rebuild into quadratic work. Every FTS5 delete in the index now addresses rows by `rowid`.

The second was missing planner statistics. A freshly populated SQLite database has no distribution statistics, so the query planner falls back to default cardinality estimates. For our backlinks query, that default plan narrowed by vault ID and then scanned every link in the vault. Running `PRAGMA optimize`, which runs `ANALYZE` where statistics are missing or stale, after a scan changes the index lets SQLite pick the target-path index instead, keeping backlinks under half a millisecond at 10,000 notes. A naive test that only forbids `SCAN TABLE` in `EXPLAIN QUERY PLAN` misses this bug, because reading every link in a vault still reports as an index search. The test has to assert the exact index name each query uses.

## Limits of these measurements

- **Warm OS page cache.** The cold-scan benchmarks generate a temporary vault on disk and scan it seconds later. The read side runs against a warm OS page cache, which is optimistic compared to scanning an untouched folder of 10,000 files after a cold boot.
- **Synthetic vocabulary versus real writing.** Generated benchmark notes are built from a 20-word vocabulary, so a typical query in the microbenchmark matches every note in the vault, and ranking all of them is linear work. Real vaults have a long tail of terms where a search hits tens or hundreds of notes; that is why the 100,000-note load test plants a rare term and measures it separately.
- **Pure Go versus CGO SQLite.** CGO SQLite (`mattn/go-sqlite3`) is commonly reported as about twice as fast as `modernc.org/sqlite` on inserts. We did not benchmark a CGO build side by side, because keeping a single pure-Go toolchain for cross-platform desktop releases was a hard constraint.
- **Application cold start.** These numbers time the indexing and query layer, not window creation or UI rendering.
- **Per-note cost grows with size.** A cold scan costs 0.47 ms per note at 10,000 notes and 0.87 ms at 100,000 on the M4, so it is not linear above 10,000.

## Where CGO SQLite or a search server fits better

If your workload is write-heavy ingestion where raw bulk-insert throughput matters more than cross-compilation convenience, a CGO SQLite driver is the usual choice, without changing your schema or SQL.

If you need custom BM25 field boosting, built-in typo tolerance, faceted filtering, or multi-tenant server search across millions of documents, a dedicated search engine like Tantivy, Bleve, or Meilisearch is the right tool. SQLite FTS5 gives you fast lexical search in a single zero-configuration file, not the full feature set of an inverted-index search server.

## In Numen

This single disposable SQLite index is what backs notes, links, and passage-level search in [Numen](/). Plain Markdown files on disk remain the only source of truth; deleting the index file loses nothing, and reopening the vault rebuilds it from disk.

The tradeoff is explicit in the numbers above: indexing both whole notes and tiled passages makes the local index large (428 MB at 100,000 notes) and makes full cold rebuilds slower than a note-only index. In exchange, rare-term searches stay at 1 ms median under concurrent writes, backlinks stay under a millisecond at 10,000 notes, and a warm startup scan takes 39 to 53 ms at 10,000 notes and 1.4 s at 100,000.
