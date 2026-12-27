---
title: "Why Global Note Graphs Turn Into Hairballs, and a Typed DAG in Markdown"
description: "Why folder trees break on multi-parent ideas, why untyped note graphs turn into hairballs, and how to store a typed DAG in plain Markdown files safely."
publishedAt: 2026-12-05
author: "Aleksei Leontev"
tags:
  - pkm
  - markdown
  - graph
  - architecture
draft: false
---

Open the global graph view in a small vault and it looks useful. Clusters stand out, lines are easy to follow, and you can tell why two topics are near each other. Open the same view once the vault has grown and it has collapsed into a dense ball of grey dots and crossing lines. People in PKM forums call these graphs hairballs or bowls of spaghetti. Most stop opening it and go back to search and folders.

The problem is not rendering speed. A faster WebGL canvas or better force-directed physics will not make an untyped global graph legible at scale, because the bottleneck is the data model.

## Why folders break and untyped graphs collapse

Folders enforce a tree: every file has at most one parent. Real ideas rarely obey that rule. A note on statistical mechanics belongs under both Thermodynamics and Probability. A note on a court ruling belongs under a legal doctrine, a case study, and a project brief. When a tool forces a single folder path, you either pick an arbitrary home and forget where it went, or duplicate the file and watch the copies drift.

Wikilinks solve the single-parent problem by letting any note point to any other note. In a flat vault, every `[[link]]` creates an edge in an undirected or loosely directed graph. At capture time that feels effortless.

The trouble starts as the vault grows. Every edge carries the same vague meaning: "these two notes mention each other." A structural hierarchy ("Thermodynamics contains Entropy"), a prerequisite ("Statistical Mechanics requires Linear Algebra"), a contradiction, and a passing footnote all look identical. When a global layout tries to draw all of them at once, hub notes like daily logs or broad topic pages pull hundreds of unrelated notes into the center. The graph stops telling you where a note belongs in your thinking.

Many Obsidian users try to recover structure by stacking plugins on top of plain wikilinks. Breadcrumbs adds directional hierarchies through frontmatter fields and Dataview queries. ExcaliBrain renders a local neighborhood inside Excalidraw. Juggl builds a styled graph view. Each plugin fills a real gap, but stitching two or three of them together shifts effort into schema maintenance: re-indexing large vaults adds startup overhead, and keeping conventions aligned across plugin updates takes work.

TheBrain takes a different approach to navigation. Instead of drawing the entire database at once, its interface (the Plex) shows only the active note and its direct neighbors: parents above, children below, lateral jumps to the left, and siblings to the right. Because the view shows one note and its neighbors and every edge has a direction, what you see does not grow with the size of the database. TheBrain saves each thought's note text as a Markdown file and manages relationships in the Brain. Numen opens an existing folder and stores link roles in the note files.

## The architectural trade-off

Separating visual layout from storage leaves three distinct ways to organize a local vault. Each trades one property for another.

| Model | Structure | At 10k notes | Capture | Storage |
| :--- | :--- | :--- | :--- | :--- |
| Folder tree | Single-parent hierarchy | Predictable, but one home per note | Low (pick a folder) | Filesystem directories |
| Untyped global graph | Arbitrary `[[wikilink]]` graph | Visual tangle; relies on search and backlinks | Lowest (type inline brackets) | Plain `.md` files |
| Typed multi-parent DAG (Plex) | Acyclic hierarchy plus lateral jumps | One note and its neighbors stay legible | Moderate (choose a link role) | Link roles in `.md` files (Numen) or in the Brain (TheBrain) |

A typed multi-parent DAG viewed one note at a time has a real cost at capture time. Choosing whether a link is a `parent`, a `child`, or a `jump` adds friction compared to typing `[[anything]]` inline. If your workflow relies on cyclic associative brainstorming where A points to B, B points to C, and C loops back to A inside the same hierarchy, an acyclic model will push back and ask you to make one of those edges a lateral `jump`.

The payoff is read-time clarity. You write a link once and follow it many times. A view of one note and its neighbors tells you immediately what a note is part of, what is inside it, and what connects across branches, without asking a physics simulation to untangle the whole vault.

