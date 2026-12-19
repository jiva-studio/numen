package accountprotocol_test

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"testing"

	"github.com/jiva-studio/numen/libs/shared/accountprotocol"
	accountv1 "github.com/jiva-studio/numen/libs/shared/accountprotocol/gen/numen/account/v1"
	"github.com/jiva-studio/numen/libs/shared/netaddr/checkedint"
)

func newChallenge() *accountv1.GetChallengeResponse {
	return &accountv1.GetChallengeResponse{
		ChallengeId: bytes.Repeat([]byte{1}, 16),
		Nonce:       bytes.Repeat([]byte{2}, 32),
		ExpiresAt:   1_795_000_000,
		Audience:    "https://account.numen.md",
	}
}

func TestGetSignInMessage_JoinsTheLabelAudienceNonceExpiryKeyAndVersionInTheFrozenOrder(t *testing.T) {
	t.Parallel()
	challenge := newChallenge()
	key := bytes.Repeat([]byte{3}, 32)

	got := accountprotocol.GetSignInMessage(challenge, key, 1)

	var want []byte
	want = append(want, "numen-sync/sign-in/v1"...)
	want = append(want, 0)
	want = binary.AppendUvarint(want, uint64(len(challenge.GetAudience())))
	want = append(want, challenge.GetAudience()...)
	want = append(want, challenge.GetNonce()...)
	want = binary.BigEndian.AppendUint64(want, checkedint.ConvertToUint64Bits(challenge.GetExpiresAt()))
	want = append(want, key...)
	want = binary.BigEndian.AppendUint32(want, 1)
	if !bytes.Equal(got, want) {
		t.Errorf("message = %x\nwant      %x", got, want)
	}
}

func TestGetSignInMessage_ChangesWithEveryFieldItCovers(t *testing.T) {
	t.Parallel()
	key := bytes.Repeat([]byte{3}, 32)
	base := accountprotocol.GetSignInMessage(newChallenge(), key, 1)

	for name, message := range map[string][]byte{
		"audience": accountprotocol.GetSignInMessage(withChallenge(func(c *accountv1.GetChallengeResponse) { c.Audience = "https://other.example" }), key, 1),
		"nonce":    accountprotocol.GetSignInMessage(withChallenge(func(c *accountv1.GetChallengeResponse) { c.Nonce[0] ^= 1 }), key, 1),
		"expiry":   accountprotocol.GetSignInMessage(withChallenge(func(c *accountv1.GetChallengeResponse) { c.ExpiresAt++ }), key, 1),
		"key":      accountprotocol.GetSignInMessage(newChallenge(), bytes.Repeat([]byte{4}, 32), 1),
		"version":  accountprotocol.GetSignInMessage(newChallenge(), key, 2),
	} {
		if bytes.Equal(message, base) {
			t.Errorf("a change of the %s leaves the message as it was", name)
		}
	}
}

func TestGetSignInMessage_IgnoresTheChallengeIDTheServerSendsBack(t *testing.T) {
	t.Parallel()
	key := bytes.Repeat([]byte{3}, 32)

	other := withChallenge(func(c *accountv1.GetChallengeResponse) { c.ChallengeId = bytes.Repeat([]byte{9}, 16) })

	if !bytes.Equal(accountprotocol.GetSignInMessage(newChallenge(), key, 1), accountprotocol.GetSignInMessage(other, key, 1)) {
		t.Error("the challenge id is part of the signed bytes, the spec leaves it out")
	}
}

func withChallenge(change func(*accountv1.GetChallengeResponse)) *accountv1.GetChallengeResponse {
	challenge := newChallenge()
	change(challenge)
	return challenge
}

func TestVersion_IsTwo(t *testing.T) {
	t.Parallel()
	if accountprotocol.Version != 2 {
		t.Errorf("Version = %d, want 2", accountprotocol.Version)
	}
	if accountprotocol.HeaderVersion != "Numen-Sync-Protocol" {
		t.Errorf("HeaderVersion = %q", accountprotocol.HeaderVersion)
	}
}

