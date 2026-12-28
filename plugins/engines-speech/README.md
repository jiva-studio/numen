# Speech Recognition

Recognizes speech on your device: what you dictate, and your WAV, MP3, FLAC and M4A recordings. The sound never leaves the device.

<!-- more -->

## What You Can Do

- **Dictate**: The text appears while you speak.
- **Transcribe a recording**: Right-click a recording in the sidebar and choose **Transcribe**. Each line of the transcript has its time in the recording, and the search finds it like the text of a note.
- **Ask the agent to transcribe a recording**: The agent in the chat panel can do it with the tool `transcript_create`.

The plugin runs while **Speech recognition** in the settings is set to **On this device**, and recognizes the language chosen as **Dictation language**.

## Models

The models are those of [TinyASR](https://github.com/dkaraush/tinyasr). The model of your language, about 40 MB, is downloaded when it is first needed. Until it is there, and for a language that has no model, the next speech recognition service you have set up is used.

A transcription goes on from where it stopped when the application is closed in the middle of it. It waits while you dictate.

## Settings

- **Transcribe automatically** _(off by default)_: Transcribes every recording that has no transcript, while **Speech recognition** is set to **On this device**.

## Development

The recognizer is a Rust library with a C interface in `native/`, over the TinyASR commit in `native/tinyasr.pin` with the patches in `native/patches/`. The backend is Go without cgo and loads the library from `library/<os>_<arch>/`. An Android application links the static library in, with the build tag `numen_speech_static`.

| Command                                                | What it does                                                              |
| ------------------------------------------------------ | ------------------------------------------------------------------------- |
| `native/build.sh linux_amd64`                          | Builds the library for a target, named as Go names it                     |
| `native/fetch-models.sh`                               | Downloads the models the tests read                                       |
| `cargo test --release --locked -- --include-ignored`   | Tests the library, in `native/`                                           |
| `make test`                                            | Tests the plugin; without the library its own tests are skipped           |
| `node scripts/update-models.mjs <folder>`              | Writes the models of the pinned commit into `manifest.json`               |

The library is under the GNU General Public License, version 3. Each build puts the license and a link to the source beside it.
