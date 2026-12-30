package signintest_test

import (
	"bytes"
	"crypto/ed25519"
	"errors"
	"net/http"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/shared/accountprotocol"
	"github.com/jiva-studio/numen/libs/shared/accountprotocol/client"
	"github.com/jiva-studio/numen/libs/shared/accountprotocol/signintest"
)

func getNoon() time.Time { return time.Date(2026, time.December, 17, 12, 0, 0, 0, time.UTC) }

func TestTheServerOpensASessionForAVerifiedSignatureWithTheTokensInOrder(t *testing.T) {
	public, private, err := ed25519.GenerateKey(bytes.NewReader(bytes.Repeat([]byte{3}, 64)))
	if err != nil {
		t.Fatal(err)
	}
	server := signintest.NewServer(t, getNoon, func(key, message, signature []byte) bool {
		return ed25519.Verify(key, message, signature)
	}, "session-1", "session-2")
	signIn := client.NewSignInClient(server.URL, http.DefaultClient, getNoon)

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
	server := signintest.NewServer(t, getNoon, func([]byte, []byte, []byte) bool { return isAccepted.Load() }, "session-1")
	signIn := client.NewSignInClient(server.URL, http.DefaultClient, getNoon)
	challenge, err := signIn.GetChallenge(t.Context(), public)
	if err != nil {
		t.Fatal(err)
	}
	proof := client.Proof{ChallengeID: challenge.ID, DeviceSignKey: public, Signature: make([]byte, ed25519.SignatureSize)}

	_, refused := signIn.SignIn(t.Context(), proof)
	isAccepted.Store(true)
	_, reused := signIn.SignIn(t.Context(), proof)

	if !errors.Is(refused, accountprotocol.ErrUnauthenticated) || !errors.Is(reused, accountprotocol.ErrUnauthenticated) || server.CountSignIns() != 0 {
		t.Errorf("errors %v and %v after %d sign-ins, want both refused", refused, reused, server.CountSignIns())
	}
}

func TestTheServerRefusesAChallengeThatExpired(t *testing.T) {
	public := bytes.Repeat([]byte{5}, ed25519.PublicKeySize)
	var minutes atomic.Int64
	now := func() time.Time { return getNoon().Add(time.Duration(minutes.Load()) * time.Minute) }
	server := signintest.NewServer(t, now, func([]byte, []byte, []byte) bool { return true }, "session-1")
	signIn := client.NewSignInClient(server.URL, http.DefaultClient, getNoon)
	expiring, err := signIn.GetChallenge(t.Context(), public)
	if err != nil {
		t.Fatal(err)
	}
	fresh, err := signIn.GetChallenge(t.Context(), public)
	if err != nil {
		t.Fatal(err)
	}

	minutes.Store(2)
	_, expired := signIn.SignIn(t.Context(), client.Proof{ChallengeID: expiring.ID, DeviceSignKey: public, Signature: make([]byte, ed25519.SignatureSize)})
	minutes.Store(0)
	_, err = signIn.SignIn(t.Context(), client.Proof{ChallengeID: fresh.ID, DeviceSignKey: public, Signature: make([]byte, ed25519.SignatureSize)})

	if !errors.Is(expired, accountprotocol.ErrUnauthenticated) || err != nil || server.CountSignIns() != 1 {
		t.Errorf("errors %v and %v after %d sign-ins, want the expired challenge refused and the fresh one accepted", expired, err, server.CountSignIns())
	}
}

func TestTheServerRefusesADeletedAccountUntilASignInOpensItAgain(t *testing.T) {
	public, private, err := ed25519.GenerateKey(bytes.NewReader(bytes.Repeat([]byte{3}, 64)))
	if err != nil {
		t.Fatal(err)
	}
	server := signintest.NewServer(t, getNoon, func(key, message, signature []byte) bool {
		return ed25519.Verify(key, message, signature)
	}, "session-1")
	server.DeleteAccount()
	signIn := client.NewSignInClient(server.URL, http.DefaultClient, getNoon)

	var errs []error
	for _, isReopening := range []bool{false, true, false} {
		challenge, err := signIn.GetChallenge(t.Context(), public)
		if err != nil {
			t.Fatal(err)
		}
		_, err = signIn.SignIn(t.Context(), client.Proof{
			ChallengeID: challenge.ID, DeviceSignKey: public, Signature: ed25519.Sign(private, challenge.Message), IsReopening: isReopening,
		})
		errs = append(errs, err)
	}

	if !errors.Is(errs[0], accountprotocol.ErrAccountDeleted) || errs[1] != nil || errs[2] != nil || server.CountReopenings() != 1 {
		t.Errorf("sign-ins ended with %v after %d reopenings, want the first refused as deleted and the account opened once", errs, server.CountReopenings())
	}
}
