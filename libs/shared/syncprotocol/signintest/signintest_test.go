package signintest_test

import (
	"bytes"
	"crypto/ed25519"
	"errors"
	"net/http"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/shared/syncprotocol"
	"github.com/jiva-studio/numen/libs/shared/syncprotocol/client"
	"github.com/jiva-studio/numen/libs/shared/syncprotocol/signintest"
)

func TestTheServerOpensASessionForAVerifiedSignatureAndHandsOutTheTokensInOrder(t *testing.T) {
	public, private, err := ed25519.GenerateKey(bytes.NewReader(bytes.Repeat([]byte{3}, 64)))
	if err != nil {
		t.Fatal(err)
	}
	server := signintest.NewServer(t, func(key, message, signature []byte) bool {
		return ed25519.Verify(key, message, signature)
	}, "session-1", "session-2")
	signIn := client.NewSignInClient(server.URL, http.DefaultClient, time.Now)

	var tokens []string
	for range 3 {
		challenge, err := signIn.GetChallenge(t.Context(), public)
		if err != nil {
			t.Fatal(err)
		}
		opened, err := signIn.SignIn(t.Context(), client.Proof{ChallengeID: challenge.ID, DeviceSignKey: public, Signature: ed25519.Sign(private, challenge.Message)})
		if err != nil {
			t.Fatal(err)
		}
		tokens = append(tokens, opened.Token)
	}

	if tokens[0] != "session-1" || tokens[1] != "session-2" || tokens[2] != "session-2" || server.CountSignIns() != 3 {
		t.Errorf("tokens %v after %d sign-ins, want session-1, then session-2 twice", tokens, server.CountSignIns())
	}
}

func TestTheServerRefusesASignatureItDoesNotVerifyAndAChallengeUsedTwice(t *testing.T) {
	public := bytes.Repeat([]byte{5}, ed25519.PublicKeySize)
	var isAccepted atomic.Bool
	server := signintest.NewServer(t, func([]byte, []byte, []byte) bool { return isAccepted.Load() }, "session-1")
	signIn := client.NewSignInClient(server.URL, http.DefaultClient, time.Now)
	challenge, err := signIn.GetChallenge(t.Context(), public)
	if err != nil {
		t.Fatal(err)
	}
	proof := client.Proof{ChallengeID: challenge.ID, DeviceSignKey: public, Signature: make([]byte, ed25519.SignatureSize)}

	_, refused := signIn.SignIn(t.Context(), proof)
	isAccepted.Store(true)
	_, reused := signIn.SignIn(t.Context(), proof)

	if !errors.Is(refused, syncprotocol.ErrUnauthenticated) || !errors.Is(reused, syncprotocol.ErrUnauthenticated) || server.CountSignIns() != 0 {
		t.Errorf("errors %v and %v after %d sign-ins, want both refused", refused, reused, server.CountSignIns())
	}
}
