package client_test

import (
	"bytes"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/shared/accountprotocol"
	accountclient "github.com/jiva-studio/numen/libs/shared/accountprotocol/client"
	"github.com/jiva-studio/numen/libs/shared/accountprotocol/signintest"
)

func acceptEverySignature([]byte, []byte, []byte) bool { return true }

func TestGetChallengeReturnsTheExpiryOfTheServer(t *testing.T) {
	t.Parallel()
	server := signintest.NewServer(t, getNoon, acceptEverySignature, "session-1")

	challenge, err := accountclient.NewSignInClient(server.URL, http.DefaultClient, getNoon).GetChallenge(t.Context(), bytes.Repeat([]byte{3}, 32))
	if err != nil {
		t.Fatal(err)
	}

	if want := getNoon().Add(time.Minute); !challenge.ExpiresAt.Equal(want) {
		t.Errorf("challenge expires at %s, want %s", challenge.ExpiresAt, want)
	}
}

func TestGetChallenge_RejectsAChallengeThatNamesAnotherServer(t *testing.T) {
	t.Parallel()
	server := signintest.NewServer(t, getNoon, acceptEverySignature, "session-1")
	dialed := strings.Replace(server.URL, "127.0.0.1", "localhost", 1)

	_, err := accountclient.NewSignInClient(dialed, http.DefaultClient, getNoon).GetChallenge(t.Context(), bytes.Repeat([]byte{3}, 32))

	if !errors.Is(err, accountprotocol.ErrAudienceMismatch) {
		t.Errorf("GetChallenge from %s of a challenge for %s = %v, want ErrAudienceMismatch", dialed, server.URL, err)
	}
}

func TestSignInReturnsTheExpiryOfTheSession(t *testing.T) {
	t.Parallel()
	server := signintest.NewServer(t, getNoon, acceptEverySignature, "session-1")
	signIn := accountclient.NewSignInClient(server.URL, http.DefaultClient, getNoon)
	key := bytes.Repeat([]byte{3}, 32)
	challenge, err := signIn.GetChallenge(t.Context(), key)
	if err != nil {
		t.Fatal(err)
	}

	session, err := signIn.SignIn(t.Context(), accountclient.Proof{ChallengeID: challenge.ID, DeviceSignKey: key, Signature: bytes.Repeat([]byte{8}, 64)})
	if err != nil {
		t.Fatal(err)
	}

	if want := getNoon().Add(signintest.SessionLifetime); session.Token != "session-1" || !session.ExpiresAt.Equal(want) {
		t.Errorf("session = %+v, want session-1 until %s", session, want)
	}
}
