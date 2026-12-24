package md.numen.notes;

import static org.junit.Assert.assertArrayEquals;
import static org.junit.Assert.assertEquals;
import static org.junit.Assert.assertTrue;

import org.junit.Test;

import java.util.Arrays;

public class AndroidMicrophoneTest {

    private static final int COUNT = 640;
    private static final double EXACT = 1e-3;

    @Test
    public void encodesOnlyReadSamplesInLittleEndian() {
        short[] samples = {Short.MIN_VALUE, 0x1234, -1, 0, 456};

        assertArrayEquals(new byte[] {0, (byte) 0x80, 0x34, 0x12, -1, -1, 0, 0},
                AndroidMicrophone.encodeSamples(samples, 4));
    }

    @Test
    public void levelIsZeroInSilenceAndWithNoSamples() {
        assertEquals(0, AndroidMicrophone.getLevel(new short[COUNT], COUNT), 0);
        assertEquals(0, AndroidMicrophone.getLevel(createSound(0), 0), 0);
    }

    @Test
    public void levelIsOneForTheLoudestSound() {
        assertEquals(1, AndroidMicrophone.getLevel(createSound(0), COUNT), EXACT);
    }

    @Test
    public void levelIsZeroInAQuietRoom() {
        assertEquals(0, AndroidMicrophone.getLevel(createSound(-60), COUNT), 0);
        assertEquals(0, AndroidMicrophone.getLevel(createSound(-55), COUNT), 0);
    }

    @Test
    public void levelTellsQuietNormalAndLoudSpeechApart() {
        double quiet = AndroidMicrophone.getLevel(createSound(-44), COUNT);
        double normal = AndroidMicrophone.getLevel(createSound(-38), COUNT);
        double loud = AndroidMicrophone.getLevel(createSound(-26), COUNT);

        assertTrue("quiet " + quiet, quiet > 0.1 && quiet < 0.3);
        assertTrue("normal " + normal, normal > 0.4 && normal < 0.6);
        assertTrue("loud " + loud, loud > 0.8 && loud < 1);
    }

    @Test
    public void levelIsOneAtThePeaksOfLoudSpeech() {
        assertEquals(1, AndroidMicrophone.getLevel(createSound(-22), COUNT), 0.01);
    }

    @Test
    public void levelCountsOnlyReadSamples() {
        short[] samples = new short[COUNT];
        Arrays.fill(samples, COUNT / 2, COUNT, Short.MAX_VALUE);

        assertEquals(0, AndroidMicrophone.getLevel(samples, COUNT / 2), 0);
    }

    @Test
    public void levelIsTheSameForAShorterReadOfTheSameSound() {
        short[] sound = createSound(-38);

        assertEquals(AndroidMicrophone.getLevel(sound, COUNT), AndroidMicrophone.getLevel(sound, COUNT / 4), EXACT);
    }

    /** A sound of a loudness in decibels, 0 for the loudest one the samples hold. */
    private static short[] createSound(double decibels) {
        int amplitude = (int) Math.round(Short.MAX_VALUE * Math.pow(10, decibels / 20));
        short[] samples = new short[COUNT];
        for (int i = 0; i < COUNT; i++) {
            samples[i] = (short) (i % 2 == 0 ? amplitude : -amplitude);
        }
        return samples;
    }
}
