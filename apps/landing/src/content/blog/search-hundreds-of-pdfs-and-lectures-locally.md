---
title: "Search Hundreds of Scanned PDFs, Books, and Lectures Without the Cloud"
description: "A local workflow for searching hundreds of PDFs, scans, EPUBs, and transcribed lectures by exact words or by meaning, without uploading your library."
publishedAt: 2026-12-07
author: "Aleksei Leontev"
tags:
  - workflow
  - pdf
  - search
  - research
draft: false
---

Most research libraries start as a tidy folder. Six months into a thesis, a legal review, or a book project, that folder holds two hundred PDFs, a few dozen scanned monographs, twenty EPUBs, and a pile of Markdown notes. Then comes the afternoon when you need one specific argument: you remember an author comparing two treaties, or a footnote explaining why a translation shifted meaning, but you cannot remember the exact phrasing or which file held it.

Standard search fails here in two separate ways. First, `Ctrl+F` and operating system search stop at the cover page of any scanned PDF because every page is an image rather than selectable text. Second, even when a PDF or EPUB has clean text, keyword search only finds the exact words you type. If you remember the concept in English and the source is a Russian or German paragraph, or if the author used different terminology, keyword search returns nothing.

The usual workarounds each ask for an awkward compromise. Obsidian keeps notes in plain Markdown, yet it has no built-in OCR for scanned PDFs and leaves that to community plugins. DEVONthink Pro handles local OCR and large PDF archives well, but it runs only on macOS. Google NotebookLM answers questions across uploaded PDFs quickly, but it caps the number of sources per notebook and requires uploading your private notes, unpublished drafts, and books to Google's servers.

If you keep hundreds of PDFs, scans, and EPUBs in ordinary folders on your own computer and want to search them by exact words or by meaning, jumping straight to the highlighted sentence on the original page, here is a three-step local workflow in Numen.

## Step 1: Drop your PDFs, scans, and EPUBs into your vault folder

Numen treats a vault as an ordinary folder on disk. There is no proprietary database to import into and no renaming files to opaque IDs. Put your PDFs, scanned books, and EPUBs alongside your Markdown notes, organized however you already work.

Digital PDFs and EPUBs are indexed as soon as the folder is scanned. Scanned PDFs (and image files such as PNG or JPEG pages) contain no selectable text, so Numen's Document OCR plugin reads them on your machine. Turn on **Recognize automatically** in the plugin settings (it is off by default) to recognize every PDF and image in the vault that has no text, or run **Recognize text** from the command palette or the file tree's right-click menu on a single file.

![Starting Document OCR or proofreading from the command palette over a scanned PDF in Numen](../../assets/window-ocr-light.webp)

Your original PDF is never modified. Recognized text and word positions on each page are stored separately in a hidden folder inside your vault, so your files stay completely unchanged when you share or sync them. OCR runs in the background while you keep working, showing progress in the title bar, and saves progress as it goes. If you close your laptop halfway through a 500-page scan, it resumes where it stopped next time you open the app.

Once a book finishes OCR, every word on every page has its position recorded. That is what lets search jump to the exact lines on a scanned page instead of dumping you at page 1.

## Step 2: Search by exact phrase or by meaning in one query

Press `Ctrl+K` (`⌘K` on macOS) to open search across your entire vault. One search field covers your Markdown notes, digital PDFs, scanned books, EPUBs, and any audio recordings you have transcribed.

Results appear in three bands as they are computed:

| Band | What it matches |
| --- | --- |
| **Names** | Note titles and document names that match what you typed. |
| **Text** | Exact words, headings inside notes, chapter titles, and text inside PDFs, EPUBs, and transcripts. |
| **Meaning** | Passages that are about what you typed, even when they use different wording or another language. |

The first two bands rely on local text matching and appear almost immediately. The **Meaning** band runs a small search model on your computer, so you can type a rough paraphrase of an argument you half-remember and still pull up the passage. Because the model runs locally, nothing you type or index leaves your machine.

