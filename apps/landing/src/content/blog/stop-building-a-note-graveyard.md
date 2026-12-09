---
title: "Why Note Vaults Become Graveyards, and How Saved Searches Help"
description: "How live Saved Searches and a graph of one note and its neighbors keep a large Markdown vault in use without manual folder sorting."
publishedAt: 2026-12-06
author: "Aleksei Leontev"
tags:
  - workflow
  - pkm
  - graph
  - search
draft: false
---

Open a two-year-old personal knowledge vault with 2,000 Markdown files and look at the last-modified dates. Most of those files were opened once, on the day they were clipped or drafted, and never touched again.

This is the collector's fallacy in practice. Saving an article, exporting book highlights, or jotting down a half-formed argument feels like learning. Six months later, when you sit down to write a memo, design a system, or prepare a talk, you start from a blank page anyway because finding what you already collected takes more effort than searching the web again.

Most vaults turn into write-only archives because the three standard ways of organizing notes break down once a collection passes a few hundred files.

## Why folders, MOCs, and global graphs fail at scale

Folders force every note into one arbitrary home. A note on how Git resolves merge conflicts belongs under version control, distributed systems, and the essay you are drafting next week. Put it in one folder and it disappears from the other two.

Manual Maps of Content (MOCs) solve the single-folder problem for a few weeks. You create an index note for a topic and add `[[links]]` to every related note you write. Then a busy month hits, you stop updating the index, and the MOC silently drifts out of date. Once you stop trusting an index to be complete, you stop opening it.

Global graph views promise that links will organize themselves visually. In a small vault, the clusters look encouraging. As the vault grows, an untyped global graph collapses into a dense hairball where popular tags and hub notes pull half the vault into one unreadable knot. You zoom in once, close the tab, and go back to the quick switcher.

| Method | Maintenance cost | Fits multi-topic notes | Resurfaces old notes while writing |
| :--- | :--- | :--- | :--- |
| Nested folders | High at capture time | Poor (one home per file) | Low |
| Manual MOCs | High over time (rots fast) | Good while maintained | Medium, until the index goes stale |
| Global untyped graph | Low | Poor (collapses into a hairball) | Very low once the vault is large |
| Saved Searches + graph of one note and its neighbors | Low (structure at link time) | Good (live views + multiple parents) | High, anchored to the current note |

Keeping a vault alive requires two changes: stop relying on manual filing to group notes by topic, and stop trying to view the entire graph at once.

## Fix 1: Resurface context automatically with Saved Searches

The fastest way to break the collector's fallacy is to stop treating organization as a chore you perform when saving a note. Instead of dragging files into rigid project folders or hand-editing index notes every Friday, define the criteria for a topic once and let the vault assemble the view for you.

In Numen, search matches titles, headings, the full text (notes, PDFs, EPUBs, and transcripts), and meaning. One query can combine keywords, folders, tags, note properties, link structure, and meaning, and you can save it as a live Saved Search note: run **Create saved search** from the command palette, or pick it from a folder's **New** menu in the file tree.

A Saved Search works like a Map of Content that updates itself. Suppose you are researching local-first software over several months. Instead of maintaining a `Projects/Local-First` folder and moving every clipping into it by hand, you write the query once:

```text
hasTag("local-first")
  && (words("CRDT OR merge") || meaning("how offline edits get merged"))
  && !path.startsWith("Archive/")
```

The note itself is ordinary Markdown: the query sits in a fenced block, and you can write anything you like around it. To cap the list, wrap the whole query in parentheses and add `.top(20)`: `(hasTag("local-first") && ...).top(20)`. Add `&& isDescendantOf("Local-first software")` to keep only notes under that topic in your graph.

![A Saved Search open in Numen, its results listed beside the note one of them points to](../../assets/app-saved-search-light.webp)

`hasTag` reads the `tags` property in a note's frontmatter, so the query above returns notes only. PDFs, books, and transcribed recordings have no tags; match them by where they live instead:

```text
(path.startsWith("Papers/") || path.startsWith("Lectures/"))
  && (words("CRDT OR merge") || meaning("how offline edits get merged"))
```

