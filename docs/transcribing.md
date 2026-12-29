# How a recording is transcribed

What a model writes down from a recording, where it is kept, and how a search finds the second it was said. Transcription is the plugin `engines-transcription`: it gives each transcript to the core as a text version of kind `transcript`, which is what the window shows and the index splits into chunks. The core keeps the text in `.numen/texts/`.

The recording itself is never moved, copied or renamed. It is played from where it is stored, from the address the core's `MediaService` returns to the player.

## Asking for a transcript

A recording is transcribed when a person asks: **Transcribe** on the recording's menu or in the palette, the button where the transcript would be shown, or `numen app:file.createText <vault> <file>`. All of them run the plugin's handler of the shared command `app:file.createText`, which the manifest declares over WAV, MP3, FLAC and M4A files, the formats its decoder reads, and which waits until the transcript is written. The plugin runs on its own only with its setting `transcribeAutomatically`: it declares the activation events `onFilesChanged:audio/vnd.wave`, `onFilesChanged:audio/mpeg`, `onFilesChanged:audio/flac` and `onFilesChanged:audio/mp4`, and on each `onFilesChanged:<vault id>` event, and over the shown vault when it starts with the setting on and when the setting is turned on, it reads the file change feed of the vault from the cursor the plugin keeps and transcribes the recordings added or changed since that have no valid transcript, as work nobody requested, which waits behind a person's request. On the first run, and when the feed resets, it reads every recording of the feed. A recording moved or renamed keeps its transcript, which the core moves with it, and is not transcribed again. A transcription that had not ended when the plugin stopped starts again on its next run. A recording that changes while it is transcribed is transcribed again when that run ends. A recording whose transcription failed is not transcribed automatically again while its bytes are the same: the plugin keeps the reason in `<hash>.state.json` of its folder, and asking for the transcript removes it and tries again from where the failed run stopped. A transcript removed with Delete text is made again only when the recording changes or is asked for. An update of the application starts no transcription by itself: a recording whose transcript an earlier version kept in the folder of a plugin is transcribed again when a person asks for it. **Delete text** (`app:version.delete`) is a command of the application: it lists every text version of the file, and the core deletes the one picked, its record and its file.

The run waits in the core's shared queue as a person's request, after any other work using the models and before work nobody requested, and is shown in the list of background tasks of the title bar as a task with the seconds transcribed out of the recording's total seconds. A run that cannot open the recording stays in that list with the reason.

## Speech recognition on this device

The plugin `engines-speech` recognizes speech with TinyASR on the computer and on the phone. It serves both dictation and the shared command `app:file.createText`, and is the one used first while **Speech recognition** is set to **On this device**, the default. It recognizes the language set as **Dictation language**, with a model of about 40 MB that is downloaded when it is first needed; until the model is there, and for a language it has no model for, the next plugin that recognizes speech is used.

It keeps one transcript for each recording and language. A transcription goes on from its last stored part when the plugin starts again, and pauses while a person dictates.

## Where a transcript is kept

Every text version of a file, whichever plugin made it, is one compressed file in `.numen/texts/`. Its first line describes the version: the path, the size and the hash of the file it was made from, the plugin, the kind and the times. The segments follow. A recording is matched to its texts by the hash of its bytes, so one that is renamed or moved keeps its transcript, and two copies of one recording share it. A recording renamed while it is transcribed gets the transcript at its new path.

A text stays while the vault has its file, on this device or in the list of files that are not downloaded. When no file of the vault has the content any more, the text is kept for a day and then deleted, and a file that turns up with that content has the text again. While a plugin that lists files of other devices is installed, as Numen Sync is, no text is deleted this way: the list can be old, and another device can still have the file. **Delete data** in the settings deletes the texts.

Numen Sync carries these files where **Texts of files** is on, so a device with no plugin that reads books or recordings finds and shows their texts. The transcript of a run that has not ended stays on its device.

While a run goes, the plugin keeps `<hash>.state.json` in its own folder `.numen/md.numen.engines.transcription/`: how far the run got, how many segments that is, and why the last run failed.

A recording asked for again whose transcript is complete is not transcribed again.

## What a transcript holds

The common format of every text version: JSON Lines, one segment to a line, `{"text", "heading"?, "selector"?}`. A cue is one segment, its selector the span of the recording in seconds (`t`, as in W3C Media Fragments):

```
{"text":"The first thing to say about heat is that it moves.\n","selector":{"t":[1.5,4.2]}}
{"text":"It moves one way, and that is the whole of the second law.\n","selector":{"t":[4.2,9.1]}}
```

The version's text is the cues' words, one to a line. A search hit in a recording includes the selector of its segment, and the player seeks to the second the words were said.

## A run

Speech segments are detected first, and the model receives one segment at a time. After each batch the plugin gives its cues to the core, which adds them to the partial transcript, and `<hash>.state.json` records how many milliseconds have been reached and how many segments the transcript has. A batch the state does not count is replaced: the next run keeps the segments the state counts and repeats that batch.

The version is stored after every batch, so the core splits the transcript into chunks again and a search finds what has been transcribed while the rest of the recording is still being processed. Work waiting for the queue runs between two batches. When the recording ends, the plugin marks the transcript whole and deletes the state.

## An edit

The transcript under the player is edited in place. The player saves the edit through the plugin SDK, and the core writes it as a new version made from the version shown; it is the one shown from then on. Each save is a new version. Deleting the edit from the recording's menu restores the version it was made from.

## Deleting a transcript

**Delete the text Audio Transcription made** on the recording's menu removes the version's file and its record, and the recording is in the state it had before it was transcribed. A transcript stays shown and searchable while the plugin is disabled.

## Running without models

`numen -debug-mock-ml` of a debug build, with the plugin built with `-tags numen_debug`, transcribes every recording with a mock model, for automated runs.
