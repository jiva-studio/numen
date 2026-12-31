package resample

import (
	"math"
	"testing"
)

func TestStreamKeepsOnlyInputTheNextSampleCanUse(t *testing.T) {
	for _, one := range []struct {
		from, to  int
		lookahead int
	}{
		{8000, 16000, 16},
		{48000, 16000, 48},
	} {
		stream := NewStream(one.from, one.to)
		for range 2 * one.lookahead {
			stream.Write([]float32{1})
			if got := len(stream.input); got > 2*one.lookahead {
				t.Fatalf("%d Hz: retained %d samples, want at most %d", one.from, got, 2*one.lookahead)
			}
		}
	}
}

func TestEqualRatesKeepNoFilterOrTrailingInput(t *testing.T) {
	stream := NewStream(16000, 16000)
	stream.Write([]float32{1, 0, -1})
	stream.Finish()
	if stream.reach != 0 || stream.first != 0 || len(stream.weights) != 0 || len(stream.input) != 0 {
		t.Errorf("equal rates kept a window of reach %d at %d, %d phases and %d samples",
			stream.reach, stream.first, len(stream.weights), len(stream.input))
	}
}

func TestWeightsCoverBothEndsOfTheWindow(t *testing.T) {
	weights := createWeights(0.5, 1, 16)
	if len(weights) != 33 {
		t.Fatalf("got %d weights, want 33", len(weights))
	}
	if weights[0] != 0 || weights[16] != weights[17] {
		t.Errorf("outside weight = %v, center weights = %v and %v", weights[0], weights[16], weights[17])
	}
	var sum float64
	for _, weight := range weights {
		sum += float64(weight)
	}
	if math.Abs(sum-1) > 1e-6 {
		t.Errorf("the weights sum to %v, want 1", sum)
	}
}

func TestBlackmanWindowHasFiniteSymmetricSupport(t *testing.T) {
	for _, one := range []struct{ position, want float64 }{
		{-1.5, 0}, {-1, 0}, {-0.5, 0.34}, {0, 1}, {0.5, 0.34}, {1, 0}, {1.5, 0},
	} {
		if got := getBlackmanWindow(one.position); math.Abs(got-one.want) > 1e-12 {
			t.Errorf("window at %g = %g, want %g", one.position, got, one.want)
		}
	}
}
