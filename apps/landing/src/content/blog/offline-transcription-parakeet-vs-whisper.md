---
title: "Offline Lecture Transcription on a Laptop: Parakeet TDT vs. Whisper"
description: "Parakeet TDT 0.6B v3 against Whisper small and large-v3-turbo on a Ryzen 7 6800U and an Apple M4: speed, accuracy, VAD padding costs, and CoreML failures."
publishedAt: 2026-12-03
author: "Aleksei Leontev"
tags:
  - audio
  - local-ai
  - benchmarks
  - onnx
draft: false
---

If you keep lecture recordings, interviews, or seminar audio next to your Markdown notes, you run into the same bottleneck quickly: audio is opaque to search. You remember that a speaker explained a particular proof or named a paper forty minutes into a recording, and the only way to find it is scrubbing through a waveform.

Uploading private lectures or research interviews to a cloud transcription API is often out of the question. Running speech recognition locally on a laptop sounds solved until you actually try to process a folder of ten one-hour recordings.

Whisper is the default starting point for local transcription, and on a laptop CPU it hits a few recurring friction points. The accurate checkpoints run close to real-time or slower without a GPU, turning a folder of lectures into an all-afternoon job with the fan pinned at maximum. When a speaker pauses to write on a board or a room goes quiet, Whisper's 30-second input window tends to hallucinate phantom phrases like "Thank you for watching" or loop a sentence until speech resumes, a behavior reported for years in the Whisper project's own discussions. And while macOS has polished Whisper apps, Linux and Windows users often end up wiring a CLI transcriber, a file-renaming script, and a separate timestamp player together.

We wanted offline transcription that runs on Linux, Windows, and macOS without a discrete GPU, finishes well ahead of real-time, and produces clickable timestamps. Before picking a model, we measured NVIDIA's `parakeet-tdt-0.6b-v3` (quantized to INT8 in ONNX) against Whisper `tiny`, `small`, and `large-v3-turbo` across both `ggml` and ONNX Runtime.

## The CPU benchmark on Linux

We ran the main comparison on a Linux laptop with an AMD Ryzen 7 6800U, capped at 8 threads for inference. Speed is reported as real-time factor (RTF): wall-clock time divided by audio duration. An RTF of `0.10` means ten minutes of speech finishes in one minute; anything close to `1.0` means transcription takes as long as the recording itself.

| Model and runtime | Russian RTF | English RTF | Peak RSS |
| --- | ---: | ---: | ---: |
| `parakeet-tdt-0.6b-v3` INT8 (ONNX) | 0.08–0.15 | 0.08–0.11 | 1.2 GB |
| `whisper tiny` (ggml) | 0.08 | 0.06 | 0.3 GB |
| `whisper small` (ggml) | 0.33 | 0.22 | 0.9 GB |
| `whisper small` INT8 (ONNX) | 0.39 | 0.26 | 1.4 GB |
| `whisper large-v3-turbo` INT8 (ONNX) | 0.41 | 0.39 | 2.2 GB |
| `whisper large-v3-turbo` (ggml) | 0.92 | 0.84 | 1.9 GB |