func TestGetAccountDeleteMessage_UsesItsOwnLabelSoASignInSignatureNeverDeletes(t *testing.T) {
	t.Parallel()
	challenge := newChallenge()
	key := bytes.Repeat([]byte{3}, 32)

	deleting := accountprotocol.GetAccountDeleteMessage(challenge, key, 1)
	signingIn := accountprotocol.GetSignInMessage(challenge, key, 1)

	if !bytes.HasPrefix(deleting, append([]byte("numen-sync/account-delete/v1"), 0)) {
		t.Errorf("message = %q, want the label numen-sync/account-delete/v1 first", deleting)
	}
	if bytes.Equal(deleting, signingIn) {
		t.Error("the delete message equals the sign-in message")
	}
	tail := len("numen-sync/account-delete/v1")
	if !bytes.Equal(deleting[tail:], signingIn[len("numen-sync/sign-in/v1"):]) {
		t.Error("the delete message differs from the sign-in message after the label")
	}
}

func TestGetChainReadMessage_ProducesTheFrozenBytes(t *testing.T) {
	t.Parallel()
	challenge := &accountv1.GetChallengeResponse{
		ChallengeId: bytes.Repeat([]byte{1}, 16), Nonce: bytes.Repeat([]byte{2}, 32),
		ExpiresAt: 1_795_000_000, Audience: "https://sync.numen.md",
	}
	want := decodeHex(t,
		"6e756d656e2d73796e632f636861696e2d726561642f7631001568747470733a2f2f73796e632e6e756d656e2e6d6402"+
			"02020202020202020202020202020202020202020202020202020202020202000000006afd86c0030303030303030303"+
			"030303030303030303030303030303030303030303030300000001")

	got := accountprotocol.GetChainReadMessage(challenge, bytes.Repeat([]byte{3}, 32), 1)

	if !bytes.Equal(got, want) {
		t.Errorf("message = %x\nwant      %x", got, want)
	}
}

func TestGetChainReadMessage_DiffersFromTheSignInMessageOfTheSameInputs(t *testing.T) {
	t.Parallel()
	key := bytes.Repeat([]byte{3}, 32)

	if bytes.Equal(accountprotocol.GetChainReadMessage(newChallenge(), key, 1), accountprotocol.GetSignInMessage(newChallenge(), key, 1)) {
		t.Error("a signature of a sign-in is also a signature of a chain read")
	}
}

func TestGetChainReadMessage_ChangesWithEveryFieldItCovers(t *testing.T) {
	t.Parallel()
	key := bytes.Repeat([]byte{3}, 32)
	base := accountprotocol.GetChainReadMessage(newChallenge(), key, 1)

	for name, message := range map[string][]byte{
		"audience": accountprotocol.GetChainReadMessage(withChallenge(func(c *accountv1.GetChallengeResponse) { c.Audience = "https://other.example" }), key, 1),
		"nonce":    accountprotocol.GetChainReadMessage(withChallenge(func(c *accountv1.GetChallengeResponse) { c.Nonce[0] ^= 1 }), key, 1),
		"expiry":   accountprotocol.GetChainReadMessage(withChallenge(func(c *accountv1.GetChallengeResponse) { c.ExpiresAt++ }), key, 1),
		"key":      accountprotocol.GetChainReadMessage(newChallenge(), bytes.Repeat([]byte{4}, 32), 1),
		"version":  accountprotocol.GetChainReadMessage(newChallenge(), key, 2),
	} {
		if bytes.Equal(message, base) {
			t.Errorf("a change of the %s leaves the message as it was", name)
		}
	}
}

func decodeHex(tb testing.TB, text string) []byte {
	tb.Helper()
	decoded, err := hex.DecodeString(text)
	if err != nil {
		tb.Fatal(err)
	}
	return decoded
}
