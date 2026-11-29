package slip39

import (
	"bytes"
	"testing"
)

func TestInterpolate_EvaluatesSingleShare(t *testing.T) {
	t.Parallel()
	want := []byte{0x12, 0x34, 0x56, 0x78}
	got := interpolate([]rawShare{{x: 0, data: want}}, 1)
	if !bytes.Equal(got, want) {
		t.Errorf("interpolate = %x, want %x", got, want)
	}
}
