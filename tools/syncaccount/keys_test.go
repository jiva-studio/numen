package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"testing"
)

func TestClock_ReturnsNonZeroTime(t *testing.T) {
	t.Parallel()
	if newClock().Now().IsZero() {
		t.Error("newClock().Now() returned zero time")
	}
}

func TestLabelStream_ProducesDeterministicCounterHashedBytes(t *testing.T) {
	t.Parallel()
	const label = "alpha"

	var want []byte
	for counter := uint64(0); counter < 3; counter++ {
		var buf [8]byte
		binary.BigEndian.PutUint64(buf[:], counter)
		sum := sha256.Sum256(append([]byte("numen sync test account "+label), buf[:]...))
		want = append(want, sum[:]...)
	}

	stream := newLabelStream(label)
	got := make([]byte, 80)
	n, err := stream.Read(got)
	if err != nil || n != len(got) {
		t.Fatalf("Read(80) = (%d, %v), want (80, nil)", n, err)
	}
	if !bytes.Equal(got, want[:80]) {
		t.Errorf("Read(80) bytes mismatch:\n got %x\nwant %x", got, want[:80])
	}

	split := newLabelStream(label)
	part1 := make([]byte, 10)
	part2 := make([]byte, 30)
	if n, err := split.Read(part1); err != nil || n != 10 {
		t.Fatalf("Read(10) = (%d, %v), want (10, nil)", n, err)
	}
	if n, err := split.Read(part2); err != nil || n != 30 {
		t.Fatalf("Read(30) = (%d, %v), want (30, nil)", n, err)
	}
	if !bytes.Equal(append(part1, part2...), want[:40]) {
		t.Errorf("split reads did not match contiguous stream")
	}
}