![Unified search across note names, exact PDF text, and meaning-based matches in Numen](../../assets/window-search-light.webp)

Choosing a result takes you to the match rather than just opening a file:

- A match inside a PDF or scanned book opens the reader at that exact page, with the matched passage highlighted in place on the page.
- A match inside an EPUB opens the book at that spot in clean reflowed columns, preserving your reading position even when you resize the pane or adjust the font size.
- For a match inside a Markdown note, `Enter` shows the note in the Plex and `Shift+Enter` opens it in the editor at the matching heading.
- A match inside a transcribed lecture opens the recording at the second the words were spoken.

If you already know the exact note you want and do not need full-text or meaning results, **Go to note** (`Ctrl+G`, `⌘G` on macOS) opens a faster name-only switcher.

## Step 3: Ask the built-in agent for verifiable passages across books

Keyword and meaning search are ideal when you want one passage. Research often asks a broader question: where do three different books disagree on a definition, or which chapters mention a particular historical figure in passing?

Open the agent panel alongside your current note (`Ctrl+Shift+A` on Windows and Linux, `⌘⇧A` on macOS) and ask in plain language. The agent works inside your vault using the same search and reading tools you have. You can watch each step as it runs: which queries it runs, which books and notes it opens, and which passages it reads.

The difference between this and pasting excerpts into a web chat is verification. The agent is instructed to link every note and book passage it cites. Click a citation and the source PDF, EPUB, or note opens in a tab right next to the conversation, scrolled to the exact passage with the text highlighted. You check the author's actual words with your own eyes in one click before quoting anything into your own draft.

You can also ask the agent to quote a verified passage directly into your current note, or to start OCR on a scanned book you just dropped into the folder. The agent cannot run system commands on your computer and cannot read files outside your vault folder.

One important distinction on privacy: keyword search, local OCR, and local meaning search run entirely on your machine with no account and no external service. The agent is the one part where you choose: with a local model it stays offline too; with a cloud model on your own API key, the provider receives your question, the conversation, the open note, and the passages the agent reads, not your whole vault.

## Trade-offs and when another tool fits better

Keeping everything local on your own disk has real costs.

**First-run model download.** Keyword search works immediately with zero downloads. Local OCR and local meaning search fetch their on-device models on first use: about 140 MB for OCR and about 135 MB for the default meaning-search model. After that one-time download, both work offline. If you prefer no meaning-search model on disk, disable the **Vector Embeddings** plugin and stick to exact text search.

**OCR takes time on 500-page scans.** On a Ryzen 7 6800U laptop, a real book page scanned at 300 dpi takes about 8.6 seconds, and a 546-page scan took about 75 minutes. On an Apple M4, a synthetic test page took about 1 second, which is not a measurement of a real book page. OCR runs in the background, resumes after restarts, and only needs to happen once per book, but it is not instant.

**EPUB edge cases.** Standard EPUBs open and index cleanly, including printed-edition page numbers when the file provides them. DRM-locked EPUBs cannot be read or indexed, and fixed-layout books such as comics or illustrated albums are not reflowed into text columns.

**When another tool is the better choice.** If you have 20 public PDFs and want a quick cloud summary in two minutes without downloading models or waiting for local OCR, Google NotebookLM is faster to start. If you work exclusively on macOS and rely on AppleScript workflows, mail archiving, or smart groups, DEVONthink remains a strong option.

Numen fits the library most long-term researchers actually accumulate: hundreds of PDFs, scanned books, EPUBs, and personal notes kept in plain folders across macOS, Windows, and Linux, searchable offline in seconds, with every result opening at the exact highlighted passage on the page.

[Download Numen](/#get) to try the workflow on a folder of your own books and notes. For the benchmarks behind the local search index, read our deep-dive on [local semantic search without the cloud](/blog/local-semantic-search-without-cloud).