<figure>
<svg viewBox="0 0 680 236" role="img" aria-label="Horizontal bar chart comparing transcription speed in real-time factor (lower is faster) on Russian speech on a Ryzen 7 6800U: Parakeet TDT v3 0.08 to 0.15, Whisper small 0.33, Whisper turbo INT8 0.41, and Whisper turbo fp16 0.92, compared against a 1.0 real-time threshold. Parakeet on an Apple M4, 30 minutes of English speech: 0.03.">
<text x="4" y="20" font-size="12.5" font-weight="700" fill="var(--ink)">Transcription speed (RTF, lower is faster)</text>
<text x="672" y="20" text-anchor="end" font-size="10.5" font-weight="700" font-family="var(--font-mono)" fill="var(--muted)">RTF</text>
<line x1="196" y1="50" x2="196" y2="204" stroke="var(--border)" stroke-width="1" />
<line x1="287" y1="50" x2="287" y2="204" stroke="var(--border)" stroke-width="1" stroke-dasharray="2 3" />
<line x1="378" y1="50" x2="378" y2="204" stroke="var(--border)" stroke-width="1" stroke-dasharray="2 3" />
<line x1="469" y1="50" x2="469" y2="204" stroke="var(--border)" stroke-width="1" stroke-dasharray="2 3" />
<line x1="560" y1="46" x2="560" y2="204" stroke="var(--muted)" stroke-width="1.25" stroke-dasharray="4 3" />
<text x="560" y="39" text-anchor="middle" font-size="10.5" font-family="var(--font-mono)" fill="var(--muted)">1.0 (real-time)</text>
<text x="186" y="69" text-anchor="end" font-size="11.5" font-weight="600" fill="var(--ink)">Parakeet TDT v3 (Ryzen 7)</text>
<rect x="196" y="56" width="54.6" height="18" rx="3" fill="var(--rust)" opacity="0.4" />
<rect x="196" y="56" width="29.1" height="18" rx="3" fill="var(--rust)" />
<text x="672" y="69" text-anchor="end" font-size="11.5" font-weight="700" font-family="var(--font-mono)" fill="var(--rust)">0.08–0.15</text>
<text x="186" y="97" text-anchor="end" font-size="11.5" fill="var(--muted)">Whisper small (ggml)</text>
<rect x="196" y="84" width="120.1" height="18" rx="3" fill="var(--border-strong)" />
<text x="672" y="97" text-anchor="end" font-size="11.5" font-family="var(--font-mono)" fill="var(--muted)">0.33</text>
<text x="186" y="125" text-anchor="end" font-size="11.5" fill="var(--muted)">Whisper turbo INT8 (ONNX)</text>
<rect x="196" y="112" width="149.2" height="18" rx="3" fill="var(--border-strong)" />
<text x="672" y="125" text-anchor="end" font-size="11.5" font-family="var(--font-mono)" fill="var(--muted)">0.41</text>
<text x="186" y="153" text-anchor="end" font-size="11.5" fill="var(--muted)">Whisper turbo fp16 (ggml)</text>
<rect x="196" y="140" width="334.9" height="18" rx="3" fill="var(--border-strong)" />
<text x="672" y="153" text-anchor="end" font-size="11.5" font-family="var(--font-mono)" fill="var(--muted)">0.92</text>
<line x1="4" y1="167" x2="674" y2="167" stroke="var(--border)" stroke-width="1" stroke-dasharray="2 3" />
<text x="186" y="189" text-anchor="end" font-size="11.5" fill="var(--muted)">Parakeet (Apple M4)</text>
<rect x="196" y="176" width="10.6" height="18" rx="3" fill="var(--border-strong)" />
<text x="672" y="189" text-anchor="end" font-size="11.5" font-family="var(--font-mono)" fill="var(--muted)">0.03</text>
<line x1="196" y1="204" x2="560" y2="204" stroke="var(--border)" stroke-width="1" />
<text x="196" y="222" text-anchor="middle" font-size="10.5" font-family="var(--font-mono)" fill="var(--muted)">0.0</text>
<text x="287" y="222" text-anchor="middle" font-size="10.5" font-family="var(--font-mono)" fill="var(--muted)">0.25</text>
<text x="378" y="222" text-anchor="middle" font-size="10.5" font-family="var(--font-mono)" fill="var(--muted)">0.50</text>
<text x="469" y="222" text-anchor="middle" font-size="10.5" font-family="var(--font-mono)" fill="var(--muted)">0.75</text>
<text x="560" y="222" text-anchor="middle" font-size="10.5" font-family="var(--font-mono)" fill="var(--muted)">1.0</text>
</svg>
<figcaption>Top four rows: real-time factor (wall-clock time divided by audio duration) on Russian speech on a Ryzen 7 6800U (8 threads); Parakeet's 0.08–0.15 range is shaded. Bottom row: Parakeet on an Apple M4, 30 minutes of English speech.</figcaption>
</figure>

Speed alone would point to `whisper tiny`, which struggles with technical vocabulary and non-English speech. To check accuracy, we measured word error rate (WER) against 60 utterances per language from Google's FLEURS dataset, lowercased with punctuation stripped.

| Model | Russian WER | English WER |
| --- | ---: | ---: |
| `parakeet-tdt-0.6b-v3` INT8 | 7.1% | 8.6% |
| `whisper large-v3-turbo` (ggml) | 4.6% | 9.2% |
| `whisper small` (ggml) | 10.3% | 19.7% |

