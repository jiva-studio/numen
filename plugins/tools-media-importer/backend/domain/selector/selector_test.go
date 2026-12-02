package selector

import (
	"math"
	"testing"
)

func TestTimeEncode(t *testing.T) {
	got, err := Time{T: []float64{1.5, 4.25}}.Encode()
	if err != nil {
		t.Fatalf("Encode: %v", err)
	}
	if string(got) != `{"t":[1.5,4.25]}` {
		t.Errorf("Encode = %q, want %q", got, `{"t":[1.5,4.25]}`)
	}

	empty, err := Time{}.Encode()
	if err != nil {
		t.Fatalf("Encode(empty): %v", err)
	}
	if string(empty) != `{}` {
		t.Errorf("Encode(empty) = %q, want %q", empty, `{}`)
	}
}

func TestTimeEncodeRejectsNaN(t *testing.T) {
	if _, err := (Time{T: []float64{math.NaN()}}).Encode(); err == nil {
		t.Fatal("Encode(NaN) returned nil error")
	}
}
