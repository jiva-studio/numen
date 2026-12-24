package service

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/clock/clocktest"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/contracts/collection"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/hostcall"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/server"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/ports"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/usecase/archive"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/wire/chatwire"
)

func TestCollectionReadRequiresTheHostAndMatchingVault(t *testing.T) {
	const token = "history-test"
	vaults := archive.NewVaults(func(string) ports.Records {
		t.Fatal("collection read opened a vault")
		return nil
	}, &clocktest.Fake{})
	handler, err := server.NewLinkedHandler(map[string]string{hostcall.PluginTokenEnv: token}, func(s *server.Server) error {
		h := &histories{vaults: vaults, retention: deviceRetention{}}
		s.RegisterAuthenticated(http.MethodPost+" "+collection.Path, http.HandlerFunc(h.readSources))
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		authorization, vault string
		status               int
	}{
		{"", "writing", http.StatusUnauthorized},
		{"Bearer " + token, "", http.StatusForbidden},
		{"Bearer " + token, "another", http.StatusForbidden},
		{"Bearer " + token, "writing", http.StatusPreconditionFailed},
	} {
		body := `{"vaultId":"writing","locators":[{"hash":"` + strings.Repeat("a", 64) + `"}]}`
		req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, collection.Path, strings.NewReader(body))
		req.Header.Set("Authorization", tc.authorization)
		req.Header.Set("Numen-Vault", tc.vault)
		answer := httptest.NewRecorder()
		handler.ServeHTTP(answer, req)
		if answer.Code != tc.status {
			t.Fatalf("vault %q: status %d", tc.vault, answer.Code)
		}
	}
}

func TestCollectionReadRejectsNoncanonicalDigests(t *testing.T) {
	for _, hash := range []string{"", strings.Repeat("a", 63), strings.Repeat("A", 64), strings.Repeat("z", 64)} {
		if _, ok := chatwire.ReadLocator(collection.Locator{Hash: hash}); ok {
			t.Fatalf("accepted %q", hash)
		}
	}
}
