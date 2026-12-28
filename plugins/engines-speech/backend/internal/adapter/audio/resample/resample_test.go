package resample_test

import (
	"math"
	"testing"

	"github.com/jiva-studio/numen/plugins/engines-speech/backend/internal/adapter/audio/resample"
)

func createTone(frequency float64, rate, count int) []float32 {
	tone := make([]float32, count)
	for i := range tone {
		tone[i] = float32(math.Sin(2 * math.Pi * frequency * float64(i) / float64(rate)))
	}
	return tone
}

func convertInParts(sound []float32, from, to, size int) []float32 {
	stream := resample.NewStream(from, to)
	var out []float32
	for len(sound) > 0 {
		part := sound[:min(size, len(sound))]
		sound = sound[len(part):]
		out = append(out, stream.Write(part)...)
	}
	return append(out, stream.Finish()...)
}

func getLoudness(sound []float32) float64 {
	var sum float64
	for _, value := range sound {
		sum += float64(value) * float64(value)
	}
	return math.Sqrt(sum / float64(len(sound)))
}

func TestAToneKeepsItsShapeAtTheOtherRate(t *testing.T) {
	for _, from := range []int{8000, 11025, 22050, 24000, 32000, 44100, 48000, 96000} {
		got := convertInParts(createTone(440, from, from), from, 16000, 1000)
		want := createTone(440, 16000, 16000)
		if len(got) != len(want) {
			t.Errorf("a second at %d hertz is %d samples, want %d", from, len(got), len(want))
			continue
		}
		// The first and the last samples read silence outside the sound.
		for i := 200; i < len(want)-200; i++ {
			if math.Abs(float64(got[i]-want[i])) > 0.01 {
				t.Errorf("from %d hertz the sample %d is %v, want %v", from, i, got[i], want[i])
				break
			}
		}
	}
}

func TestTheSizeOfThePartsDoesNotChangeTheSound(t *testing.T) {
	sound := createTone(1000, 44100, 30000)
	want := convertInParts(sound, 44100, 16000, len(sound))
	for _, size := range []int{1, 7, 441, 4096} {
		got := convertInParts(sound, 44100, 16000, size)
		if len(got) != len(want) {
			t.Fatalf("in parts of %d the sound is %d samples, want %d", size, len(got), len(want))
		}
		for i := range want {
			if got[i] != want[i] {
				t.Fatalf("in parts of %d the sample %d is %v, want %v", size, i, got[i], want[i])
			}
		}
	}
}

func TestASoundAboveTheBandOfTheLowerRateIsRemoved(t *testing.T) {
	if got := getLoudness(convertInParts(createTone(12000, 48000, 48000), 48000, 16000, 4800)); got > 0.01 {
		t.Errorf("a tone of 12 kHz is heard at 16 kHz with a loudness of %v", got)
	}
}

func TestASoundAtTheSameRateIsUnchanged(t *testing.T) {
	sound := createTone(440, 16000, 500)
	got := convertInParts(sound, 16000, 16000, 160)
	if len(got) != len(sound) || got[123] != sound[123] {
		t.Errorf("the sound is changed: %d samples of %d", len(got), len(sound))
	}
}