Parakeet runs two to four times faster than `whisper small` (ggml) while cutting its English error rate by more than half and beating it on Russian. Against the INT8 ONNX build of `whisper large-v3-turbo`, it takes a fifth to a third of the time and about half the memory (1.2 GB versus 2.2 GB). We measured WER only for the ggml build of turbo, not the INT8 one: against that build, Parakeet gives up two and a half percentage points on Russian (7.1% versus 4.6%) and is slightly better on English (8.6% versus 9.2%). Thirty minutes of Russian speech takes two and a half to four and a half minutes on the Ryzen 7 6800U.

## What the headline table does not show

### Quantization can make a model slower

For `whisper large-v3-turbo`, quantization is what makes CPU inference tolerable: running the fp16 weights in `ggml` took `0.92` RTF on Russian, while the INT8 ONNX build dropped that to `0.41`.

The same rule did not hold for smaller checkpoints. Quantizing `whisper small` in `ggml` to `q5_1` made it nearly twice as slow as the unquantized build on a separate Russian test clip, moving RTF from `0.38` up to `0.73` (a separate measurement from the `0.33` in the table above). Dequantization overhead likely outweighed the memory bandwidth savings at that model size on this CPU; we did not profile it. Each quantized build has to be measured on the target runtime; fewer bits do not guarantee lower latency.

### Whisper's 30-second window after VAD splitting

Real recordings are not clean studio monologues. Lectures contain long pauses, coughs, and stretches of silence. The standard defense against Whisper's silence hallucinations is to run a lightweight voice activity detector (such as Silero VAD) first, slice out the silent stretches, and feed only speech segments to the recognizer.

That fix carries a hidden tax on Whisper. Whisper's audio encoder expects a fixed 30-second mel spectrogram window. When a VAD segmenter hands it an 8-second sentence, the encoder still pads that clip with 22 seconds of zeros and runs full attention across all 30 seconds.

<figure>
<svg viewBox="0 0 680 155" role="img" aria-label="Timeline comparing encoder work for an 8-second speech segment after Silero VAD. Whisper pads 8 seconds of speech with 22 seconds of zeros for 30 seconds encoded; Parakeet TDT encodes only the 8 seconds of speech.">
<defs>
<pattern id="vad-pad-hatch" width="8" height="8" patternUnits="userSpaceOnUse" patternTransform="rotate(45)">
<line x1="0" y1="0" x2="0" y2="8" stroke="var(--border-strong)" stroke-width="1.5" opacity="0.4" />
</pattern>
</defs>
<text x="4" y="20" font-size="12.5" font-weight="700" fill="var(--ink)">Encoder work for an 8-second speech segment after Silero VAD</text>
<line x1="196" y1="34" x2="196" y2="124" stroke="var(--border)" stroke-width="1" />
<line x1="321" y1="34" x2="321" y2="124" stroke="var(--border)" stroke-width="1" stroke-dasharray="2 3" />
<line x1="446" y1="34" x2="446" y2="124" stroke="var(--border)" stroke-width="1" stroke-dasharray="2 3" />
<line x1="571" y1="34" x2="571" y2="124" stroke="var(--border)" stroke-width="1" stroke-dasharray="2 3" />
<text x="186" y="57" text-anchor="end" font-size="11.5" fill="var(--muted)">Whisper (30 s fixed window)</text>
<rect x="196" y="38" width="100" height="30" rx="3" fill="var(--rust)" />
<text x="246" y="57" text-anchor="middle" font-size="11" font-weight="700" fill="var(--paper)">8 s speech</text>
<rect x="296" y="38" width="275" height="30" rx="3" fill="var(--chip)" stroke="var(--border-strong)" stroke-width="1" />
<rect x="296" y="38" width="275" height="30" rx="3" fill="url(#vad-pad-hatch)" />
<rect x="372" y="45" width="123" height="16" rx="2" fill="var(--chip)" />
<text x="433.5" y="57" text-anchor="middle" font-size="11" font-weight="600" fill="var(--muted)">22 s zero padding</text>
<text x="674" y="57" text-anchor="end" font-size="11.5" font-family="var(--font-mono)" fill="var(--muted)">30 s encoded</text>
<text x="186" y="103" text-anchor="end" font-size="11.5" font-weight="600" fill="var(--ink)">Parakeet TDT (proportional)</text>
<rect x="196" y="84" width="100" height="30" rx="3" fill="var(--rust)" />
<text x="246" y="103" text-anchor="middle" font-size="11" font-weight="700" fill="var(--paper)">8 s speech</text>
<text x="674" y="103" text-anchor="end" font-size="11.5" font-weight="700" font-family="var(--font-mono)" fill="var(--rust)">8 s encoded</text>
<line x1="196" y1="124" x2="571" y2="124" stroke="var(--border)" stroke-width="1" />
<text x="196" y="142" text-anchor="middle" font-size="10.5" font-family="var(--font-mono)" fill="var(--muted)">0 s</text>
<text x="321" y="142" text-anchor="middle" font-size="10.5" font-family="var(--font-mono)" fill="var(--muted)">10 s</text>
<text x="446" y="142" text-anchor="middle" font-size="10.5" font-family="var(--font-mono)" fill="var(--muted)">20 s</text>
<text x="571" y="142" text-anchor="middle" font-size="10.5" font-family="var(--font-mono)" fill="var(--muted)">30 s</text>
</svg>
<figcaption>After VAD strips silence into an 8-second segment, Whisper still runs its encoder across a full 30-second window. Parakeet TDT's FastConformer encoder scales directly with segment length.</figcaption>
</figure>

