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
        assertEquals(0, AndroidMicrophone.getLevel(createSound(0), COUNT), 0);
        assertEquals(0, AndroidMicrophone.getLevel(createSound(Short.MAX_VALUE), 0), 0);
    }

    @Test
    public void levelIsOneForTheLoudestSound() {
        assertEquals(1, AndroidMicrophone.getLevel(createSound(Short.MAX_VALUE), COUNT), EXACT);
        assertEquals(1, AndroidMicrophone.getLevel(createSound(Short.MIN_VALUE), COUNT), EXACT);
    }

    @Test
    public void levelStaysLowInAQuietRoomAndRisesWithTheVoice() {
        double room = AndroidMicrophone.getLevel(createSound(30), COUNT);
        double quietVoice = AndroidMicrophone.getLevel(createSound(600), COUNT);
        double loudVoice = AndroidMicrophone.getLevel(createSound(6000), COUNT);

        assertTrue("room " + room, room >= 0 && room < 0.1);
        assertTrue("quiet voice " + quietVoice, quietVoice > 0.3 && quietVoice < 0.6);
        assertTrue("loud voice " + loudVoice, loudVoice > 0.6 && loudVoice < 1);
    }

    @Test
    public void levelCountsOnlyReadSamples() {
        short[] samples = new short[COUNT];
        Arrays.fill(samples, COUNT / 2, COUNT, Short.MAX_VALUE);

        assertEquals(0, AndroidMicrophone.getLevel(samples, COUNT / 2), 0);
    }

    @Test
    public void levelIsTheSameForAShorterReadOfTheSameSound() {
        short[] sound = createSound(6000);

        assertEquals(AndroidMicrophone.getLevel(sound, COUNT), AndroidMicrophone.getLevel(sound, COUNT / 4), EXACT);
    }

    private static short[] createSound(int amplitude) {
        short[] samples = new short[COUNT];
        for (int i = 0; i < COUNT; i++) {
            samples[i] = (short) (i % 2 == 0 ? amplitude : -amplitude);
        }
        return samples;
    }
}
