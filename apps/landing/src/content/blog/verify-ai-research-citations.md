---
title: "Check AI Research Answers Against Your Sources"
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

Ask the agent in Numen "Why doesn't Maxwell's demon break the second law?" and it answers from your own vault. Every note and passage it cites is a link: click it and the note, or the highlighted passage of the PDF, opens beside the conversation, so you can check each claim against the source before you use it.

The agent searches your Markdown notes, PDFs, EPUBs, and transcripts of recordings on its own and shows every file it opened. Below are the setup and four workflows.

## Before the first prompt

The agent panel answers through a connection you add once. Open **Settings → Connections → Add connection** and add an agent: **Claude Code**, **Codex**, or **Antigravity** if you already use one of them, or **Numen agent**, Numen's own, which chats through a model connection you add next to it (a local model or a cloud provider, see [Workflow 4](#workflow-4-choose-the-model-for-each-conversation)). The picker under the panel's input field chooses the agent and model for each conversation.

## Workflow 1: Check an answer against the passages it cites

The agent panel is next to your active note and reads the vault through Numen's own search and reading tools. You do not upload files or paste excerpts into a prompt.

In a vault with notes on thermodynamics and a copy of Boltzmann's 1877 paper, ask:

> Why doesn't Maxwell's demon break the second law?

As the agent works, the panel shows every step live: which searches it ran, which notes it read, and which passages of a PDF it opened. The answer below links to the note **Landauer's principle**, to the section of the note **Entropy** that makes the same point, and to **Boltzmann 1877** at the page where the arrangements are counted.

![The agent answering a question about Maxwell's demon, with links to the notes Entropy and Landauer's principle and to Boltzmann 1877](../../assets/app-agent-chat-light.webp)

Click each link and read the original paragraph in the tab beside the conversation. If the answer says something the source does not, you see it at once. A follow-up such as "Where do Entropy and Boltzmann 1877 disagree? Link each point to the passage" works the same way.

## Workflow 2: Draft an outline grounded in your own sources

Open a fresh draft note and ask:

> Search my vault for everything on Maxwell's demon, including the lecture transcript and the PDFs in Reading. Show me, as a diff for this note, a structured outline where every bullet links to the supporting note, PDF passage, or transcript timestamp. Do not add claims that are not in the vault.

Because the agent has access to the note you have open, "this note" works without repeating file paths. It searches across notes, books, and transcripts, reads the relevant sections, and answers with the outline as a diff against the open note. The file is not written yet; tell the agent to apply the diff once it looks right, or ask for changes first.

The applied outline is plain Markdown on disk, searchable at once and visible in the Plex. Click through its links to check quotes or replay the exact minute of a lecture. If the agent heads down the wrong path, **Stop** halts the run at once.

## Workflow 3: Find missing links between notes

Numen organizes connections in the Plex, a typed graph that shows one note and its neighbors, where relationships have explicit roles such as parent, child, jump, and reference. The agent can read your notes and inspect and edit their links, so you can use it to check new notes after a writing session.

With a new note open, try:

> Read this note and search the vault for existing notes that belong as a parent topic, a related jump, or a counterargument. Show the links you would add to this note as a diff, with a one-sentence reason for each.

Tell the agent which links to keep; it writes those into the note, and they appear in the Plex.

## Workflow 4: Choose the model for each conversation

You can run the Numen agent on a local model completely offline, use your own cloud API key, or use a coding assistant you already have.

- **Fully offline on your laptop.** Run a local model with Ollama or LM Studio and add it under **Settings → Connections → Add connection** as an **OpenAI-compatible server** (for Ollama, the address is `http://localhost:11434/v1`). Then add a **Numen agent** connection and pick the local model in the panel's picker. Meaning-based search uses a local embedding model by default. If you set the Vector Embeddings plugin's **Source** to **Connection**, that service receives your search queries and the indexed passages of your notes.
- **Your own cloud model.** Add an **OpenAI** or **OpenRouter** connection with your own API key, plus a **Numen agent** connection. Keys are kept in the system keychain.
- **Assistants you already use.** Claude Code, Codex, and Antigravity can answer in the agent panel itself. You can also connect them from a terminal to Numen's local MCP server while Numen is open. Connected that way, they keep their own shell and file access; Numen only adds its vault tools.

The [connections guide](https://docs.numen.md/connections/) and the [MCP server guide](https://docs.numen.md/connect/) have the exact steps.

## What the panel agent cannot do

These limits hold for every agent that answers in Numen's panel, not for an assistant you connect from a terminal:

- It has no shell. It works only through Numen's vault tools, cannot run a command on your computer, and cannot read files outside the open vault folder.
- Commands configured in a vault folder are always rejected, so a synced or shared vault cannot make your machine run anything.
- Claude Code in the panel ignores what is configured for it on this machine: standing instructions, hooks, skills, and plugins.

## What leaves your machine

Numen itself does not receive your notes. With a cloud model, the provider receives your question, the conversation so far, which note you have open, and the passages the agent reads to answer. With a local model and the local embedding model, nothing leaves the computer. A remote embedding model receives the query text and the indexed passages. If you turn on [Numen Sync](/sync), the relay stores encrypted copies of your files; it cannot read their contents or paths.

## Where it still goes wrong

A model can still misread nuance, flatten a qualified argument into a blunt assertion, miss a relevant note that uses different terminology, or leave a claim without a link. Links to the passage make checking cheap enough that you do it before citing a source.

A smaller local model keeps sensitive material offline, but it is slower and less thorough at combining ten long documents than a large cloud model. You switch between them in the panel's picker.

## Trying it

[Download Numen](/#get) and choose **Create vault** on the start screen to open an existing folder of Markdown notes, PDFs, and recordings.

To see how the indexing and passage search behind these workflows work, read [how to search hundreds of PDFs and lectures locally](/blog/search-hundreds-of-pdfs-and-lectures-locally).
