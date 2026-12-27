package devicelink

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"slices"
	"strings"
	"testing"

	identitydomain "github.com/jiva-studio/numen/libs/core/kernel/domain/identity"
	identitylib "github.com/jiva-studio/numen/libs/shared/identity"
)

func TestJoinMessage_DecodesTheDeviceAndItsTrimmedName(t *testing.T) {
	device, err := identitylib.NewDeviceKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	pub := device.Public()

	encoded := encodeJoin(pub, "  Work Laptop  ")
	if len(encoded) == 0 || encoded[0] != messageJoin {
		t.Fatalf("encodeJoin = %v, want the prefix %d", encoded, messageJoin)
	}
	decoded, err := decodeJoin(encoded[1:])
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(decoded.device.Sign, pub.Sign) || decoded.device.Box != pub.Box || decoded.name != "Work Laptop" {
		t.Errorf("decodeJoin = %+v", decoded)
	}

	longest := strings.Repeat("a", identitydomain.MaxDeviceNameLength)
	decoded, err = decodeJoin(encodeJoin(pub, longest)[1:])
	if err != nil || decoded.name != longest {
		t.Errorf("decodeJoin of the longest name = (%q, %v)", decoded.name, err)
	}
}

func TestDecodeJoin_RejectsAMalformedBody(t *testing.T) {
	keys := make([]byte, ed25519.PublicKeySize+32)
	tooLong := binary.AppendUvarint(nil, identitydomain.MaxDeviceNameLength+1)
	tooLong = append(tooLong, bytes.Repeat([]byte{'a'}, identitydomain.MaxDeviceNameLength+1)...)
	for name, tail := range map[string][]byte{
		"no name":                        nil,
		"a length that overflows":        bytes.Repeat([]byte{0x80}, 12),
		"a length of another name":       {5, 'a', 'b'},
		"a name longer than the maximum": tooLong,
		"a name that is not UTF-8":       {2, 0xff, 0xfe},
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := decodeJoin(slices.Concat(keys, tail)); !errors.Is(err, errBadMessage) {
				t.Errorf("decodeJoin = %v, want errBadMessage", err)
			}
		})
	}
}

func TestGrantMessage_DecodesTheWrappedKeysAndTheChain(t *testing.T) {
	encoded := encodeGrant([]byte("wrap"), []byte("chain-bytes"))
	if encoded[0] != messageGrant {
		t.Fatalf("encodeGrant has the prefix %d, want %d", encoded[0], messageGrant)
	}
	wrapped, chain, err := decodeGrant(encoded[1:])
	if err != nil || string(wrapped) != "wrap" || string(chain) != "chain-bytes" {
		t.Errorf("decodeGrant = (%q, %q, %v)", wrapped, chain, err)
	}
	for _, body := range [][]byte{nil, {10, 'a', 'b'}} {
		if _, _, err := decodeGrant(body); !errors.Is(err, errBadMessage) {
			t.Errorf("decodeGrant(%v) = %v, want errBadMessage", body, err)
		}
	}
}

func TestDecodeRefuse_ReturnsEveryReason(t *testing.T) {
	for reason, code := range map[identitydomain.LinkReason]byte{
		identitydomain.LinkReasonDeclined:          1,
		identitydomain.LinkReasonDeviceHasIdentity: 2,
		identitydomain.LinkReasonStaleChain:        3,
		identitydomain.LinkReasonCanceled:          4,
	} {
		raw := encodeRefuse(reason)
		if len(raw) != 2 || raw[0] != messageRefuse || raw[1] != code {
			t.Fatalf("encodeRefuse(%q) = %v, want [%d %d]", reason, raw, messageRefuse, code)
		}
		if got := decodeRefuse(raw[1:]); got != reason {
			t.Errorf("decodeRefuse(%d) = %q, want %q", code, got, reason)
		}
	}
}

func TestDecodeRefuse_ReturnsInvalidForAnUnknownReason(t *testing.T) {
	for _, body := range [][]byte{nil, {99}} {
		if got := decodeRefuse(body); got != identitydomain.LinkReasonInvalid {
			t.Errorf("decodeRefuse(%v) = %q, want %q", body, got, identitydomain.LinkReasonInvalid)
		}
	}
	if raw := encodeRefuse(identitydomain.LinkReasonInvalid); raw[1] != 0 {
		t.Errorf("encodeRefuse of an unknown reason has the code %d, want 0", raw[1])
	}
}