The bounded view does not remove every crowd. A hub note with a hundred or more children still fills the row below it with names, the same way a hub pulls a global graph into a knot. The remedy is structural: add intermediate parents between the hub and its children so each level holds a readable number of notes. Because a note can have several parents, adding a level does not remove a note from its existing parents.

<figure>
<svg viewBox="0 0 680 270" role="img" aria-label="Comparison between an untyped global note graph tangle and a typed Plex DAG centered on Statistical mechanics" xmlns="http://www.w3.org/2000/svg">
<defs>
<marker id="plex-arrow" viewBox="0 0 8 8" refX="7" refY="4" markerWidth="6" markerHeight="6" orient="auto-start-reverse">
<path d="M 1 1 L 7 4 L 1 7 z" fill="var(--muted)" />
</marker>
</defs>
<!-- Left panel: Untyped global graph -->
<rect x="6" y="6" width="212" height="258" rx="6" fill="var(--paper)" stroke="var(--border)" stroke-width="1" />
<text x="18" y="25" font-size="10" font-weight="600" letter-spacing="0.06em" fill="var(--muted)">UNTYPED GLOBAL GRAPH</text>
<g stroke="var(--border-strong)" stroke-width="0.9" opacity="0.8">
<line x1="56" y1="68" x2="112" y2="128" />
<line x1="88" y1="54" x2="148" y2="162" />
<line x1="142" y1="58" x2="64" y2="156" />
<line x1="176" y1="84" x2="50" y2="132" />
<line x1="44" y1="102" x2="178" y2="144" />
<line x1="72" y1="86" x2="164" y2="196" />
<line x1="166" y1="112" x2="62" y2="192" />
<line x1="112" y1="128" x2="154" y2="82" />
<line x1="112" y1="128" x2="78" y2="184" />
<line x1="112" y1="128" x2="182" y2="168" />
<line x1="112" y1="128" x2="46" y2="164" />
<line x1="112" y1="128" x2="128" y2="212" />
<line x1="94" y1="112" x2="168" y2="136" />
<line x1="94" y1="112" x2="56" y2="68" />
<line x1="94" y1="112" x2="142" y2="58" />
<line x1="94" y1="112" x2="96" y2="208" />
<line x1="134" y1="146" x2="72" y2="86" />
<line x1="134" y1="146" x2="176" y2="84" />
<line x1="134" y1="146" x2="50" y2="132" />
<line x1="134" y1="146" x2="112" y2="52" />
<line x1="134" y1="146" x2="84" y2="216" />
<line x1="64" y1="156" x2="154" y2="82" />
<line x1="148" y1="162" x2="44" y2="102" />
<line x1="78" y1="184" x2="166" y2="112" />
<line x1="164" y1="196" x2="88" y2="54" />
<line x1="128" y1="212" x2="56" y2="68" />
<line x1="96" y1="208" x2="178" y2="144" />
<line x1="62" y1="192" x2="142" y2="58" />
<line x1="182" y1="168" x2="72" y2="86" />
<line x1="46" y1="164" x2="168" y2="136" />
<line x1="112" y1="52" x2="148" y2="162" />
<line x1="154" y1="82" x2="96" y2="208" />
<line x1="50" y1="132" x2="164" y2="196" />
<line x1="178" y1="144" x2="88" y2="54" />
<line x1="84" y1="216" x2="166" y2="112" />
</g>
<g stroke="var(--muted)" stroke-width="0.7" opacity="0.45">
<line x1="68" y1="118" x2="156" y2="122" />
<line x1="82" y1="148" x2="144" y2="96" />
<line x1="104" y1="82" x2="122" y2="188" />
<line x1="136" y1="178" x2="76" y2="104" />
<line x1="58" y1="142" x2="158" y2="152" />
<line x1="100" y1="168" x2="140" y2="74" />
<line x1="124" y1="104" x2="70" y2="172" />
<line x1="86" y1="74" x2="160" y2="176" />
<line x1="150" y1="106" x2="66" y2="136" />
<line x1="116" y1="162" x2="90" y2="88" />
</g>
<g fill="var(--muted)">
<circle cx="56" cy="68" r="2.6" />
<circle cx="88" cy="54" r="2.4" />
<circle cx="112" cy="52" r="2.6" />
<circle cx="142" cy="58" r="2.5" />
<circle cx="154" cy="82" r="3" />
<circle cx="176" cy="84" r="2.4" />
<circle cx="44" cy="102" r="2.5" />
<circle cx="72" cy="86" r="2.8" />
<circle cx="104" cy="82" r="2.4" />
<circle cx="166" cy="112" r="2.6" />
<circle cx="50" cy="132" r="2.7" />
<circle cx="68" cy="118" r="2.5" />
<circle cx="94" cy="112" r="3.8" fill="var(--ink)" opacity="0.7" />
<circle cx="112" cy="128" r="4.4" fill="var(--ink)" opacity="0.8" />
<circle cx="134" cy="146" r="3.8" fill="var(--ink)" opacity="0.7" />
<circle cx="156" cy="122" r="2.5" />
<circle cx="168" cy="136" r="2.6" />
<circle cx="178" cy="144" r="2.4" />
<circle cx="46" cy="164" r="2.4" />
<circle cx="64" cy="156" r="2.8" />
<circle cx="82" cy="148" r="2.5" />
<circle cx="148" cy="162" r="2.9" />
<circle cx="182" cy="168" r="2.3" />
<circle cx="62" cy="192" r="2.5" />
<circle cx="78" cy="184" r="2.7" />
<circle cx="100" cy="168" r="2.4" />
<circle cx="122" cy="188" r="2.5" />
<circle cx="164" cy="196" r="2.5" />
<circle cx="84" cy="216" r="2.3" />
<circle cx="96" cy="208" r="2.5" />
<circle cx="128" cy="212" r="2.5" />
</g>
<text x="112" y="249" text-anchor="middle" font-size="10" fill="var(--muted)">No hierarchy · all edges equal</text>
<!-- Right panel: typed Plex -->
<rect x="230" y="6" width="444" height="258" rx="6" fill="var(--paper)" stroke="var(--border)" stroke-width="1" />
<text x="244" y="25" font-size="10" font-weight="600" letter-spacing="0.06em" fill="var(--rust)">TYPED PLEX (DAG)</text>
<!-- Role labels -->
<text x="471" y="44" text-anchor="middle" font-size="9.5" fill="var(--muted)">parents</text>
<text x="283" y="111" text-anchor="middle" font-size="9.5" fill="var(--muted)">jump</text>
<text x="620" y="111" text-anchor="middle" font-size="9.5" fill="var(--muted)">siblings</text>
<text x="471" y="246" text-anchor="middle" font-size="9.5" fill="var(--muted)">children</text>
<!-- Edges -->
<path d="M 397 80 C 397 102, 444 100, 444 122" fill="none" stroke="var(--border-strong)" stroke-width="1.4" />
<path d="M 543 80 C 543 102, 498 100, 498 122" fill="none" stroke="var(--border-strong)" stroke-width="1.4" />
<text x="532" y="104" font-size="9.5" font-style="italic" fill="var(--muted)">requires</text>
<line x1="398" y1="138" x2="328" y2="138" stroke="var(--muted)" stroke-width="1.3" marker-end="url(#plex-arrow)" />
<text x="362" y="131" text-anchor="middle" font-size="9.5" font-style="italic" fill="var(--muted)">contradicts</text>
<line x1="544" y1="138" x2="578" y2="138" stroke="var(--border-strong)" stroke-width="1.3" stroke-dasharray="4 3" />
<path d="M 444 154 C 444 176, 388 176, 388 198" fill="none" stroke="var(--border-strong)" stroke-width="1.4" />
<path d="M 498 154 C 498 176, 546 176, 546 198" fill="none" stroke="var(--border-strong)" stroke-width="1.4" />
<!-- Parent nodes -->
<rect x="338" y="52" width="118" height="28" rx="5" fill="var(--chip)" stroke="var(--border-strong)" stroke-width="1" />
<text x="397" y="70" text-anchor="middle" font-size="11" fill="var(--ink)">Thermodynamics</text>
<rect x="486" y="52" width="114" height="28" rx="5" fill="var(--chip)" stroke="var(--border-strong)" stroke-width="1" />
<text x="543" y="70" text-anchor="middle" font-size="11" fill="var(--ink)">Linear algebra</text>
<!-- Jump node (left) -->
<rect x="240" y="119" width="86" height="38" rx="5" fill="var(--chip)" stroke="var(--border-strong)" stroke-width="1" />
<text x="283" y="135" text-anchor="middle" font-size="10.5" fill="var(--ink)">Entropy as</text>
<text x="283" y="149" text-anchor="middle" font-size="10.5" fill="var(--ink)">disorder</text>
<!-- Active center node -->
<rect x="398" y="122" width="146" height="32" rx="6" fill="var(--paper)" stroke="var(--rust)" stroke-width="2" />
<text x="471" y="142" text-anchor="middle" font-size="11.5" font-weight="600" fill="var(--ink)">Statistical mechanics</text>
<!-- Sibling node (right, dashed) -->
<rect x="578" y="119" width="84" height="38" rx="5" fill="var(--paper)" stroke="var(--border-strong)" stroke-width="1.2" stroke-dasharray="4 3" />
<text x="620" y="135" text-anchor="middle" font-size="10.5" fill="var(--muted)">Phase</text>
<text x="620" y="149" text-anchor="middle" font-size="10.5" fill="var(--muted)">transitions</text>
<!-- Child nodes -->
<rect x="314" y="198" width="148" height="28" rx="5" fill="var(--chip)" stroke="var(--border-strong)" stroke-width="1" />
<text x="388" y="216" text-anchor="middle" font-size="11" fill="var(--ink)">Boltzmann distribution</text>
<rect x="482" y="198" width="128" height="28" rx="5" fill="var(--chip)" stroke="var(--border-strong)" stroke-width="1" />
<text x="546" y="216" text-anchor="middle" font-size="11" fill="var(--ink)">Partition function</text>
</svg>
<figcaption>Left: an untyped global graph draws every note and mention at once, collapsing into an unreadable tangle as hubs accumulate links. Right: a typed Plex bounds the view to the active note’s immediate parents, children, lateral jumps, and derived siblings.</figcaption>
</figure>

