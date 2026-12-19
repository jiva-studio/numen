package server_test

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"connectrpc.com/connect"

	"github.com/jiva-studio/numen/libs/shared/accountprotocol"
	accountv1 "github.com/jiva-studio/numen/libs/shared/accountprotocol/gen/numen/account/v1"
	"github.com/jiva-studio/numen/libs/shared/accountprotocol/gen/numen/account/v1/accountv1connect"
	"github.com/jiva-studio/numen/libs/shared/accountprotocol/signintest"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/internal/adapter/server"
)

// otherAudience gives challenges that name the sync server, as a sign-in server that was asked for another's would.
type otherAudience struct {
	accountv1connect.UnimplementedSignInServiceHandler
}

func (otherAudience) GetChallenge(context.Context, *connect.Request[accountv1.GetChallengeRequest]) (*connect.Response[accountv1.GetChallengeResponse], error) {
	return connect.NewResponse(&accountv1.GetChallengeResponse{
		ChallengeId: bytes.Repeat([]byte{1}, 16), Nonce: bytes.Repeat([]byte{2}, 32), ExpiresAt: getNoon().Unix() + 60, Audience: "https://sync.example.test",
	}), nil
}

func TestAChallengeThatNamesTheSyncServerIsRefusedAtTheSignInAddress(t *testing.T) {
	mux := http.NewServeMux()
	mux.Handle(accountv1connect.NewSignInServiceHandler(otherAudience{}))
	served := httptest.NewServer(mux)
	t.Cleanup(served.Close)
	signIn := server.New(server.Config{Address: served.URL, HTTP: &http.Client{}, Now: getNoon})

	_, err := signIn.GetChallenge(t.Context(), make([]byte, 32))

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