Capture stays low-friction. When you tag a new note, drop a paper into `Papers/`, or transcribe a lecture, the index updates and the Saved Search picks it up. An open Saved Search tab re-runs a couple of seconds after the vault changes; a closed one re-runs once its last run is older than the **Refresh delay** setting, ten minutes by default.

Because one note can match many Saved Searches, the single-folder dilemma disappears. That note on Git merge conflicts appears in your version-control view, your distributed-systems view, and your essay research view without copying a file or reorganizing a directory tree.

## Fix 2: Navigate by neighborhood, not by hairball

Saved Searches answer "what do I have on this broad topic?" A different question appears once you are inside a note and trying to think clearly: what broader idea does this belong to, what breaks it down, and what contradicts it?

A global graph is the wrong tool for that question because it shows every other note in the vault, most of which you do not need right now. What helps while writing is the immediate neighborhood of the note in front of you.

Numen's graph view, called the Plex, shows one note and its direct neighbors at a time. It arranges the connections around your active note in four fixed zones:

1. **Parents above:** the broader topics, projects, or concepts this note sits under. A note can have multiple parents.
2. **Children below:** the sub-ideas, evidence, definitions, or tasks that break it down.
3. **Jumps to the left:** lateral links across branches, such as a counter-argument, an analogy, or a connection from another discipline.
4. **Siblings to the right:** other children of the same parents, populated automatically without adding extra links.

![The Plex around Entropy: parents above, jumps and references to the left, children below, siblings to the right, each note with its tags](../../assets/window-graph-light.webp)

Inline `[[wikilinks]]` from your prose also appear as references, and hovering over any node reveals the headings inside that note so you can jump straight to a section. Clicking a neighboring node moves it to the center and redraws the neighborhood around it.

Building the graph is a drag, not a form. Every node has a small handle: drag it upward to create a parent, downward for a child, or sideways for a jump. Release on empty space to name a new note, or on another node to link two notes you already have. **Relation** in the file tree's right-click menu creates a new child, parent, or jump note. The [Plex guide](https://docs.numen.md/plex/) walks through every gesture.

This constraint changes how old notes come back into view. You do not need to remember the exact title of an observation you wrote fourteen months ago. When you open a parent topic or step across a jump while drafting, related notes from earlier months sit right beside the editor. Seeing a sibling on the right or a labeled jump on the left ("boundary condition" or "argues the other way") prompts you to reuse or challenge earlier work right when it matters.

## Plain Markdown underneath

Many tools that offer typed graphs or structured views move your writing into a proprietary database, making exit painful.

Numen keeps every note as an ordinary `.md` file in ordinary folders on disk. Your directional links (`parent`, `child`, and `jump`) are saved as a `links:` list in the note's YAML frontmatter, while inline `[[wikilinks]]` stay right in your paragraphs:

```yaml
---
links:
  - to: '[[Thermodynamics]]'
    role: parent
  - to: '[[Entropy as disorder]]'
    role: jump
    label: 'argues the other way'
---
```

You can read and edit every file in any text editor or Markdown app. Renaming or moving a note inside Numen repairs the links that would otherwise break; a rename done in another app while Numen is closed leaves links to the old name dangling. Any extra fields you already keep in your notes stay untouched. Because your folder of plain Markdown files is always the source of truth, you are never locked into a proprietary format.

## Trade-offs

This workflow comes with real trade-offs worth weighing before you switch.

Choosing a link role (`parent`, `child`, or `jump`) takes a second longer than typing `[[anything]]` mid-sentence. That extra second is what keeps the graph readable as the vault grows, because the tool knows the difference between hierarchy and lateral links. You can still write plain `[[wikilinks]]` when you want zero friction, and add a typed link later by dragging between the two nodes.

Saved Searches also cannot fix empty captures. If a vault is full of untitled clippings with two-word fragments, no search tool will turn them into insight. Live queries remove manual filing, not the habit of writing one clear sentence about why a note matters.

If you rely on a freeform canvas or Obsidian's plugin ecosystem, see [how Numen compares with Obsidian](/vs/obsidian).

If your vault has grown past the point where folders and global graphs help you find your own ideas, try this workflow on your existing Markdown folder. [Download Numen](/#get) to test Saved Searches and the Plex locally, or read [why global note graphs turn into hairballs](/blog/why-global-note-graphs-turn-into-hairballs) for a deeper look at navigating one note and its neighbors.
