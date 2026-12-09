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

Run **Create saved search** from the command palette and give it a title. In the new tab, click the edit button at the top right and enter:

```text
hasTag("local-first")
```

Once you stop typing, the query is saved into the note and run, and every note whose `tags` property includes `local-first` appears in the results. Now create a new note, add `local-first` to its tags, and switch back: an open Saved Search runs again about two seconds after the vault changes, so the new note is already in the list. A closed one runs again once its last run is older than the **Refresh delay** setting, ten minutes by default.

![A Saved Search open in Numen, its results listed beside the note one of them points to](../../assets/app-saved-search-light.webp)

You define a topic once, and the vault assembles the view. Nothing has to be filed into a folder or added to an index note by hand.

## Build a fuller query

In Numen, search matches titles, headings, the full text (notes, PDFs, EPUBs, and transcripts), and meaning. One query can combine keywords, folders, tags, note properties, link structure, and meaning. Suppose you are collecting material on local-first software over several months:

```text
hasTag("local-first")
  && (words("CRDT OR merge") || meaning("how offline edits get merged"))
  && !path.startsWith("Archive/")
```

A Saved Search is an ordinary Markdown note: the query is in a fenced block, and you can write anything you like around it. You can also create one from a folder's **New** menu in the file tree, which files the note in that folder. To cap the list, wrap the whole query in parentheses and add `.top(20)`: `(hasTag("local-first") && ...).top(20)`. Add `&& isDescendantOf("Local-first software")` to keep only notes under that topic in your graph.

`hasTag` reads the `tags` property in a note's frontmatter, so the query above returns notes only. PDFs, books, and transcribed recordings have no tags; match them by where they live instead:

```text
(path.startsWith("Papers/") || path.startsWith("Lectures/"))
  && (words("CRDT OR merge") || meaning("how offline edits get merged"))
```

When you tag a new note, drop a paper into `Papers/`, or transcribe a lecture, the index updates and the Saved Search picks it up.

Because one note can match many Saved Searches, it does not need a single home. A note on Git merge conflicts appears in your version-control view, your distributed-systems view, and your essay research view without copying a file or moving it between folders.

## Navigate by neighborhood, not by the whole graph

Saved Searches answer "what do I have on this broad topic?" A different question appears once you are inside a note: what broader idea does this belong to, what breaks it down, and what contradicts it?

A global graph shows every other note in the vault, most of which you do not need for that question. What helps while writing is the immediate neighborhood of the note in front of you.

Numen's graph view, called the Plex, shows one note and its direct neighbors at a time. It arranges the connections around your active note in four fixed zones:

1. **Parents above:** the broader topics, projects, or concepts this note is under. A note can have multiple parents.
2. **Children below:** the sub-ideas, evidence, definitions, or tasks that break it down.
3. **Jumps to the left:** lateral links across branches, such as a counter-argument, an analogy, or a connection from another discipline.
4. **Siblings to the right:** other children of the same parents, populated automatically without adding extra links.

![The Plex around Entropy: parents above, jumps and references to the left, children below, siblings to the right, each note with its tags](../../assets/window-graph-light.webp)

Inline `[[wikilinks]]` from your prose also appear as references, and hovering over any node reveals the headings inside that note so you can jump straight to a section. Clicking a neighboring node moves it to the center and redraws the neighborhood around it.

Building the graph is a drag, not a form. Every node has a small handle: drag it upward to create a parent, downward for a child, or sideways for a jump. Release on empty space to name a new note, or on another node to link two notes you already have. **Relation** in the file tree's right-click menu creates a new child, parent, or jump note. The [Plex guide](https://docs.numen.md/plex/) walks through every gesture.

You do not need to remember the exact title of an observation you wrote fourteen months ago. When you open a parent topic or step across a jump while drafting, related notes from earlier months appear next to the editor. A sibling on the right or a labeled jump on the left ("boundary condition" or "argues the other way") lets you reuse or challenge earlier work while you write.

## Plain Markdown underneath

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

You can read and edit every file in any text editor or Markdown app. Renaming or moving a note inside Numen repairs the links that would otherwise break; a rename done in another app while Numen is closed leaves links to the old name dangling. Any extra fields you already keep in your notes stay untouched. Your folder of plain Markdown files is the source of truth.

## Trade-offs

Choosing a link role (`parent`, `child`, or `jump`) takes a second longer than typing `[[anything]]` mid-sentence. That extra second keeps the graph readable as the vault grows, because the tool knows the difference between hierarchy and lateral links. You can still write plain `[[wikilinks]]` when you want zero friction, and add a typed link later by dragging between the two nodes.

Saved Searches also cannot fix empty captures. If a vault is full of untitled clippings with two-word fragments, no search tool will turn them into insight. Live queries remove manual filing, not the habit of writing one clear sentence about why a note matters.

If you rely on a freeform canvas or Obsidian's plugin ecosystem, see [how Numen compares with Obsidian](/vs/obsidian).

[Download Numen](/#get) to try Saved Searches and the Plex on your existing Markdown folder, or read [why global note graphs turn into hairballs](/blog/why-global-note-graphs-turn-into-hairballs) for a deeper look at navigating one note and its neighbors.