## Storing a typed DAG in plain Markdown

To keep a typed DAG over plain `.md` files, the relationships must live in the files themselves while SQLite acts only as a disposable local index. Deleting the database should lose nothing; the next scan rebuilds the graph from disk.

A minimal representation is a `links:` block in YAML frontmatter backed by a closed set of five roles:

```yaml
---
links:
  - to: '[[Thermodynamics]]'
    role: parent
  - to: '[[Linear algebra]]'
    role: parent
    type: requires
    note: 'only eigenvectors are needed'
  - to: '[[Entropy as disorder]]'
    role: jump
    type: contradicts
    label: 'argues the other way'
    marker: arrow
---
Ordinary text with an [[ordinary link]], which the parser reads as a `ref`.
```

The role list stays closed because navigation and rendering depend on it:

| Role | Location | Meaning |
| :--- | :--- | :--- |
| `parent` | Frontmatter `links:` | Note above this one in the hierarchy |
| `child` | Frontmatter `links:` | Note below this one in the hierarchy |
| `jump` | Frontmatter `links:` | Lateral shortcut across branches |
| `ref` | Inline `[[wikilink]]` | Plain mention, normally produced by the parser from inline wikilinks |
| `attachment` | Frontmatter `links:` | Non-note file or URL; outside the hierarchy |