On conversational or lecture audio where natural speech segments average 8 to 12 seconds, Whisper ends up paying roughly three times the compute its continuous-audio RTF predicts — unless the pipeline repacks multiple speech segments back into 30-second batches, which complicates timestamp alignment and reintroduces cross-segment context. Parakeet TDT uses a FastConformer encoder whose compute scales with the actual length of the input segment. Cutting silence with VAD makes Parakeet faster and uses less memory instead of trading hallucinations for padding waste.

## Testing on Apple M4: why we turned CoreML off

To see how the same ONNX pipeline behaves on Apple Silicon — and whether Apple's CoreML execution provider would speed up transcription on the Neural Engine or GPU — we tested on a MacBook Air M4 (10 cores: 4 performance and 6 efficiency, 24 GB RAM) running macOS 26.6.2 and ONNX Runtime 1.23.0. The input was a 37-second 16 kHz English speech clip synthesized with macOS text-to-speech, timed cold from process start so model loading is included in the wall clock.

| Provider | Mode | Cold time | RTF | Peak RSS |
| --- | --- | ---: | ---: | ---: |
| ONNX Runtime CPU | Silero VAD + 2 segments | 3.2 s | 0.09 | 1.1 GB |
| ONNX Runtime CPU | Whole clip (no VAD) | 3.3 s | 0.09 | 1.4 GB |
| ONNX Runtime CoreML | Silero VAD + 2 segments | Failed (3.7 s) | N/A | 0.9 GB |

CoreML did not produce a single token. Attempting to initialize `encoder.int8.onnx` failed inside Apple's MIL compiler after three to four seconds:

```text
onnxruntime error [code 1]: Failed to create MLModel, error:
Failed to build the model execution plan using a model architecture file
'...mlmodelc/model.mil' with error code: -14.
```

Dynamic-shape INT8 Conformer graphs are a rough corner for CoreML's execution provider. We saw similar failure modes on other production ONNX models on the same machine: layout detection models failed MIL parsing on `MaxPool` attributes, and a quantized multilingual embedding model fell back to CPU so often that it ran many times slower than plain CPU execution (the numbers are in [local semantic search without the cloud](/blog/local-semantic-search-without-cloud)).

ONNX Runtime's CPU provider on the M4 (with its NEON-optimized kernels) finished the entire 37-second clip in 3.2 seconds cold, including process start and loading the weights from disk, at 1.1 GB peak RSS. Splitting the clip with VAD also trimmed peak memory from 1.4 GB down to 1.1 GB because the encoder never had to hold activations for the full 37 seconds at once.

To measure a long recording, we ran Numen's own transcription engine on the M4 over the first 30 minutes of a recorded English talk (MP3, 22 kHz mono), three times, on the CPU provider:

| Step | Run 1 | Run 2 | Run 3 |
| --- | --- | --- | --- |
| Load the model | 1.3 s (cold) | 0.6 s | 0.7 s |
| Decode and find speech (VAD) | 8.2 s | 8.0 s | 8.1 s |
| Transcribe 329 segments | 41.3 s | 44.3 s | 46.1 s |
| Total after load | 49.5 s | 52.3 s | 54.2 s |

Half an hour of speech takes under a minute, about 34 times faster than real time, so a two-hour lecture takes about three and a half minutes.

