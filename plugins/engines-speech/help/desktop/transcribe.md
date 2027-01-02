# Transcribe a recording on this device

Set **Speech recognition** in the settings to **On this device**, and **Dictation language** to the language of the recording. Then right-click a WAV, MP3, FLAC or M4A file in the file tree and choose **Transcribe**. The agent uses the tool `transcript_create`.

Each line of the transcript has its time in the recording. Search finds it like the text of a note.

## Settings of Speech Recognition

- **Transcribe automatically** (off by default): transcribes every recording without a transcript, while **Speech recognition** is **On this device**.

## Limits

- The model of the language is downloaded when first needed, about 40 MB.
- Not every language has a model.
- OGG, WebM and video files are not transcribed.
- A transcription continues from where it stopped after the application is closed.
