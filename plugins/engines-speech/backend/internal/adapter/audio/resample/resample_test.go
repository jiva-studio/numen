package resample_test

import (
	"math"
	"slices"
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
	stream := resample.NewStream(16000, 16000)
	got := stream.Write(sound)
	if !slices.Equal(got, sound) {
		t.Fatalf("Write changed the sound: %d samples of %d", len(got), len(sound))
	}
	sound[0] = 1
	if got[0] != 0 {
		t.Error("the returned samples share the input buffer")
	}
	if tail := stream.Finish(); len(tail) != 0 {
		t.Errorf("Finish returned %d extra samples", len(tail))
	}
}

func TestWriteReleasesSamplesAsSoonAsTheirInputIsComplete(t *testing.T) {
	for _, one := range []struct {
		from, to   int
		lookahead  int
		firstCount int
		totalCount int
	}{
		{8000, 16000, 16, 2, 34},
		{48000, 16000, 48, 1, 16},
	} {
		stream := resample.NewStream(one.from, one.to)
		input := make([]float32, one.lookahead)
		input[0] = 1
		if early := stream.Write(input); len(early) != 0 {
			t.Errorf("%d Hz: got %d samples before the last input arrived", one.from, len(early))
		}
		first := stream.Write([]float32{0})
		if len(first) != one.firstCount || first[0] <= 0 {
			t.Errorf("%d Hz: first samples = %v, want %d starting with the impulse", one.from, first, one.firstCount)
		}
		if extra := stream.Write(nil); len(extra) != 0 {
			t.Errorf("%d Hz: an empty write gave %d samples", one.from, len(extra))
		}
		if tail := stream.Finish(); len(first)+len(tail) != one.totalCount {
			t.Errorf("%d Hz: got %d samples in all, want %d", one.from, len(first)+len(tail), one.totalCount)
		}
	}
}

func TestFinishKeepsOnlyCompleteOutputIntervals(t *testing.T) {
	for _, one := range []struct {
		from, to                int
		inputCount, outputCount int
	}{
		{8000, 16000, 0, 0},
		{8000, 16000, 1, 2},
		{48000, 16000, 2, 0},
		{48000, 16000, 3, 1},
		{44100, 16000, 7, 2},
	} {
		stream := resample.NewStream(one.from, one.to)
		if early := stream.Write(make([]float32, one.inputCount)); len(early) != 0 {
			t.Errorf("%d Hz: short input gave %d samples before Finish", one.from, len(early))
		}
		if got := len(stream.Finish()); got != one.outputCount {
			t.Errorf("%d samples at %d Hz: got %d, want %d", one.inputCount, one.from, got, one.outputCount)
		}
	}
}
