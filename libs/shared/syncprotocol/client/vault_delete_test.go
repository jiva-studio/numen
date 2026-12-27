package client_test

import (
	"bytes"
	"encoding/binary"
	"net/http"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/shared/accountprotocol"
	accountclient "github.com/jiva-studio/numen/libs/shared/accountprotocol/client"
	"github.com/jiva-studio/numen/libs/shared/accountprotocol/signintest"
	syncclient "github.com/jiva-studio/numen/libs/shared/syncprotocol/client"
)

func getNoon() time.Time { return time.Date(2026, time.December, 3, 12, 0, 0, 0, time.UTC) }

func TestGetVaultDeleteChallengeReturnsTheVaultMessageOfTheAccountServer(t *testing.T) {
	t.Parallel()
	account := signintest.NewServer(t, getNoon, func(_, _, _ []byte) bool { return false }, "token")
	key, vault := bytes.Repeat([]byte{3}, 32), bytes.Repeat([]byte{5}, 16)

	challenge, err := syncclient.GetVaultDeleteChallenge(t.Context(), accountclient.NewSignInClient(account.URL, &http.Client{}, getNoon), key, vault)
	if err != nil {
		t.Fatal(err)
	}

	if !bytes.HasPrefix(challenge.Message, []byte("numen-sync/vault-delete/v1\x00")) {
		t.Errorf("message = %q, want the label of a vault deletion first", challenge.Message)
	}
	tail := append(append(append([]byte{}, key...), vault...), binary.BigEndian.AppendUint32(nil, accountprotocol.Version)...)
	if !bytes.HasSuffix(challenge.Message, tail) {
		t.Errorf("message = %x, want the key, the vault and the version last", challenge.Message)
	}
	if !bytes.Contains(challenge.Message, []byte(account.URL)) {
		t.Errorf("message = %q, want the audience of the account server", challenge.Message)
	}
}
