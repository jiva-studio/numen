---
title: "Moving From Obsidian to Numen: What Carries Over and What Does Not"
description: "Open an existing Obsidian vault in Numen without importing anything: which links and properties work, which syntax stays plain text, and how to add structure."
publishedAt: 2026-12-09
author: "Aleksei Leontev"
tags:
  - workflow
  - obsidian
  - migration
  - markdown
draft: false
---

Choose **Create vault** and select your Obsidian folder. Numen opens your notes in place, creates a `.numen` folder for its own data, and leaves `.obsidian` alone. Nothing is imported, copied, converted, or renamed.

This guide lists what works as it is, what shows up as plain text, and how to run Numen and Obsidian on the same folder.

## Step 1: Open the folder you already have

**Create vault** is on the start screen. Once Numen knows the vault, **Open vault** in the command palette (`Ctrl+P`, `⌘P` on macOS) switches to it. Your notes stay where they are, in the folders you made.

![Files and two notes open one above the other in Numen, read straight from an existing vault folder](../../assets/window-editor-light.webp)

Numen writes its own files into the `.numen` folder: the vault's identity, recognized text from scanned PDFs, and transcripts. The search index lives in Numen's data folder on your machine, and settings live in Numen's own config file. Every folder whose name starts with a dot is left alone, so Numen never reads or writes `.obsidian`, and Obsidian's settings, themes, and plugins stay as they were.

The first scan indexes the notes in the folder, and the text of PDFs and EPUBs keeps indexing in the background. After that, startup only checks what changed.

Two things in an Obsidian vault behave differently in Numen from the first minute:

- **A `Templates/` folder is picked up as Numen templates at once.** Obsidian placeholders such as `{{title}}` and `{{date}}` make a template fail with an error until you rewrite them in Numen's syntax (see [Templates, daily notes, and sync](#templates-daily-notes-and-sync)).
- **Numen reserves four frontmatter properties: `title`, `id`, `type`, and `links`.** If your notes already use `links:` as a plain list of strings, or `id:` for something else, Numen reports those notes as having a frontmatter problem. It does not change them; rename the property in those notes to make the report go away.

## Step 2: Check what works as it is

The everyday core of an Obsidian vault works without any changes:

| In your vault | In Numen |
| :--- | :--- |
| `[[Note]]`, `[[Note\|alias]]`, `[[Note#Heading]]` | Resolve in this order: the exact path from the vault root, then a path relative to the linking note's folder, then the file name. Case does not matter. |
| Two notes with the same name | The link goes to the nearest one by folder, and Numen marks it as ambiguous instead of guessing silently. |
| Frontmatter properties | Preserved byte for byte when Numen edits a note: unknown keys, key order, and line endings stay untouched. Broken YAML is reported, never "repaired". |
| `tags:` in frontmatter | Read by the built-in Taxonomy plugin, including nested tags like `Projects/Web`. Saved searches can filter by them with `hasTag("Projects")`. |
| PDFs, EPUBs, recordings | Opened in built-in readers and searched by their text. Scanned PDFs and images (PNG, JPEG, GIF, WebP) get local OCR when you run **Recognize text**, or on their own once you turn on **Recognize automatically**, which is off by default. A WAV, MP3, or FLAC recording gets a local transcript when you press **Transcribe**. |
| Images and other files | Listed in the file tree, where you can rename, move, and delete them. |

Some shortcuts differ from Obsidian's:

| In Obsidian | In Numen |
| :--- | :--- |
| `Ctrl+O`, quick switcher | `Ctrl`/`⌘`+`G`, **Go to note** |
| `Ctrl+Shift+F`, search | `Ctrl`/`⌘`+`K`, search the vault |
| `Ctrl+P`, command palette | `Ctrl`/`⌘`+`P`, command palette |

## Step 3: Know what shows as plain text

Numen's editor understands CommonMark and GitHub-flavored Markdown: headings, lists, quotes, code blocks, tables, emphasis, links, and images. Obsidian-specific extensions are not rendered yet. Nothing is lost or rewritten; the text simply stays visible as you typed it.

