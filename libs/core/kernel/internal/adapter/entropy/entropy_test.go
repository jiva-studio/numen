package entropy_test

import (
	"bytes"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/entropy"
)

func TestSystemFillsTheBufferWithDifferentBytesEachTime(t *testing.T) {
	var first, second [32]byte

	if n, err := (entropy.System{}).Read(first[:]); n != len(first) || err != nil {
		t.Fatalf("first read: %d, %v", n, err)
	}
	if n, err := (entropy.System{}).Read(second[:]); n != len(second) || err != nil {
		t.Fatalf("second read: %d, %v", n, err)
	}

	if first == [32]byte{} || bytes.Equal(first[:], second[:]) {
		t.Errorf("two reads returned %x and %x", first, second)
	}
}