Siblings are never stored on disk; two notes are siblings when they share a parent, which is a query at read time. Writing `parent: B` in A and `child: A` in B describe the same edge, and the index returns links in both directions regardless of which file holds the record.

Optional fields keep the format expressive without multiplying roles: `type` is a free-form category you choose (`requires`, `contradicts`), `label` is human text drawn on the edge, `marker: arrow` draws an arrowhead at the target end, and `note` records why the link exists.

### Keeping plain Markdown files safe on write

Writing links back into files that a person also edits by hand introduces five concrete failure modes.

**Preventing cycles.** A multi-parent DAG allows diamonds (A has parents B and C, both under D), but forbids cycles (A as its own ancestor). Before committing a `parent` or `child` link, the writer runs a depth-first search over existing hierarchy edges and rejects any connection that would close a loop. Lateral `jump` links are exempt because they cross branches rather than defining containment.

**Atomic two-file writes with rollback.** A connection between two notes can store a record in both files: note A writes a `jump` to B with its own `label` and `marker`, while B writes the reverse end with its own `label`. If the first file write succeeds and the second fails due to permissions, disk space, or a conflict, the vault would be half-updated. If the second write fails, the editor restores the first file to its original bytes before returning the error.

**Preserving unknown YAML and line endings.** Real vaults carry arbitrary frontmatter: Hugo metadata, Zotero citekeys, Obsidian aliases, comments, and Windows CRLF endings. Unmarshaling into a Go struct and re-marshaling the whole block strips comments, reorders keys, and rewrites quoting. Link edits instead mutate only the `links:` node in the YAML AST, leaving unknown keys and original LF or CRLF endings intact.

