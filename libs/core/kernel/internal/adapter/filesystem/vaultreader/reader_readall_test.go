package vaultreader

import (
	"bytes"
	"testing"
)

func TestReadAll_GrowsBufferWithoutInsertingZeroBytes(t *testing.T) {
	t.Parallel()
	payload := bytes.Repeat([]byte("a"), 1500)
	for _, hint := range []int64{0, -1, 10, 511, 512} {
		got, err := readAll(bytes.NewReader(payload), hint)
		if err != nil {
			t.Fatalf("readAll(hint=%d) error = %v, want nil", hint, err)
		}
		if !bytes.Equal(got, payload) {
			t.Fatalf("readAll(hint=%d) len=%d mismatch, want len=%d", hint, len(got), len(payload))
		}
	}
}
