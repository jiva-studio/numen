package signinserver_test

import (
	"bytes"
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/shared/accountprotocol/signintest"
	"github.com/jiva-studio/numen/plugins/connections-compute/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/connections-compute/backend/internal/adapter/signinserver"
)

func getNoon() time.Time { return time.Date(2026, time.December, 17, 12, 0, 0, 0, time.UTC) }

func TestASignInTheServerRefusesIsErrUnauthenticated(t *testing.T) {
	signIn := signintest.NewServer(t, getNoon, func([]byte, []byte, []byte) bool { return false }, "session-1")
	server := signinserver.New(func() string { return signIn.URL }, http.DefaultClient, getNoon)
	key := bytes.Repeat([]byte{9}, 32)
	challenge, err := server.GetChallenge(t.Context(), key)
	if err != nil {
		t.Fatal(err)
	}

	_, err = server.SignIn(t.Context(), session.Proof{ChallengeID: challenge.ID, DeviceSignKey: key, Signature: make([]byte, 64)})

	if !errors.Is(err, session.ErrUnauthenticated) {
		t.Errorf("err = %v, want ErrUnauthenticated", err)
	}
}

func TestAnAddressInClearTextToAnotherHostIsNotAskedForAChallenge(t *testing.T) {
	server := signinserver.New(func() string { return "http://sync.example.org" }, http.DefaultClient, getNoon)

	if _, err := server.GetChallenge(t.Context(), bytes.Repeat([]byte{9}, 32)); !errors.Is(err, session.ErrInsecureAddress) {
		t.Errorf("err = %v, want ErrInsecureAddress", err)
	}
}