- **Embeds** (`![[Note]]`, `![[image.png]]`) show as a link with a leading `!`, not as transcluded content. Standard Markdown images (`![](path.png)`) are drawn inline.
- **Callouts** (`> [!note]`) show as ordinary blockquotes.
- **Math**, **Mermaid diagrams**, **highlights** (`==text==`), **comments** (`%% … %%`), and **footnotes** stay as plain text.
- **Block references** (`[[Note#^id]]`) open the note but do not jump to the block.
- **`aliases:`** and **`title:`** are kept in the file but are not used to resolve links.
- **Inline `#tags`** in the body are not read; only frontmatter `tags:` count.
- **Markdown links** (`[text](other.md)`) open with `Ctrl`/`⌘`-click, but they are not counted as links in backlinks or the graph, and renames do not update them.
- **Canvas** files, **Dataview** queries, and **Excalidraw** drawings are not supported. Dataview blocks show as code, and `.canvas` files stay untouched on disk.

If your vault leans heavily on any of these, keep Obsidian for those notes. Both apps can work on the same folder.

## Step 4: Run both apps on the same folder

You do not have to switch in one go. Numen watches the folder and picks up every change Obsidian makes. A note that is open in Numen without unsaved edits reloads on its own. If a note changed on disk while you were editing it in Numen, the tab stops saving and asks whether to **Keep mine** or **Take the file's**, so neither app silently overwrites the other.

One rule matters while you run both: rename and move notes in Numen. When you move a note inside Numen, it rewrites the wikilinks that would otherwise break, keeping aliases and heading fragments intact. A rename done in another app looks to Numen like one note deleted and another created, and links to the old name stay dangling until you fix them.

## Step 5: Add structure where it pays off

Everything above keeps your vault working as it is. The reason to move is what Numen adds on top.

**Typed links instead of a tangle.** Your existing wikilinks show up in the Plex as plain references. Where a relationship matters, turn it into a `parent`, `child`, or `jump` link by dragging between nodes, or select several notes in the file tree and drop them onto a relation to link them all at once. The links are saved as a `links:` block in each note's frontmatter, which Obsidian simply shows as a property. Read [why global note graphs turn into hairballs](/blog/why-global-note-graphs-turn-into-hairballs) for the reasoning behind the model. [Watch how to find an old note in Plex](/blog/how-to-find-old-notes-in-a-large-knowledge-graph) to see those three kinds of links in use.

**Let the agent do the tedious part.** If your vault is organized with Maps of Content or folder hierarchies, connect an agent first (**Settings → Connections**). Then open an index note and ask the agent to show, as a diff, the parent links it would add for the notes listed there. It prepares the diff without writing the file; tell it to apply the change once the diff looks right. Numen has no one-click converter for Breadcrumbs fields or MOCs, so this is the practical route.

**Saved Searches instead of manual indexes.** A query like `hasTag("Projects") && meaning("deadline")` becomes a note that keeps itself up to date. See [how Saved Searches and a map of one note and its neighbors keep notes alive](/blog/stop-building-a-note-graveyard).

**Your PDFs and recordings become searchable.** The attachments folder that Obsidian only displays becomes part of search: scanned books get their text once you run **Recognize text**, lectures get transcripts once you press **Transcribe**, and every result opens at the exact page or second. See [how to search hundreds of scanned PDFs and books](/blog/search-hundreds-of-pdfs-and-lectures-locally).

## Templates, daily notes, and sync

**Templates** work through the built-in Templates plugin with **New note from template**. Everything under `Templates/` and every note named `*.template.md` is a template. The syntax differs from Obsidian's core templates and Templater: variables are written as `{{ .title }}` and dates as `{{ date "YYYY-MM-DD" }}`. Obsidian's `{{title}}` and `{{date}}` make the template fail with an error, and Templater's `<% %>` stays as literal text, so rewrite the placeholders in each template once.

**Daily notes** have no dedicated command. A daily template can write the date and links to yesterday and tomorrow into the note, but you type the date as the note's name yourself.

**Sync** does not need to change. If you sync the vault with Syncthing, Git, iCloud, or Dropbox today, keep doing so; Numen only sees a folder. If you use Obsidian Sync, either point a folder sync tool at the vault or use [Numen Sync](/pro), which is end-to-end encrypted and signs in without an email or password (the checkout asks for an email for the receipt).

## Trade-offs

Numen is not a drop-in replacement for every Obsidian setup.

If your vault depends on community plugins such as Kanban boards, or on the syntax listed in Step 3, those parts will not work in Numen, and there is no equivalent plugin to install. Numen runs on macOS, Windows, and Linux.

In exchange, search over PDFs, books, and recordings, a typed graph, saved searches, and an agent all work over the same Markdown files you already have.

## Try it on your vault

The safest way to try it is on the vault you already use. [Download Numen](/#get), choose **Create vault** on the start screen, and point it at your Obsidian folder. Nothing in the folder is converted. For a side-by-side overview of both apps, see [Numen vs. Obsidian](/vs/obsidian).
