package md.numen.notes;

import static org.junit.Assert.assertArrayEquals;

import org.junit.Test;

public class AndroidMicrophoneTest {

    @Test
    public void encodesOnlyReadSamplesInLittleEndian() {
        short[] samples = {Short.MIN_VALUE, 0x1234, -1, 0, 456};

        assertArrayEquals(new byte[] {0, (byte) 0x80, 0x34, 0x12, -1, -1, 0, 0},
                AndroidMicrophone.encodeSamples(samples, 4));
    }
}
