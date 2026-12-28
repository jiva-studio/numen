package sound_test

import (
	"encoding/binary"
	"errors"
	"io"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/jiva-studio/numen/plugins/engines-speech/backend/internal/adapter/audio/sound"
	"github.com/jiva-studio/numen/plugins/engines-speech/backend/internal/testsupport"
)

func readClip(t *testing.T, name string) []byte {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "..", "testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func readAll(t *testing.T, stream *sound.Stream) []float32 {
	t.Helper()
	var out []float32
	block := make([]float32, 1000)
	for {
		count, err := stream.Read(block)
		out = append(out, block[:count]...)
		if errors.Is(err, io.EOF) {
			return out
		}
		if err != nil {
			t.Fatal(err)
		}
	}
}

// getLikeness is 1 for sounds of one shape.
func getLikeness(a, b []float32) float64 {
	var ab, aa, bb float64
	for i := range min(len(a), len(b)) {
		x, y := float64(a[i]), float64(b[i])
		ab, aa, bb = ab+x*y, aa+x*x, bb+y*y
	}
	return ab / math.Sqrt(aa*bb)
}

func TestOneRecordingSoundsTheSameFromEveryContainer(t *testing.T) {
	open := func(name string) (*sound.Stream, []float32) {
		stream, err := sound.Open(readClip(t, name))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		return stream, readAll(t, stream)
	}
	_, want := open("scientists.flac")
	for _, name := range []string{"scientists.m4a", "scientists.mp3"} {
		stream, got := open(name)
		if stream.GetRate() != 16000 {
			t.Errorf("%s is at %d hertz", name, stream.GetRate())
		}
		if length := len(want) * 1000 / 16000; stream.GetDuration() < length-100 || stream.GetDuration() > length+200 {
			t.Errorf("%s lasts %d ms, want about %d", name, stream.GetDuration(), length)
		}
		// The MP3 decoder keeps the samples the encoder puts before the sound, a tenth of a second.
		likeness := 0.0
		for delay := range 2400 {
			likeness = max(likeness, getLikeness(want, got[delay:]))
		}
		if likeness < 0.97 {
			t.Errorf("%s is like the FLAC by %v", name, likeness)
		}
	}
}

func encodeWAV(encoding, channels, bits int, extra, data []byte) []byte {
	format := make([]byte, 16, 16+len(extra))
	binary.LittleEndian.PutUint16(format, uint16(encoding))     //nolint:gosec // a test value
	binary.LittleEndian.PutUint16(format[2:], uint16(channels)) //nolint:gosec // a test value
	binary.LittleEndian.PutUint32(format[4:], 16000)
	binary.LittleEndian.PutUint16(format[14:], uint16(bits)) //nolint:gosec // a test value
	format = append(format, extra...)
	out := append([]byte("RIFF\x00\x00\x00\x00WAVEfmt "), byte(len(format)), 0, 0, 0) //nolint:gosec // at most 26
	out = append(append(out, format...), "data"...)
	out = binary.LittleEndian.AppendUint32(out, uint32(len(data))) //nolint:gosec // a test value
	return append(out, data...)
}

func TestEverySampleEncodingOfWAVIsRead(t *testing.T) {
	extended := []byte{8, 0, 16, 0, 0, 0, 0, 0, 1, 0}
	for name, raw := range map[string][]byte{
		"8 bits":        encodeWAV(1, 1, 8, nil, []byte{192, 64}),
		"16 bits":       encodeWAV(1, 1, 16, nil, []byte{0, 0x40, 0, 0xC0}),
		"24 bits":       encodeWAV(1, 1, 24, nil, []byte{0, 0, 0x40, 0, 0, 0xC0}),
		"32 bits":       encodeWAV(1, 1, 32, nil, []byte{0, 0, 0, 0x40, 0, 0, 0, 0xC0}),
		"32 bit floats": encodeWAV(3, 1, 32, nil, []byte{0, 0, 0, 0x3F, 0, 0, 0, 0xBF}),
		"64 bit floats": encodeWAV(3, 1, 64, nil, []byte{0, 0, 0, 0, 0, 0, 0xE0, 0x3F, 0, 0, 0, 0, 0, 0, 0xE0, 0xBF}),
		"extended":      encodeWAV(0xFFFE, 1, 16, extended, []byte{0, 0x40, 0, 0xC0}),
		"two channels":  encodeWAV(1, 2, 16, nil, []byte{0, 0x40, 0, 0x40, 0, 0x80, 0, 0}),
	} {
		stream, err := sound.Open(raw)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if got := readAll(t, stream); len(got) != 2 || got[0] != 0.5 || got[1] != -0.5 {
			t.Errorf("%s came out as %v, want 0.5 and -0.5", name, got)
		}
	}
}

func TestAFileThatIsNoRecordingIsRefused(t *testing.T) {
	if _, err := sound.Open([]byte("OggS and more")); !errors.Is(err, sound.ErrUnknownFormat) {
		t.Errorf("an Ogg file returned %v", err)
	}
	for name, raw := range map[string][]byte{
		"a WAV with no header":     []byte("RIFF\x00\x00\x00\x00WAVE"),
		"a WAV with no channels":   encodeWAV(1, 0, 16, nil, nil),
		"a WAV of 12 bits":         encodeWAV(1, 1, 12, nil, nil),
		"a WAV of a packed format": encodeWAV(2, 1, 16, nil, nil),
		"a FLAC cut in its header": readClip(t, "scientists.flac")[:20],
		"an M4A cut in its header": readClip(t, "scientists.m4a")[:40],
		"an MP3 cut in its header": []byte("ID3\x04"),
	} {
		if _, err := sound.Open(raw); !errors.Is(err, sound.ErrDamaged) {
			t.Errorf("%s returned %v, want ErrDamaged", name, err)
		}
	}
}

func TestAWAVLongerThanItSaysItsFileIsReadToTheEndOfTheFile(t *testing.T) {
	raw := encodeWAV(1, 1, 16, nil, []byte{0, 0x40})
	binary.LittleEndian.PutUint32(raw[len(raw)-6:], math.MaxUint32)
	stream, err := sound.Open(raw)
	if err != nil {
		t.Fatal(err)
	}
	if got := readAll(t, stream); len(got) != 1 || got[0] != 0.5 {
		t.Errorf("the sound is %v", got)
	}
}

func TestARecordingAtARateNoRecordingIsMadeAtIsRefused(t *testing.T) {
	for rate, isRefused := range map[uint32]bool{0: true, 48_000: false, 192_000: false, 192_001: true, 1 << 31: true} {
		raw := []byte(testsupport.EncodeWAV(48_000, 100))
		binary.LittleEndian.PutUint32(raw[24:], rate)
		if _, err := sound.Open(raw); errors.Is(err, sound.ErrDamaged) != isRefused {
			t.Errorf("at the rate %d the recording is opened with %v", rate, err)
		}
	}
}
