package transcript

import (
	"math"
	"testing"
)

func TestTimeSelectorEncodeRejectsNaN(t *testing.T) {
	if _, err := (timeSelector{T: []float64{math.NaN()}}).encode(); err == nil {
		t.Fatal("encode(NaN) succeeded, want error")
	}
}
