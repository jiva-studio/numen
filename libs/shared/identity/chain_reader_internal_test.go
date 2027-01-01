package identity

import (
	"bytes"
	"errors"
	"testing"
)

func TestReaderReadsEmptyAndSizedFieldsInOrder(t *testing.T) {
	t.Parallel()
	r := reader{b: []byte{0, 1, 'a', 0x80, 1, 0x7f}}
	if got := r.sized(); len(got) != 0 || r.err != nil || r.done() {
		t.Fatalf("empty field = %v, error = %v", got, r.err)
	}
	if got := r.sized(); !bytes.Equal(got, []byte{'a'}) {
		t.Fatalf("second field = %v, want a", got)
	}
	if got := r.uvarint(); got != 128 {
		t.Fatalf("length = %d, want 128", got)
	}
	if got := r.byte(); got != 0x7f || !r.done() {
		t.Fatalf("last byte = %d, error = %v, remaining = %d", got, r.err, len(r.b))
	}
}

func TestReaderKeepsTheFirstErrorAfterAnInvalidLength(t *testing.T) {
	t.Parallel()
	for name, raw := range map[string][]byte{
		"truncated": {0x80},
		"overflow":  bytes.Repeat([]byte{0xff}, 11),
	} {
		r := reader{b: raw}
		if got := r.uvarint(); got != 0 || !errors.Is(r.err, ErrMalformed) {
			t.Fatalf("%s: length = %d, error = %v", name, got, r.err)
		}
		first := r.err
		if got := r.byte(); got != 0 {
			t.Errorf("%s: byte after the failure = %d", name, got)
		}
		if got := r.uvarint(); got != 0 || !errors.Is(r.err, first) || r.done() {
			t.Errorf("%s: length = %d, error = %v after the failure", name, got, r.err)
		}
		if !bytes.Equal(r.b, raw) {
			t.Errorf("%s: the reader consumed bytes after the failure", name)
		}
	}
}

func TestReaderRejectsSizesOutsideTheRemainingBytes(t *testing.T) {
	t.Parallel()
	for _, size := range []int{-1, 2} {
		r := reader{b: []byte{1}}
		if got := r.take(size); got != nil || !errors.Is(r.err, ErrMalformed) {
			t.Errorf("size %d: got %v, error = %v", size, got, r.err)
		}
	}
	r := reader{b: []byte{2, 1}}
	if got := r.sized(); got != nil || !errors.Is(r.err, ErrMalformed) {
		t.Fatalf("short field = %v, error = %v", got, r.err)
	}
	if got := r.takeOrZeros(1); !bytes.Equal(got, []byte{0}) {
		t.Errorf("field after the failure = %v, want one zero byte", got)
	}
}
