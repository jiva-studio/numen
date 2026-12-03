<div align="center">

<p>
<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/assets/readme-header-dark.svg">
  <source media="(prefers-color-scheme: light)" srcset="docs/assets/readme-header-light.svg">
  <img alt="numen — Thinking Workspace" src="docs/assets/readme-header-light.svg" width="232">
</picture>
</p>

<p><em>Local-first workspace for Markdown notes, books, audio, typed graphs, AI agents, and spaced repetition. No accounts, no cloud lock-in, no telemetry.</em></p>

<p>
<picture>
  <source media="(prefers-color-scheme: dark)" srcset="apps/landing/src/assets/window-demo-dark.webp">
  <source media="(prefers-color-scheme: light)" srcset="apps/landing/src/assets/window-demo-light.webp">
  <img alt="A note in Numen, with its graph and the agent panel" src="apps/landing/src/assets/window-demo-light.webp" width="920">
</picture>
</p>

[![Total Downloads](https://img.shields.io/github/downloads/jiva-studio/numen/total?color=2ea44f&logo=github)](https://github.com/jiva-studio/numen/releases)
[![License: AGPL v3](https://img.shields.io/badge/License-AGPL%20v3-blue.svg)](LICENSE)
[![Coverage](https://img.shields.io/endpoint?url=https://gist.githubusercontent.com/akdasa/d232b23b1b45234f6fd6570b93f2e63a/raw/coverage.json)](https://github.com/jiva-studio/numen)
[![Mutation Score](https://img.shields.io/endpoint?url=https://gist.githubusercontent.com/akdasa/d232b23b1b45234f6fd6570b93f2e63a/raw/mutation.json)](https://github.com/jiva-studio/numen)
[![CI](https://img.shields.io/github/actions/workflow/status/jiva-studio/numen/ci.yml?branch=main&label=CI)](https://github.com/jiva-studio/numen/actions/workflows/ci.yml)
[![Acceptance](https://img.shields.io/endpoint?url=https://jiva-studio.github.io/numen/acceptance/badge.json)](https://jiva-studio.github.io/numen/acceptance/)
[![Scorecard](https://img.shields.io/ossf-scorecard/github.com/jiva-studio/numen?label=Scorecard)](https://securityscorecards.dev/viewer/?uri=github.com/jiva-studio/numen)
[![OpenSSF Best Practices](https://www.bestpractices.dev/projects/15543/badge)](https://www.bestpractices.dev/projects/15543)
[![CodeQL](https://github.com/jiva-studio/numen/actions/workflows/codeql.yml/badge.svg)](https://github.com/jiva-studio/numen/actions/workflows/codeql.yml)

**[Download](#download)** · [Website](https://numen.md) · [User Manual](https://docs.numen.md) · [Forum](https://forum.numen.md) · [Contributing](CONTRIBUTING.md)

</div>

## Why Numen

Deep reading and study usually fragment across separate apps — a note editor, a PDF/EPUB reader, a transcription tool, a flashcard app, and an AI chat — or get trapped in a proprietary cloud database. Numen keeps the whole loop (**source → notes → graph → memory**) in one local desktop application backed by plain files you own.

## Features

- **Plain Markdown on disk** — ordinary `.md` files with wikilinks that automatically repair on rename or move. Edit with external tools or track in Git anytime.
- **Focused workspace** — live-preview editor, split panes with linked tabs, templates, hierarchical tags, Todos, and 44 built-in themes.
- **Typed semantic graph (The Plex)** — directional links (`parent`, `child`, `jump`, `reference`) rendered as a focused neighborhood around the active note so large vaults stay readable.
- **PDF, EPUB, local OCR & offline transcription** — built-in book/PDF readers with passage links, offline PaddleOCR for scanned documents, in-app voice recorder, local speech-to-text (Silero VAD + Parakeet TDT) with clickable transcripts, and web/video importing.
- **3-way local search** — instant search across **Names**, **Text** (SQLite FTS5), and **Meaning** (local ONNX vector embeddings + optional local reranking), plus a query language for saved searches.
- **Spaced repetition (FSRS)** — flashcards, card models, and review presets authored in Markdown, with daily time budgets, exam-date pacing, and a lightweight `numen-flashcards` companion window.
- **Sandboxed AI agents & MCP server** — built-in assistant (OpenAI, OpenRouter, Ollama/LM Studio) plus ACP support for Claude Code, Codex, and Antigravity. No shell access, inline edit diffs, and an embedded MCP server for external tools.
- **Optional E2E encrypted sync & sharing** — sync vaults across devices or share read-only folders with end-to-end encryption, using a passwordless 12-word key and a printable 2-of-3 PDF Recovery Kit.
- **Extensible & scriptable** — 40+ modular plugins, a headless CLI (`numen-cli`), and an Android companion app.

See [numen.md](https://numen.md) for a full visual tour and [docs.numen.md](https://docs.numen.md) for the user manual.

## How a Vault Looks on Disk

A vault is any ordinary directory — no import step, no hidden database locking your prose. Unknown YAML keys and line endings are preserved verbatim.

```text
my-vault/
├── Thermodynamics.md          # plain Markdown note
├── Entropy.md
├── books/jaynes-1957.pdf      # primary sources live beside your notes
├── lectures/week-01.mp3       # audio & video recordings
├── decks/physics.md           # flashcard deck in Markdown
└── .numen/                    # derived OCR, transcripts & vault metadata
```

```markdown
---
title: Thermodynamics
links:
  - to: "[[Entropy]]"
    role: child
  - to: "[[Linear algebra]]"
    role: parent
    type: requires
---

# Thermodynamics

The study of energy and its transformations. See also [[Entropy]].
```

## Download

| Platform                          | Download                                                                                                                                                                                                                                                                                                                                                                                                                                                         |
| :-------------------------------- | :--------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| **macOS** (Apple Silicon & Intel) | [.dmg](https://github.com/jiva-studio/numen/releases/latest/download/numen-macos.dmg)                                                                                                                                                                                                                                                                                                                                                                            |
| **Windows** (x64)                 | [Installer (.exe)](https://github.com/jiva-studio/numen/releases/latest/download/numen-windows-setup.exe) · [Portable (.zip)](https://github.com/jiva-studio/numen/releases/latest/download/numen-windows-amd64.zip)                                                                                                                                                                                                                                              |
| **Linux** (x64)                   | [.deb](https://github.com/jiva-studio/numen/releases/latest/download/numen-linux-amd64.deb) · [.rpm](https://github.com/jiva-studio/numen/releases/latest/download/numen-linux-amd64.rpm) · [Flatpak](https://github.com/jiva-studio/numen/releases/latest/download/numen-linux-amd64.flatpak) · [Snap](https://github.com/jiva-studio/numen/releases/latest/download/numen-linux-amd64.snap) · [.tar.gz](https://github.com/jiva-studio/numen/releases/latest/download/numen-linux-amd64.tar.gz) |

<details>
<summary><b>Package managers (Arch AUR & Nix / NixOS)</b></summary>

```sh
# Arch Linux (AUR)
paru -S numen-bin   # or: yay -S numen-bin

# Nix / NixOS
nix run tarball+https://dl.numen.md/latest/numen-nix.tar.gz
```

See the [Installation Guide](https://docs.numen.md/install/) for Flatpak/Snap permissions, NixOS config, and data paths.

</details>

## Community

- [User Manual](https://docs.numen.md) — setting up a vault, linking, cards, and review.
- [Forum](https://forum.numen.md) — workflows, questions, and feature requests.
- [Issues](https://github.com/jiva-studio/numen/issues) — bug reports.
- [Security Policy](SECURITY.md) — responsible vulnerability disclosure.

## License

Numen is free software under the [GNU AGPL v3.0](LICENSE).
