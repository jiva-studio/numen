package random

import (
	"bytes"
	"testing"
)

func TestFillReplacesTheBuffer(t *testing.T) {
	b := make([]byte, 32)
	Entropy{}.Fill(b)
	if bytes.Equal(b, make([]byte, 32)) {
		t.Error("the entropy source left the buffer empty")
	}
}
