---
title: Code signing policy
updated: 14 December 2026
---

Free code signing provided by [SignPath.io](https://about.signpath.io), certificate by [SignPath Foundation](https://signpath.org).

## 1. What is signed

**1.1** The Windows build of Numen: the installer `numen-windows-setup.exe`, the programs `numen.exe` and `numen-flashcards.exe`, and the programs of the plugins that come with Numen.

**1.2** Every signed file is built from the source code in the [Numen repository](https://github.com/jiva-studio/numen) by its release workflow on GitHub Actions, and is published on the [releases page](https://github.com/jiva-studio/numen/releases). A file built anywhere else is not signed.

**1.3** The installer contains the WebView2 installer of Microsoft, signed by Microsoft. Programs that Numen downloads later, such as ONNX Runtime, FFmpeg and yt-dlp, are not built by us and are not signed by us.

## 2. Team roles

**2.1** Committers and reviewers: the [members of the jiva-studio organization](https://github.com/orgs/jiva-studio/people) on GitHub. A committer reviews every pull request from someone outside the team before it is merged.

**2.2** Approvers: the [owners of the jiva-studio organization](https://github.com/orgs/jiva-studio/people?query=role%3Aowner). An approver approves each signing request.

## 3. Privacy

**3.1** Numen has no account and no telemetry, and it sends nothing you write to us. The [Privacy Policy](/privacy) applies.

**3.2** Without being asked, Numen makes these requests. Each is a download; it sends no data about you or your notes, only what every web request carries, such as your IP address.

| Request                                                                                                         | When                                             | To                                                                        | How to turn it off                                                                             |
| --------------------------------------------------------------------------------------------------------------- | ------------------------------------------------ | ------------------------------------------------------------------------- | ---------------------------------------------------------------------------------------------- |
| The release feed, to show that a newer version exists                                                           | every 4 hours, set in the Update Notifier plugin | `dl.numen.md`, served by Bunny.net                                        | disable the Update Notifier plugin                                                             |
| The plugin registry, to stop plugin versions withdrawn for security reasons                                     | when a window opens, at most once an hour        | `dl.numen.md`, served by Bunny.net                                        | not in the settings; the environment variable `NUMEN_PLUGIN_REGISTRY_URL` sets another address |
| A model or the ONNX Runtime, the first time a plugin needs one, such as semantic search when a vault is indexed | once per file                                    | `huggingface.co`, `github.com`, and `dl.photoprism.app` when GitHub fails | disable the plugin: Vector Embeddings, Local Reranking, Audio Transcription or Document OCR    |

**3.3** Everything else is sent only when you ask for it: a connection to an AI service that you set up, [Numen Sync](/sync/privacy) once you choose it, a plugin you install, and a video address you import.
