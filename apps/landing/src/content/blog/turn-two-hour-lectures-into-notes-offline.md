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

Sitting down with a two-hour recorded lecture, user interview, or client briefing usually leads to the same wasted afternoon. You know there are three useful quotes buried somewhere between minute forty and the final Q&A, so you open a media player, drag the scrubber back and forth, pause, type a half-remembered sentence into a note, and rewind ten seconds to check a name.

Cloud meeting bots like Otter and Fireflies solve the scrubbing problem by uploading the audio to their servers, which rules them out for confidential work. If you are recording a call under NDA, documenting a clinical or legal consultation, conducting confidential journalism interviews, or working with unpublished academic research, sending raw audio to a third-party cloud is a non-starter. Even when policy allows it, a visible bot joining a sensitive conversation changes how people speak.

Standalone offline transcribers keep the audio on your machine, yet they leave you with a second problem. Most of them export a wall of plain text into a `.txt` or `.md` file. The moment you copy a few paragraphs into your notes app, the text is severed from the original recording. Two weeks later, when a quote reads awkwardly or a technical term looks slightly off, you cannot tell whether the speaker misspoke or the speech model misheard them without hunting through the MP3 by hand.

A better workflow keeps the audio file, its timestamped transcript, and your distilled Markdown notes connected inside one local vault. Here is how that works in Numen, completely offline.

## Step 1: Drop the recording into your vault and transcribe locally

Everything starts in a normal folder on your hard drive. Drop an `.mp3`, `.wav`, or `.flac` recording into whatever folder matches your course, client, or research project. Nothing is uploaded, no account is required, and there are no monthly minute caps.

When you open an untranscribed recording in Numen, the player appears at the top of the tab with a **Transcribe** button in place of the transcript. Clicking it runs local speech recognition on your own hardware. Turn on **Transcribe automatically** in the plugin settings and every recording without a transcript is transcribed in the background. On an Apple M4 laptop, half an hour of speech is transcribed in under a minute, so a two-hour lecture takes about three and a half minutes. Linux and Windows laptops run it on the CPU too, without a dedicated graphics card, more slowly; see the [benchmarks](/blog/offline-transcription-parakeet-vs-whisper).

![Audio player with a clickable timestamped transcript highlighted in sync in Numen](../../assets/window-audio-light.webp)

Transcript lines stream onto the screen while the model works through the recording, so you can start reading before the file is finished. If you have a large folder of backlogged lectures, click **Transcribe** on each one or turn on the automatic setting; runs go one at a time in the background while you read or write in another tab.

## Step 2: Read, search, and edit alongside the audio

Once the text is ready, the player stays pinned at the top of the tab, and the full transcript sits below it with timestamps in the left column.

Clicking the time beside any line plays the recording from there. As the audio plays, the spoken line highlights in sync. To read along, keep the **Follow** button on and the transcript scrolls with the audio; to skim ahead to the Q&A while listening to an earlier answer, turn **Follow** off and read at your own pace.

The bigger payoff shows up a month later when you are looking for something you barely remember. Numen indexes transcripts alongside your written Markdown notes, books, and PDFs. Searching your vault for a phrase a lecturer mentioned in week three, or a specific objection from a customer discovery call, returns matches directly from the spoken audio. Clicking a search result opens the recording at the second those words were spoken rather than dropping you at `00:00`.

Automatic transcription is rarely 100 percent accurate on domain jargon, acronyms, or unfamiliar names. Because the transcript is editable right in the tab, you can click into a line and correct a misspelled name or technical term on the spot. Changes save automatically with the recording, and if you later reorganize your folders or rename the audio file, the transcript stays attached to it. For rougher recordings, you can also run **Proofread text**, which fixes misheard names, homophones, and missing punctuation and sentence breaks, saves the result beside the raw transcript, and leaves the original untouched. Proofreading uses a language model, so it needs a model connection; point it at a local model to keep this step offline too.

## Step 3: Distill structured Markdown notes with verifiable audio links

A raw two-hour transcript is an archive, not a finished note. Students need a concise study sheet of definitions and arguments. Researchers need themes grouped across multiple interviews. Product managers need a short decision log with customer evidence attached.

In Numen, you can synthesize the transcript into a clean Markdown note either by hand or with the built-in agent. The agent can run on a local model, so a confidential interview never leaves your laptop even at this step.

Ask the agent to outline the lecture's main claims, extract action items from a stakeholder interview, or pull every passage where a participant discussed onboarding friction. The agent is told to link each passage it quotes to the place in the transcript it came from, so you can check any line with one click.

When you review your notes before an exam, draft a reported story, or share a product brief with your team, each linked quote points back to its source. Clicking the link opens the recording at that moment, so you can hear the speaker's tone and confirm whether a remark was tentative or emphatic.

Because the resulting note is an ordinary `.md` file sitting in your local folder, it stays portable. You can sync it with your preferred folder tool, back it up with your existing setup, or open it in any text editor years from now. The quote links are `numen:` links, which open the recording only inside Numen; in another editor they are plain text.

## Limitations to know upfront

This workflow is built for local files and private vaults, and it comes with clear trade-offs worth knowing before you switch.

The default local transcription model (Parakeet v3) covers 25 European languages with automatic language detection. If your lectures, podcasts, or interviews are in Chinese, Japanese, Korean, Arabic, or Indic languages, a Whisper-based transcription tool is still the better choice today.

Running speech recognition offline also requires a one-time download of roughly 670 MB for the speech model. Once that model is saved on your laptop, transcription runs with zero network access, including on flights or in completely offline environments.

Finally, Numen works with recordings you put into your vault rather than joining Zoom or Teams calls as a remote participant. If your team relies on automated calendar bots that join live calls and push summaries straight into a shared cloud CRM, a dedicated cloud meeting tool is built for that workflow.

## Getting started

If your work revolves around long recordings that you would rather keep on your own machine, you do not need a fragile chain of external transcribers, timestamp plugins, and copy-pasted text files. Drop a lecture or interview into a local folder, transcribe it once on your laptop, and keep your structured notes linked straight back to the spoken word.

You can [Download Numen](/#get) to try the offline transcription workflow on macOS, Linux, or Windows. If you are curious about the speech-recognition benchmarks behind this pipeline and why we chose Parakeet TDT over Whisper on everyday laptops, [read our technical comparison of Parakeet TDT vs Whisper](/blog/offline-transcription-parakeet-vs-whisper).
