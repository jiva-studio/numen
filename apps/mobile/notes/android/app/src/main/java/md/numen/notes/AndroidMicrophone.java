package md.numen.notes;

import android.Manifest;
import android.content.Context;
import android.content.pm.PackageManager;
import android.media.AudioFormat;
import android.media.AudioRecord;
import android.media.MediaRecorder;

import androidx.core.content.ContextCompat;

import java.util.function.BiConsumer;
import java.util.function.ObjDoubleConsumer;

/** Streams microphone samples into the core's audio session. */
final class AndroidMicrophone {

    private static final int SAMPLE_RATE = 16000;
    private static final int FALLBACK_RATE = 44100;
    private static final int CHUNK_MS = 40;
    // The recognizer can keep every core busy, so the thread that reads the recorder can run late.
    private static final int BUFFER_MS = 2000;
    // One report of the loudness covers this many reads, which makes 12 reports a second.
    private static final int READS_PER_LEVEL = 2;
    // The range of speech into a phone, in decibels below the loudest sound the samples hold. Android asks devices to
    // record 90 dB SPL at an RMS of 2500, which is -22 dB, so the range is 60 to 90 dB SPL at the microphone.
    private static final double QUIETEST_SPEECH_DB = -52;
    private static final double LOUDEST_SPEECH_DB = -22;
    private static final double FULL_SCALE = 32768;

    private Capture active;

    synchronized String open(
            Context context,
            core.Audio audio,
            ObjDoubleConsumer<String> onLevel,
            BiConsumer<String, Exception> onFailure) throws Exception {
        if (active != null) {
            throw new IllegalStateException("The microphone is already recording.");
        }
        AudioRecord recorder = openRecorder(context, SAMPLE_RATE);
        if (recorder == null) {
            recorder = openRecorder(context, FALLBACK_RATE);
        }
        if (recorder == null) {
            throw new IllegalStateException("The microphone could not be opened.");
        }
        try {
            recorder.startRecording();
            if (recorder.getRecordingState() != AudioRecord.RECORDSTATE_RECORDING) {
                throw new IllegalStateException("The microphone could not start recording.");
            }
            String sourceId = audio.open(recorder.getSampleRate());
            active = new Capture(recorder, audio, sourceId, onLevel, onFailure);
            active.worker.start();
            return sourceId;
        } catch (Exception why) {
            recorder.release();
            throw why;
        }
    }

    /** Stops the matching microphone and waits for its source to be closed. */
    void stop(String sourceId, boolean shouldDiscard) throws InterruptedException {
        Capture current;
        synchronized (this) {
            current = active;
            if (current == null || (sourceId != null && !sourceId.equals(current.sourceId))) {
                return;
            }
        }
        current.stop(shouldDiscard);
        current.worker.join();
        if (shouldDiscard) {
            current.audio.discard(current.sourceId);
        }
    }

    private static AudioRecord openRecorder(Context context, int rate) {
        if (ContextCompat.checkSelfPermission(context, Manifest.permission.RECORD_AUDIO)
                != PackageManager.PERMISSION_GRANTED) {
            throw new SecurityException("Microphone access was denied.");
        }
        int bytes = AudioRecord.getMinBufferSize(rate, AudioFormat.CHANNEL_IN_MONO, AudioFormat.ENCODING_PCM_16BIT);
        if (bytes <= 0) {
            return null;
        }
        AudioFormat format = new AudioFormat.Builder()
                .setEncoding(AudioFormat.ENCODING_PCM_16BIT)
                .setSampleRate(rate)
                .setChannelMask(AudioFormat.CHANNEL_IN_MONO)
                .build();
        AudioRecord recorder;
        try {
            recorder = new AudioRecord.Builder()
                    .setAudioSource(MediaRecorder.AudioSource.VOICE_RECOGNITION)
                    .setAudioFormat(format)
                    .setBufferSizeInBytes(Math.max(bytes, rate * BUFFER_MS / 1000 * Short.BYTES))
                    .build();
        } catch (UnsupportedOperationException unavailable) {
            return null;
        }
        if (recorder.getState() == AudioRecord.STATE_INITIALIZED) {
            return recorder;
        }
        recorder.release();
        return null;
    }