## Keeping audio preprocessing out of the way

Before any neural network runs, raw recordings have to be decoded, resampled to 16 kHz mono, and turned into 128-band log-mel spectrograms. In a naive single-threaded Go implementation, preprocessing was slow enough to show up in profiles on longer files.

Both stages parallelize cleanly. During resampling, every output sample depends only on a local window of input samples, so chunks can be computed across worker goroutines. During spectrogram extraction, STFT frames are independent, and each triangular mel filter is non-zero over only a small slice of frequency bins; skipping the zero bins turns a dense matrix multiply into a tiny sparse dot product.

| Stage | Platform | Sequential | Parallel | Speedup |
| --- | --- | ---: | ---: | ---: |
| Resample 60 s (44.1 to 16 kHz) | Linux (Ryzen 7 6800U) | 328 ms | 98 ms | 3.3× |
| Resample 60 s (44.1 to 16 kHz) | macOS (Apple M4) | 83.4 ms | 18.5 ms | 4.5× |
| 128-band log-mel (10 s audio) | Linux (Ryzen 7 6800U) | 42.8 ms | 5.3 ms | 8.0× |
| 128-band log-mel (10 s audio) | macOS (Apple M4) | 24.3 ms | 1.4 ms | 17.2× |

On an Apple M4, resampling a minute of CD-quality audio takes around 20 milliseconds, and computing log-mel features for 10 seconds of speech takes under 2 milliseconds. Preprocessing drops to noise compared to neural inference.

## Caveats

The FLEURS word error rates above are not a strict apples-to-apples leaderboard. Parakeet was fed one utterance at a time, matching how a VAD segmenter feeds it in real use. Whisper was fed all 60 utterances concatenated into a single audio file, which is the regime where Whisper achieves its best accuracy.

Hardware and environment also differ across the two test machines. The Linux numbers were collected on an AMD Ryzen 7 6800U (8 threads for inference, 16 threads for Go DSP) in September and October 2026. The Apple M4 numbers were collected on a MacBook Air running macOS 26.6.2 with ONNX Runtime 1.23.0 in December 2026.

None of the tests above measure noisy lecture halls, distant microphones, overlapping speakers, heavy domain jargon, or speaker diarization.

## Where Whisper is still the right tool

The biggest boundary is language coverage. `parakeet-tdt-0.6b-v3` supports 25 European languages. If your recordings are in Japanese, Mandarin, Korean, Arabic, Hindi, or any of the roughly 70 other languages Whisper covers, Parakeet cannot transcribe them at all.

Ecosystem maturity is another factor. `whisper.cpp` and `faster-whisper` have years of production testing across CUDA, Metal, and Vulkan backends, plus ready-made CLI wrappers for batch subtitle generation. If you work exclusively on macOS and want a standalone transcription app, MacWhisper gives you Metal and Apple Neural Engine acceleration over Whisper models out of the box.

Even within European languages, if you have a desktop GPU or you are running an overnight batch job where latency and 30-second padding do not matter, `whisper large-v3-turbo` (ggml) still beat Parakeet on our Russian FLEURS test (`4.6%` vs `7.1%` WER) and handles code-switching between languages well on long continuous speech.

## How we wired this in Numen

In [Numen](/), this pipeline runs in the transcription plugin, a Go process that the app starts when needed and stops after ten idle minutes, with no Python and no server to install. We load the shared `onnxruntime` library dynamically via `purego` (no CGO toolchain required), run Silero VAD and the Go DSP stages in that process, and feed each speech segment to `parakeet-tdt-0.6b-v3` INT8 on the CPU execution provider.

Each finished transcript is stored as a JSON Lines file of timed segments in `.numen/md.numen.engines.transcription/` inside the vault, named by a hash of the recording, so the audio file itself is never touched. Clicking the time beside a line in the transcript plays the recording from that second, and a note can link straight to a passage of the transcript without copying timestamps by hand.

That choice comes with trade-offs. The first time you transcribe a recording, Numen downloads about 670 MB of model files plus the ONNX Runtime library. Only Parakeet v3's 25 European languages are supported. CoreML stays off by default; CPU inference is the default until dynamic-shape INT8 Conformers compile cleanly through CoreML. For a laptop workflow where you drop a lecture into a vault and want a searchable transcript in less time than the recording takes to play, plain CPU inference on Parakeet TDT has been the most predictable path we tested.
