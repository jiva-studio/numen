package sound

import (
	"encoding/binary"
	"errors"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	aacpcm "github.com/tphakala/go-aac/pcm"
	"github.com/tphakala/go-m4a/aacm4a"
	"github.com/tphakala/go-m4a/opusm4a"
)

// encodeM4A writes a tone of the given seconds as an AAC m4a, the format the
// recorder of the media viewer saves where the window records audio/mp4.
func encodeM4A(t *testing.T, rate, channels int, seconds, hertz float64) []byte {
	t.Helper()
	moments := int(seconds * float64(rate))
	samples := make([]int16, 0, moments*channels)
	for i := range moments {
		value := int16(0.5 * 32767 * math.Sin(2*math.Pi*hertz*float64(i)/float64(rate)))
		for range channels {
			samples = append(samples, value)
		}
	}
	pcm, err := binary.Append(nil, binary.LittleEndian, samples)
	if err != nil {
		t.Fatal(err)
	}
	file, err := os.Create(filepath.Join(t.TempDir(), "Recording 2026-12-12 10-00-00.000.m4a"))
	if err != nil {
		t.Fatal(err)
	}
	config := aacpcm.Config{SampleRate: rate, BitDepth: 16, Channels: channels, Bitrate: 96000}
	if err := aacm4a.EncodeInterleaved(file, config, pcm); err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(file.Name())
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func measureLoudness(samples []float32) float64 {
	var sum float64
	for _, one := range samples {
		sum += float64(one) * float64(one)
	}
	return math.Sqrt(sum / float64(len(samples)))
}

func TestM4AIsReadAsTheToneItHolds(t *testing.T) {
	for _, channels := range []int{1, 2} {
		raw := encodeM4A(t, 48000, channels, 1, 440)

		ms, err := GetDuration(raw)
		if err != nil {
			t.Fatal(err)
		}
		if ms != 1000 {
			t.Errorf("a second of %d channels lasts %d ms", channels, ms)
		}

		sound, rate, err := Read(raw)
		if err != nil {
			t.Fatal(err)
		}
		if rate != 48000 {
			t.Errorf("the m4a of %d channels is at %d hertz", channels, rate)
		}
		if len(sound) != 48000 {
			t.Errorf("a second of %d channels came out as %d moments, without its priming and padding 48000", channels, len(sound))
		}
		// A sine at half of full scale is 0.5/sqrt(2) loud.
		if loudness := measureLoudness(sound); math.Abs(loudness-0.354) > 0.03 {
			t.Errorf("the tone of %d channels came out %v loud, want about 0.354", channels, loudness)
		}
	}
}

// The priming the encoder puts before the sound is cut off, so the recording
// starts with the tone rather than with the encoder's silence.
func TestM4AStartsWhereTheSoundStarts(t *testing.T) {
	sound, _, err := Read(encodeM4A(t, 48000, 1, 1, 440))
	if err != nil {
		t.Fatal(err)
	}
	if loudness := measureLoudness(sound[:480]); loudness < 0.2 {
		t.Errorf("the first 10 ms are %v loud, the priming was kept", loudness)
	}
}

func TestM4AThatCannotBeReadIsReported(t *testing.T) {
	raw := encodeM4A(t, 44100, 1, 0.5, 440)
	header := raw[:64]
	if _, err := GetDuration(header); err == nil {
		t.Error("the duration of an m4a cut after its header was read")
	}
	if _, _, err := Read(header); err == nil {
		t.Error("an m4a cut after its header was read")
	}
	notM4A := []byte("\x00\x00\x00\x10ftypnone\x00\x00\x00\x00")
	if _, err := GetDuration(notM4A); err == nil {
		t.Error("the duration of an ftyp box with no movie was read")
	}
	if _, _, err := Read(notM4A); err == nil {
		t.Error("an ftyp box with no movie was read")
	}
	if _, err := GetDuration([]byte("\x00\x00\x00\x10mdat")); !errors.Is(err, errNoContainer) {
		t.Errorf("a file that starts with no ftyp returned %v, want it reported as no container this reads", err)
	}
}

func TestIsM4AReadsTheFtypBox(t *testing.T) {
	if !isM4A([]byte("\x00\x00\x00\x20ftyp")) {
		t.Error("an ftyp box is not taken as an m4a")
	}
	if isM4A([]byte("\x00\x00\x00\x20fty")) {
		t.Error("seven bytes are taken as an m4a")
	}
	if isM4A([]byte("\x00\x00\x00\x20moov")) {
		t.Error("a moov box is taken as an m4a")
	}
}

// An m4a that holds Opus rather than AAC is refused, not read as noise.
func TestM4AOfOpusIsRefused(t *testing.T) {
	file, err := os.Create(filepath.Join(t.TempDir(), "memo.m4a"))
	if err != nil {
		t.Fatal(err)
	}
	if err := opusm4a.EncodeInterleaved(file, opusm4a.Config{SampleRate: 48000, Channels: 1, Bitrate: 32000}, make([]byte, 2*48000)); err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(file.Name())
	if err != nil {
		t.Fatal(err)
	}
	if ms, err := GetDuration(raw); err == nil || !strings.Contains(err.Error(), "only AAC") {
		t.Errorf("the duration of an Opus m4a is %d, %v, want it refused as not AAC", ms, err)
	}
}
