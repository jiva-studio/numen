# Audio Transcription

Turns your WAV, MP3, FLAC and M4A recordings into interactive, time-stamped transcripts right on your computer.

<!-- more -->

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="screenshots/transcript-dark.webp">
  <img alt="A lecture open in the window, its transcript with a time against each paragraph" src="screenshots/transcript-light.webp">
</picture>

## What You Can Do

- **Transcribe lectures, interviews, and voice notes**: Click **Transcribe** inside the Media Viewer or right-click a WAV, MP3, FLAC or M4A file in the sidebar to generate a full transcript offline.
- **Read along as you listen**: Each line of the transcript is linked to its timestamp—click any line to jump the recording to that moment, and search your recordings just like text notes.
- **Ask the agent to transcribe a recording**: The agent in the chat panel can start the transcription of a recording with the tool `transcript_create` and read the transcript as it is written.

## Settings

- **Connections**: The services that transcribe recordings, tried in order. With none chosen, the plugin uses **Local Parakeet**, the model below on this computer.
- **Model**:
  - **Parakeet TDT 0.6B v3** _(default)_: Supports 25 European languages and detects the spoken language automatically.
  - **Parakeet TDT 0.6B v2**: Optimized specifically for English recordings.
