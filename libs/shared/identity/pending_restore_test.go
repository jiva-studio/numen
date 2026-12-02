package identity_test

import (
	"bytes"
	"errors"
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
	for _, mark := range []identity.Mark{{}, {Length: 7, Head: [16]byte{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16}}} {
		pending := newPendingRestore(t, mark)

		parsed, err := identity.ParsePendingRestore(pending.Bytes())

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

func TestParsePendingRestore_RefusesBytesThatAreNotOne(t *testing.T) {
	t.Parallel()
	good := newPendingRestore(t, identity.Mark{}).Bytes()
	cases := map[string][]byte{
		"cut short":       good[:len(good)-1],
		"bytes after":     append(append([]byte(nil), good...), 0),
		"another version": append([]byte{0x7f}, good[1:]...),
		"empty":           nil,
	}
	for name, raw := range cases {
		if _, err := identity.ParsePendingRestore(raw); err == nil {
			t.Errorf("%s: parsed without an error", name)
		}
	}
	if _, err := identity.ParsePendingRestore(cases["another version"]); !errors.Is(err, identity.ErrUnsupportedVersion) {
		t.Errorf("another version: error = %v, want ErrUnsupportedVersion", err)
	}
}
