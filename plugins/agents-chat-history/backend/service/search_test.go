package service

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/clock/clocktest"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/hostcall"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/server"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/api"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/ports"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/usecase/archive"
)

func TestSearchRequiresTheAuthenticatedWindowAndItsVault(t *testing.T) {
	const token = "history-test"
	opens := 0
	vaults := archive.NewVaults(func(string) ports.Records {
		opens++
		return nil
	}, &clocktest.Fake{})
	handler, err := server.NewLinkedHandler(map[string]string{hostcall.PluginTokenEnv: token}, func(s *server.Server) error {
		methods := s.NewAPI(api.Service)
		server.Handle(methods, api.MethodSearchChats, (&histories{vaults: vaults}).searchChats)
		return methods.Err()
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		authorization, vault string
		status               int
	}{
		{"", "writing", http.StatusUnauthorized},
		{"Bearer " + token, "", http.StatusPreconditionFailed},
		{"Bearer " + token, "another", http.StatusPreconditionFailed},
	} {
		req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/"+api.Service+"/"+api.MethodSearchChats,
			strings.NewReader(`{"vaultId":"writing","query":"wolves"}`))
		req.Header.Set("Authorization", tc.authorization)
		req.Header.Set("Numen-Vault", tc.vault)
		answer := httptest.NewRecorder()
		handler.ServeHTTP(answer, req)
		if answer.Code != tc.status || opens != 0 {
			t.Fatalf("vault %q: status %d, opened %d vaults", tc.vault, answer.Code, opens)
		}
	}
}