    private final class Capture implements Runnable {
        private final AudioRecord recorder;
        private final core.Audio audio;
        private final String sourceId;
        private final ObjDoubleConsumer<String> onLevel;
        private final BiConsumer<String, Exception> onFailure;
        private final Thread worker = new Thread(this, "Numen microphone");
        private volatile boolean isStopping;
        private volatile boolean shouldDiscard;
        private boolean isReleased;

        Capture(
                AudioRecord recorder,
                core.Audio audio,
                String sourceId,
                ObjDoubleConsumer<String> onLevel,
                BiConsumer<String, Exception> onFailure) {
            this.recorder = recorder;
            this.audio = audio;
            this.sourceId = sourceId;
            this.onLevel = onLevel;
            this.onFailure = onFailure;
        }

        synchronized void stop(boolean discard) {
            shouldDiscard |= discard;
            if (!isStopping && !isReleased) {
                isStopping = true;
                recorder.stop();
            }
        }

        @Override
        public void run() {
            Exception failure = null;
            try {
                readSound();
            } catch (Exception why) {
                if (!isStopping) {
                    failure = why;
                }
            } finally {
                try {
                    releaseRecorder();
                } finally {
                    finishSource(failure != null);
                }
            }
            if (failure != null) {
                onFailure.accept(sourceId, failure);
            }
        }

        private void finishSource(boolean hasFailed) {
            if (shouldDiscard || hasFailed) {
                audio.discard(sourceId);
            } else {
                audio.close(sourceId);
            }
            synchronized (AndroidMicrophone.this) {
                active = null;
            }
        }

        private void readSound() throws Exception {
            short[] samples = new short[recorder.getSampleRate() * CHUNK_MS / 1000];
            int reads = 0;
            double loudest = 0;
            while (!isStopping) {
                int count = recorder.read(samples, 0, samples.length, AudioRecord.READ_BLOCKING);
                if (count < 0) {
                    throw new IllegalStateException("The microphone could not read audio (" + count + ").");
                }
                if (count > 0 && !shouldDiscard && !audio.write(sourceId, encodeSamples(samples, count))) {
                    return;
                }
                loudest = Math.max(loudest, getLevel(samples, count));
                reads++;
                if (reads == READS_PER_LEVEL) {
                    onLevel.accept(sourceId, loudest);
                    reads = 0;
                    loudest = 0;
                }
            }
            readRest(samples);
        }

        /** Reads what the stopped recorder still holds. */
        private void readRest(short[] samples) throws Exception {
            while (!shouldDiscard) {
                int count = recorder.read(samples, 0, samples.length, AudioRecord.READ_NON_BLOCKING);
                if (count <= 0 || !audio.write(sourceId, encodeSamples(samples, count))) {
                    return;
                }
            }
        }

        private synchronized void releaseRecorder() {
            isReleased = true;
            recorder.release();
        }
    }

    /** The loudness of the first samples in the range of speech, from 0 for its quietest to 1 for its loudest. */
    static double getLevel(short[] samples, int count) {
        double sum = 0;
        for (int i = 0; i < count; i++) {
            sum += (double) samples[i] * samples[i];
        }
        if (sum == 0) {
            return 0;
        }
        double decibels = 20 * Math.log10(Math.sqrt(sum / count) / FULL_SCALE);
        double level = (decibels - QUIETEST_SPEECH_DB) / (LOUDEST_SPEECH_DB - QUIETEST_SPEECH_DB);
        return Math.max(0, Math.min(1, level));
    }

    static byte[] encodeSamples(short[] samples, int count) {
        byte[] pcm = new byte[count * Short.BYTES];
        for (int i = 0; i < count; i++) {
            pcm[2 * i] = (byte) samples[i];
            pcm[2 * i + 1] = (byte) (samples[i] >>> 8);
        }
        return pcm;
    }
}
