package identity_test

import (
	"bytes"
	"encoding/binary"
	"errors"
	"math"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/shared/identity"
)

func newPendingRestore(tb testing.TB, mark identity.Mark) identity.PendingRestore {
	tb.Helper()
	words, err := identity.ParseRecoveryWords([]string{"legal", "winner", "thank", "year", "wave", "sausage", "worth", "useful", "legal", "winner", "thank", "yellow"})
	if err != nil {
		tb.Fatal(err)
	}
	return identity.PendingRestore{Secret: words.DeriveRecoverySecret(), Device: newDeviceOf(tb), Mark: mark}
}

func TestParsePendingRestore_RoundTripWithAndWithoutAMark(t *testing.T) {
	t.Parallel()
	marks := []identity.Mark{
		{},
		{Length: 7, Head: [16]byte{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16}},
		{Length: math.MaxInt32},
	}
	for _, mark := range marks {
		pending := newPendingRestore(t, mark)

		raw := pending.Bytes()
		if len(raw) == 0 || raw[0] != 0x01 {
			t.Fatal("expected the pending restore to start with version 1")
		}
		parsed, err := identity.ParsePendingRestore(raw)

		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(parsed.Bytes(), pending.Bytes()) || parsed.Mark != mark {
			t.Errorf("the parsed restore writes other bytes or mark %v, want %v", parsed.Mark, mark)
		}
		want, err := pending.Secret.DeriveRecoveryKey()
		if err != nil {
			t.Fatal(err)
		}
		got, err := parsed.Secret.DeriveRecoveryKey()
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got.Public().Sign, want.Public().Sign) || !bytes.Equal(parsed.Device.Public().Sign, pending.Device.Public().Sign) {
			t.Error("the recovery key or the device key changed")
		}
	}
}

func TestParsePendingRestorePreservesTheFirstReadError(t *testing.T) {
	t.Parallel()
	pending := newPendingRestore(t, identity.Mark{Length: 128})
	raw := pending.Bytes()
	for _, size := range []int{0, 1, 32, 64, 65, 66, len(raw) - 1} {
		_, err := identity.ParsePendingRestore(raw[:size])
		if !errors.Is(err, identity.ErrMalformed) || !strings.Contains(err.Error(), "data is cut short") {
			t.Errorf("prefix of %d bytes: error = %v, want the short read error", size, err)
		}
	}
}

func TestParsePendingRestore_RefusesBytesThatAreNotOne(t *testing.T) {
	t.Parallel()
	pending := newPendingRestore(t, identity.Mark{})
	good := pending.Bytes()
	// The empty mark has a one-byte length followed by its head.
	prefix := good[:len(good)-len(pending.Mark.Head)-1]
	tooLong := binary.AppendUvarint(bytes.Clone(prefix), math.MaxInt32+1)
	tooLong = append(tooLong, pending.Mark.Head[:]...)
	cases := map[string][]byte{
		"cut short":   good[:len(good)-1],
		"bytes after": append(bytes.Clone(good), 0),
		"too long":    tooLong,
		"empty":       nil,
	}
	for name, raw := range cases {
		if _, err := identity.ParsePendingRestore(raw); !errors.Is(err, identity.ErrMalformed) {
			t.Errorf("%s: got %v, want ErrMalformed", name, err)
		}
	}
	otherVersion := append([]byte{0x7f}, good[1:]...)
	if _, err := identity.ParsePendingRestore(otherVersion); !errors.Is(err, identity.ErrUnsupportedVersion) {
		t.Errorf("another version: error = %v, want ErrUnsupportedVersion", err)
	}
}
