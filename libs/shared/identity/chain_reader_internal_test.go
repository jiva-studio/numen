package identity

import (
	"bytes"
	"encoding/binary"
	"errors"
	"math"
	"strings"
	"testing"
)

func TestParseChainDistinguishesCountAndEntryErrors(t *testing.T) {
	t.Parallel()
	for _, data := range [][]byte{nil, {0x80}, {0xff, 0xff, 0xff}} {
		if _, err := ParseChain(data); !errors.Is(err, ErrMalformed) || !strings.Contains(err.Error(), "entry count") {
			t.Errorf("ParseChain(%x) = %v, want an entry count error", data, err)
		}
	}
	if _, err := ParseChain([]byte{1, 2, entryVersion + 1}); !errors.Is(err, ErrMalformed) {
		t.Errorf("truncated entry = %v, want ErrMalformed", err)
	}
}

func TestReadBoundariesRetainsTheIncompleteEntry(t *testing.T) {
	t.Parallel()
	r := reader{b: []byte{1, 0}}
	got := readBoundaries(&r)
	if !errors.Is(r.err, ErrMalformed) || len(got) != 1 {
		t.Errorf("boundaries = %d, error = %v, want one incomplete entry", len(got), r.err)
	}
}

func TestReadWordsPreservesTheFirstError(t *testing.T) {
	t.Parallel()
	r := reader{b: make([]byte, entropySize), err: ErrUnsupportedVersion}
	if got := readKeptWords(&r); got != nil || !errors.Is(r.err, ErrUnsupportedVersion) || len(r.b) != entropySize {
		t.Error("readKeptWords must stop at the earlier error")
	}
}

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

func TestReaderPreservesAnEarlierErrorWithUnconsumedBytes(t *testing.T) {
	t.Parallel()
	r := reader{b: []byte{1, 'a'}, err: ErrUnsupportedVersion}
	if got := r.sized(); got != nil {
		t.Errorf("field after the failure = %v, want nil", got)
	}
	if !errors.Is(r.err, ErrUnsupportedVersion) || !bytes.Equal(r.b, []byte{1, 'a'}) {
		t.Errorf("error = %v, remaining bytes = %v", r.err, r.b)
	}
}

func TestReaderRejectsAFieldMissingAtTheEndOfTheInput(t *testing.T) {
	t.Parallel()
	for _, data := range [][]byte{{1}, {2, 1}} {
		r := reader{b: data}
		if got := r.sized(); got != nil || !errors.Is(r.err, ErrMalformed) || r.done() {
			t.Errorf("missing field = %v, error = %v, done = %t", got, r.err, r.done())
		}
		if got := r.takeOrZeros(1); !bytes.Equal(got, []byte{0}) {
			t.Errorf("field after the failure = %v, want one zero byte", got)
		}
	}
}

func TestReadRevokeChecksTheEpochBeforeConvertingIt(t *testing.T) {
	t.Parallel()
	rest := appendRevoke(nil, KindRotateKeys, &Revoke{})[1:]
	for _, epoch := range []uint64{math.MaxUint32, math.MaxUint32 + 1} {
		r := reader{b: append(binary.AppendUvarint(nil, epoch), rest...)}
		revoke := readRevoke(&r, KindRotateKeys)
		if epoch == math.MaxUint32 {
			if !r.done() || revoke.Epoch != math.MaxUint32 {
				t.Errorf("largest epoch = %d, error = %v", revoke.Epoch, r.err)
			}
		} else if !errors.Is(r.err, ErrMalformed) {
			t.Errorf("overflowing epoch: error = %v, want ErrMalformed", r.err)
		}
	}
}

func TestReadRevokeRejectsCountsLargerThanTheRemainingInput(t *testing.T) {
	t.Parallel()
	rotation := appendRevoke(nil, KindRotateKeys, &Revoke{})
	rotation[len(rotation)-1] = 1
	r := reader{b: rotation}
	if got := readRevoke(&r, KindRotateKeys); !errors.Is(r.err, ErrMalformed) || len(got.Wrapped) != 0 {
		t.Errorf("missing device: error = %v, device count = %d", r.err, len(got.Wrapped))
	}
	r = reader{b: []byte{1}}
	if got := readBoundaries(&r); !errors.Is(r.err, ErrMalformed) || len(got) != 0 {
		t.Errorf("missing boundary: error = %v, boundary count = %d", r.err, len(got))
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
}
