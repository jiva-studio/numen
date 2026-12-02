package random

import (
	"bytes"
	"testing"
)

func TestEntropyFill(t *testing.T) {
	var e Entropy
	first := make([]byte, 32)
	second := make([]byte, 32)
	e.Fill(first)
	e.Fill(second)
	if bytes.Equal(first, make([]byte, 32)) {
		t.Fatal("Fill produced all-zero bytes")
	}
	if bytes.Equal(first, second) {
		t.Fatal("two 32-byte Fill calls produced identical output")
	}
}