**Refusing to rewrite broken YAML.** Hand-edited frontmatter breaks occasionally on an unquoted colon or stray tab. When YAML parsing fails, the scanner still indexes the Markdown body so search keeps working, flags a `frontmatter` problem on that note, and refuses to write back into the file. Auto-repairing broken YAML risks silently truncating text the author wrote.

**Healing links on rename without clobbering ambiguous names.** When a note moves or is renamed inside the app, the mover reads all incoming links beforehand and re-resolves them afterward. Identifier links (`note://<id>`) stay untouched. Name links that still resolve to the moved note are left alone. Links that now resolve to nothing have only their target span rewritten, preserving brackets, aliases (`|`), fragments (`#`), quoting, and surrounding bytes. A name is resolved as an exact path from the vault root, then as a path relative to the linking note's folder, then as a file name, taking the nearest file if several share it. If a link now resolves to another note of the same name, it is left unchanged: which note a name means is the author's decision.

## What this costs at 10,000 notes

On 10,000 notes, resolving one note's outgoing links takes about 0.1 ms and fetching its backlinks stays under half a millisecond on both an Apple M4 and a Ryzen 7 6800U; a tenfold jump from 1,000 notes barely moves either number. A warm startup scan checks directory metadata without opening unchanged files and finishes in 39 to 53 milliseconds.

Backlinks did not start out flat: on a freshly built index, SQLite had no statistics and scanned every link in the vault. The full measurements, the statistics fix, and the test that now pins each query to its index are in [indexing 100,000 Markdown notes in pure-Go SQLite](/blog/100k-markdown-notes-in-sqlite-fts5).

## When Obsidian or TheBrain is the better choice

**Choose Obsidian** if you depend on its community plugins, use freeform Canvas boards, or prefer zero upfront edge-typing friction when capturing links.

**Choose TheBrain** if decades of refinement on visual mind-mapping and associative spatial navigation matter more than an open-source license, and you are comfortable with relationships managed in the Brain and with its sync subscription.

## How Numen implements this

Numen is our open-source (AGPL-3.0) desktop knowledge workspace built with Go, Wails v3, and Vue 3. It implements this Plex DAG directly over plain `.md` files in a local folder, keeping SQLite as a rebuildable cache. Dragging a handle between nodes writes the `links:` frontmatter, checks for cycles before saving, rolls back on partial failure, and leaves broken YAML untouched. Open the same folder in Vim, VS Code, or Obsidian and every file remains standard Markdown.

What Numen intentionally leaves out is part of the same choice: no global force-directed graph view and no freeform whiteboard canvas. If you want an unstructured web of wikilinks, other tools fit better. If you want a typed hierarchy you read one note at a time, with plain Markdown as the canonical store, this is the architecture we built.

[Watch how to find an old note in a crowded graph](/blog/how-to-find-old-notes-in-a-large-knowledge-graph) to see a parent, a child and a jump in action.

The [links guide](https://docs.numen.md/links/) describes the `links:` format in full, and the [Plex guide](https://docs.numen.md/plex/) shows how to draw and follow links. To try it on your own folder, [download Numen](/#get).
