---
title: "An AI Research Agent Whose Quotes You Can Check"
description: "Four research and writing workflows with an AI agent over local notes, PDFs, and transcripts, where cited notes and passages link back to the source."
publishedAt: 2026-12-08
author: "Aleksei Leontev"
tags:
  - workflow
  - ai
  - research
  - writing
draft: false
---

If you have tried using a chat assistant or NotebookLM for serious research, you already know the pattern. You ask a question about a set of papers or books. The model returns three confident paragraphs with author names, quotes, and page numbers. Then you check the first quote. The wording is changed, the page is wrong, and the second claim merges two authors who actually disagreed.

Once that happens twice, you stop trusting the summary. You end up re-reading every source manually just to figure out which sentences are real and which ones were invented to make the paragraph flow.

Cloud chat tools have a second limit. They only see the handful of files you remembered to upload into that thread or notebook. Real research lives across hundreds of Markdown notes, dozens of PDF books, scanned articles, and lecture transcripts collected over years. Uploading private drafts or reference books to a third-party server for every project is slow and often unacceptable on privacy grounds.

A useful research assistant needs to work inside your local library, search notes, PDFs, and transcripts on its own, show every file it opened, and link what it cites back to the passage so you can check it.

Here are four workflows.

## Before the first prompt

The agent panel answers through a connection you add once. Open **Settings → Connections → Add connection** and add an agent: **Claude Code**, **Codex**, or **Antigravity** if you already use one of them, or **Numen agent**, Numen's own, which chats through a model connection you add next to it (a local model or a cloud provider, see [Workflow 4](#workflow-4-choose-the-model-for-each-conversation)). The picker under the panel's input field chooses the agent and model for each conversation.

## Workflow 1: Spot contradictions across books and notes

When you read across multiple sources over several months, it is easy to remember the general consensus and forget where two authors diverge. Finding those disagreements manually means opening several PDFs, running keyword searches, and flipping between notes.

In Numen, the agent panel sits beside your active note and reads the vault through Numen's own search and reading tools: Markdown notes, indexed PDFs, EPUBs, and transcripts of recordings. You do not need to upload files or paste excerpts into a prompt.

A practical prompt looks like this:

> Compare how my note on entropy and the Boltzmann 1877 PDF in this vault treat the link between entropy and the number of arrangements. List where they disagree, and link each point to the exact passage.

As the agent works, the panel displays every step live: which searches it ran, which notes it read, and which passages of a PDF it opened. The agent is instructed to link what it cites: a cited note or passage in the answer is a link that opens the note, or the highlighted passage, in a tab beside the conversation.

![The agent answering a question about Maxwell's demon, with links to the notes Entropy and Landauer's principle and to Boltzmann 1877](../../assets/app-agent-chat-light.webp)

Instead of trusting the model's summary of a disagreement, you click two links, read the original paragraphs side by side, and judge for yourself.

## Workflow 2: Draft an outline grounded in your own sources

Suppose you are writing an essay and already have material scattered across fifteen Markdown notes, three reference PDFs, and a seminar transcript. Open a fresh draft note and ask:

> Search my vault for everything I have collected on local-first sync conflict resolution, including the lecture transcript from October and the three papers in the references folder. Create a structured outline in this note where every section bullet links to the supporting note, PDF passage, or transcript timestamp. Do not add claims that are not in the vault.

Because the agent knows which note you have open, "this note" works without repeating file paths. It searches across notes, books, and transcripts, reads the relevant sections, and writes the outline directly into your Markdown file.

Everything the agent writes is saved as plain Markdown on disk, immediately searchable and visible in the Plex. You can edit the draft in the editor while clicking through the links to verify quotes or replay the exact minute of a lecture. If the agent heads down the wrong path, pressing **Stop** halts the run at once.

## Workflow 3: Find missing links in your knowledge graph

Large note collections decay quietly. You write a detailed note on a topic, file it away, and six months later write a related note without remembering the earlier one.

Numen organizes connections in the Plex, a typed graph that shows one note and its neighbors, where relationships have explicit roles such as parent, child, jump, and reference. Because the agent can read your notes and inspect or edit their links, you can use it to audit your graph after a writing session.

With your new note open, try a prompt like:

> Read this note and search the vault for existing notes that belong as a parent topic, a related jump, or a counterargument. Suggest the specific links with a one-sentence reason for each before adding them.

The agent edits files without a confirmation step, so asking it to propose links first is how you keep control of your taxonomy. When the list looks right, tell it which links to add. The agent updates the links in the Markdown files, shows each change in the panel, and the connections appear immediately in the Plex.

## Workflow 4: Choose the model for each conversation

Different material has different privacy requirements. Public history notes and technical articles are very different from client interviews, medical records, or an unpublished manuscript.

Numen does not lock you into a single vendor or hosted subscription. You can run the Numen agent on a local model completely offline, use your own cloud API key, or use a coding assistant you already have.

- **Fully offline on your laptop.** Run a local model with Ollama or LM Studio and add it under **Settings → Connections → Add connection** as an **OpenAI-compatible server** (for Ollama, the address is `http://localhost:11434/v1`). Then add a **Numen agent** connection and pick the local model in the panel's picker. Sensitive drafts, interviews, or records never leave your computer, and meaning-based search runs locally as well.
- **Your own cloud model.** Add an **OpenAI** or **OpenRouter** connection with your own API key, plus a **Numen agent** connection, when you want stronger synthesis on non-sensitive research. Keys are kept in the system keychain.
- **Assistants you already use.** Claude Code, Codex, and Antigravity can answer in the agent panel itself. You can also connect them from a terminal to Numen's local MCP server while Numen is open. Connected that way, they keep their own shell and file access; Numen only adds its vault tools.

The [connections guide](https://docs.numen.md/connections/) and the [MCP server guide](https://docs.numen.md/connect/) have the exact steps.

## What the panel agent cannot do

These limits hold for every agent that answers in Numen's panel, not for an assistant you connect from a terminal:

- It has no shell. It works only through Numen's vault tools, cannot run a command on your computer, and cannot read files outside the open vault folder.
- Commands configured in a vault folder are always rejected, so a synced or shared vault cannot make your machine run anything.
- Claude Code in the panel ignores what is configured for it on this machine: standing instructions, hooks, skills, and plugins.

## What leaves your machine

Numen itself does not receive your notes. With a cloud model, the provider receives your question, the conversation so far, which note you have open, and the passages the agent reads to answer. With a local model, nothing leaves the computer. If you turn on [Numen Sync](/sync), your vault is uploaded end-to-end encrypted, and the relay cannot read it.

## Where it still goes wrong

Direct library access removes the upload bottleneck and makes verification fast, but it does not eliminate the limits of language models.

Any AI model can still misread nuance, flatten a qualified argument into a blunt assertion, miss a relevant note that uses different terminology, or leave a claim without a link. That is why clickable passage links matter more than clever prompts. Verification has to be cheap enough that you actually do it before citing a source.

Local models also carry a hardware trade-off. A smaller local model running on a laptop keeps sensitive material completely offline, but it is slower and less thorough at synthesizing ten long documents than a top cloud model. You switch between them in the panel's picker: local models for private or simpler tasks, cloud models for heavier synthesis on non-sensitive material.

## Trying it

To try these workflows on your own folder of Markdown notes, PDFs, and recordings without migrating into a proprietary database, [download Numen](/#get) and choose **Create vault** on the start screen to use an existing folder.

To see how the local indexing and passage retrieval behind these workflows work across large libraries, read [how to search hundreds of PDFs and lectures locally](/blog/search-hundreds-of-pdfs-and-lectures-locally).
