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

Put a scanned PDF in your vault folder, right-click it in the file tree, and choose **Recognize text**. When recognition finishes, press `Ctrl+K` (`⌘K` on macOS), type a phrase from the book, and open the result: the reader opens at that page with the passage highlighted.

The same search covers your Markdown notes, digital PDFs, EPUBs, and transcribed recordings, by exact words or by meaning, and everything runs on your own computer. Here is the workflow step by step.

## Step 1: Recognize text in your scans

Numen treats a vault as an ordinary folder on disk. There is no database to import into and no renaming of files to opaque IDs. Put your PDFs, scanned books, and EPUBs alongside your Markdown notes, organized however you already work.

Digital PDFs and EPUBs are indexed as soon as the folder is scanned. Scanned PDFs (and image files such as PNG or JPEG pages) contain no selectable text, so Numen's Document OCR plugin reads them on your machine. Run **Recognize text** from a file's right-click menu in the file tree, or turn on **Recognize automatically** in the plugin settings (it is off by default) to recognize every PDF and image in the vault that has no text.

![Starting Document OCR or proofreading from the command palette over a scanned PDF in Numen](../../assets/window-ocr-light.webp)

Your original PDF is never modified. Recognized text and word positions on each page are stored separately in a hidden folder inside your vault, so your files stay unchanged when you share or sync them. OCR runs in the background while you keep working, shows progress in the title bar, and saves progress as it goes. If you close your laptop halfway through a 500-page scan, it resumes where it stopped the next time you open the app.

Every recognized word has its position on the page recorded, which is what lets search open a scanned page at the matching lines.

## Step 2: Search by exact phrase or by meaning

Press `Ctrl+K` (`⌘K` on macOS) to search the whole vault. Results appear in three bands as they are computed:

| Band | What it matches |
| --- | --- |
| **Names** | Note titles and document names that match what you typed. |
| **Text** | Exact words, headings inside notes, chapter titles, and text inside PDFs, EPUBs, and transcripts. |
| **Meaning** | Passages that are about what you typed, even when they use different wording or another language. |

The first two bands use local text matching and appear almost immediately. The **Meaning** band uses an embedding model, so you can type a rough paraphrase of an argument you half-remember and still find the passage. With the default local model, nothing you type or index leaves your machine. If you set **Source** in the Vector Embeddings settings to **Connection**, the remote service receives your query text and the indexed passages.

![Unified search across note names, exact PDF text, and meaning-based matches in Numen](../../assets/window-search-light.webp)

## Step 3: Open the result

Choosing a result opens the match, not just the file:

- A match inside a PDF or scanned book opens the reader at that page, with the matched passage highlighted.
- A match inside an EPUB opens the book at that spot in reflowed columns, keeping your reading position when you resize the pane or change the font size.
- For a match inside a Markdown note, `Enter` shows the note in the Plex and `Shift+Enter` opens it in the editor at the matching heading.
- A match inside a transcribed lecture opens the recording at the second the words were spoken.

If you already know the note you want, **Go to note** (`Ctrl+G`, `⌘G` on macOS) opens a faster name-only switcher.

For questions that span several books, the built-in agent searches and reads the same library and links every passage it cites; see [checking AI research answers against your sources](/blog/verify-ai-research-citations).

## Trade-offs

**First-run model download.** Keyword search works with no downloads. Local OCR and local meaning search fetch their models on first use: about 140 MB for OCR and about 135 MB for the default meaning-search model. After that, both work offline. If you prefer no meaning-search model on disk, disable the **Vector Embeddings** plugin and use exact text search.

**OCR takes time on long scans.** On a Ryzen 7 6800U laptop, a real book page scanned at 300 dpi takes about 8.6 seconds, and a 546-page scan took about 75 minutes. OCR runs in the background, resumes after restarts, and happens once per book.

**EPUB edge cases.** Standard EPUBs open and index cleanly, including printed-edition page numbers when the file provides them. DRM-locked EPUBs cannot be read or indexed, and fixed-layout books such as comics or illustrated albums are not reflowed into text columns.

**When another tool fits better.** If you have 20 public PDFs and want a quick cloud summary without downloading models or waiting for OCR, Google NotebookLM is faster to start. If you work only on macOS and rely on AppleScript workflows, mail archiving, or smart groups, DEVONthink is a strong option.

Numen fits a library of PDFs, scanned books, EPUBs, recordings, and notes kept in plain folders on macOS, Windows, or Linux. A search result opens the note, the PDF page with the passage highlighted, or the moment in the recording.

[Download Numen](/#get) to try the workflow on a folder of your own books and notes. For the benchmarks behind the local search index, read [local semantic search without the cloud](/blog/local-semantic-search-without-cloud).
