# Transcribe with Parakeet

Right-click a WAV, MP3, FLAC or M4A file in the file tree and choose **Transcribe**, or click **Transcribe** in the Media Viewer of a recording without a transcript. When several models or plugins can do it, choose one from the menu. The agent uses the tool `transcript_create`.

Transcription takes about as long as the recording. The transcript has timestamps, is searchable, and can be read while it is written.

## Settings of Audio Transcription

- **Model**: **Parakeet TDT 0.6B v3** (default, 25 European languages, detects the language, 670 MB) or **Parakeet TDT 0.6B v2** (English only, 660 MB).
- **Transcribe automatically** (off by default): every recording in the vault without a transcript.

## Limits

- The model is downloaded before the first use.
- Languages outside the list of the model are not recognized.
- OGG, WebM and video files are not transcribed.
- An interrupted transcription continues when run again.
