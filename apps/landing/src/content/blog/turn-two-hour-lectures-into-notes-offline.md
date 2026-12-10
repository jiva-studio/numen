---
title: "Turning Two-Hour Lectures and Interviews Into Notes Offline"
description: "Transcribe long recordings locally, get transcripts with clickable timestamps without cloud meeting bots, and write notes that link back to the recording."
publishedAt: 2026-12-08
author: "Aleksei Leontev"
tags:
  - workflow
  - audio
  - transcription
  - privacy
draft: false
---

Open a recording in Numen and click **Transcribe**. Click a timestamp to hear the original line.

The recording, its timestamped transcript, and the Markdown notes you write from it stay together in one local vault, and transcription runs on your own machine. Here is the workflow step by step.

## Step 1: Put the recording in your vault and transcribe it

A vault is a normal folder on your disk. Put an `.mp3`, `.wav`, or `.flac` recording into whatever folder matches your course, client, or research project. Nothing is uploaded, no account is required, and there are no monthly minute caps.

When you open a recording that has no transcript yet, the player appears at the top of the tab with a **Transcribe** button where the transcript will be. Clicking it runs speech recognition on your own hardware. Turn on **Transcribe automatically** in the plugin settings and every recording without a transcript is transcribed in the background.

On an Apple M4, Numen transcribed 30 minutes of an English talk in under a minute. Linux and Windows laptops run it on the CPU, without a dedicated graphics card, more slowly; see the [benchmarks](/blog/offline-transcription-parakeet-vs-whisper).

![Audio player with a clickable timestamped transcript highlighted in sync in Numen](../../assets/window-audio-light.webp)

Transcript lines appear while the model works through the recording, so you can start reading before the run is finished. For a folder of lectures, click **Transcribe** on each one or turn on the automatic setting; runs go one at a time in the background while you read or write in another tab.

## Step 2: Read, search, and edit alongside the audio

Once the text is ready, the player stays at the top of the tab, and the full transcript is below it with timestamps in the left column.

Clicking the time beside any line plays the recording from there. As the audio plays, the spoken line is highlighted. To read along, keep the **Follow** button on and the transcript scrolls with the audio; to skim ahead while listening to an earlier answer, turn **Follow** off and read at your own pace.

Numen indexes transcripts alongside your Markdown notes, books, and PDFs. Searching your vault for a phrase a lecturer used in week three, or a specific objection from a customer call, returns matches from the transcripts of recordings you already have. Clicking a search result opens the recording at the second those words were spoken rather than at `00:00`.

Automatic transcription is rarely 100 percent accurate on domain jargon, acronyms, or unfamiliar names. The transcript is editable in the tab: click into a line and correct a misspelled name or technical term. Changes save automatically with the recording, and if you later move or rename the audio file, the transcript stays attached to it. For rougher recordings, run **Proofread text**, which fixes misheard names, homophones, missing punctuation, and sentence breaks, saves the result as a new version next to the raw transcript, and leaves the original untouched. Proofreading uses a language model, so it needs a model connection; point it at a local model to keep this step offline too.

## Step 3: Write Markdown notes that link back to the audio

A raw two-hour transcript is an archive, not a finished note. Students need a concise study sheet of definitions and arguments. Researchers need themes grouped across several interviews. Product managers need a short decision log with customer evidence attached.

You can write the note by hand or with the built-in agent. The agent can run on a local model, so a confidential interview stays on your laptop at this step too.

Open the note you are writing and ask the agent to show, as a diff, an outline of the lecture's main claims, the action items from an interview, or every passage where a participant discussed onboarding. It prepares the diff without writing the file; tell it to apply the change once it looks right. The agent is told to link each passage it quotes to the place in the transcript it came from; see [checking AI research answers against your sources](/blog/verify-ai-research-citations).

Clicking a quote link opens the recording at that moment, so you can hear the speaker's tone and confirm whether a remark was tentative or emphatic.

The resulting note is an ordinary `.md` file in your local folder. You can sync it with your preferred folder tool, back it up with your existing setup, or open it in any text editor. The quote links are `numen:` links, which open the recording only inside Numen; in another editor they are plain text.

## Limitations

The default local transcription model (Parakeet v3) covers 25 European languages with automatic language detection. If your lectures, podcasts, or interviews are in Chinese, Japanese, Korean, Arabic, or Indic languages, a Whisper-based transcription tool is the better choice today.

Offline speech recognition needs a one-time download of about 670 MB for the speech model. Once the model is on your laptop, transcription runs without network access.

Numen works with recordings you put into your vault; it does not join Zoom or Teams calls as a participant. If your team relies on bots that join live calls and push summaries into a shared cloud CRM, a cloud meeting tool is built for that workflow.

## Getting started

[Download Numen](/#get) to try offline transcription on macOS, Linux, or Windows. For the speech-recognition benchmarks behind this workflow and why we chose Parakeet TDT over Whisper, [read our comparison of Parakeet TDT and Whisper](/blog/offline-transcription-parakeet-vs-whisper).
