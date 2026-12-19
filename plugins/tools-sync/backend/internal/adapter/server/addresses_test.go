package server_test

import (
	"bytes"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"testing"

	"github.com/jiva-studio/numen/libs/shared/accountprotocol"
	"github.com/jiva-studio/numen/libs/shared/accountprotocol/signintest"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/internal/adapter/server"
)

func TestAChallengeThatNamesAnotherServerIsRefusedAtTheSignInAddress(t *testing.T) {
	other := signintest.NewServer(t, getNoon, func(_, _, _ []byte) bool { return false }, "token")
	target, err := url.Parse(other.URL)
	if err != nil {
		t.Fatal(err)
	}
	front := httptest.NewServer(httputil.NewSingleHostReverseProxy(target))
	t.Cleanup(front.Close)
	signIn := server.New(server.Config{Address: front.URL, HTTP: &http.Client{}, Now: getNoon})

	_, err = signIn.GetChallenge(t.Context(), make([]byte, 32))

	if !errors.Is(err, accountprotocol.ErrAudienceMismatch) {
		t.Errorf("GetChallenge = %v, want ErrAudienceMismatch", err)
	}
}

func TestTheChallengeThatDeletesAVaultComesFromTheSignInServer(t *testing.T) {
	account := signintest.NewServer(t, getNoon, func(_, _, _ []byte) bool { return false }, "token")
	signIn := server.New(server.Config{Address: account.URL, HTTP: &http.Client{}, Now: getNoon})
	vault := bytes.Repeat([]byte{5}, 16)

	challenge, err := signIn.GetVaultDeleteChallenge(t.Context(), bytes.Repeat([]byte{3}, 32), vault)
	if err != nil {
		t.Fatal(err)
	}

	if !bytes.HasPrefix(challenge.Message, []byte("numen-sync/vault-delete/v1")) || !bytes.Contains(challenge.Message, []byte(account.URL)) {
		t.Errorf("message = %q, want the vault deletion of the sign-in server", challenge.Message)
	}
}
