package service_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/server"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/server/servertest"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/api"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/internal/vaulttest"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/service"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/wire/rpcwire"
)

const mountToken = "mount-token"

func newMountedHandler(t *testing.T, notes map[string]string) http.Handler {
	t.Helper()
	env := vaulttest.New(t, notes)
	backend := service.New(service.Config{GetVault: vaulttest.NewVaults(env.Host), Store: vaulttest.NewFolders(env.Host), Now: vaulttest.NewClock()})
	handler, err := servertest.NewHandler(map[string]string{"NUMEN_PLUGIN_TOKEN": mountToken}, backend.Mount)
	if err != nil {
		t.Fatal(err)
	}
	return handler
}

func postMethod(t *testing.T, handler http.Handler, method, body, token string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/"+service.ServiceName+"/"+method, strings.NewReader(body))
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	recorded := httptest.NewRecorder()
	handler.ServeHTTP(recorded, req)
	return recorded
}

func TestTheServiceAnswersAMethodAsJSON(t *testing.T) {
	handler := newMountedHandler(t, map[string]string{"Animals.md": threeCards})

	recorded := postMethod(t, handler, "ReadDeck", `{"path":"Animals.md"}`, mountToken)

	if recorded.Code != http.StatusOK {
		t.Fatalf("status %d: %s", recorded.Code, recorded.Body)
	}
	var response api.ReadDeckResponse
	if err := json.Unmarshal(recorded.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if response.Deck == nil || len(response.Deck.Cards) != 3 {
		t.Fatalf("response %s", recorded.Body)
	}
	if response.At == nil || response.At.Mtime == 0 {
		t.Errorf("the response names no version of the file: %s", recorded.Body)
	}
}

func TestTheServiceAnswersACollectionAsAnArray(t *testing.T) {
	handler := newMountedHandler(t, map[string]string{})

	recorded := postMethod(t, handler, "ListPresets", `{}`, mountToken)

	if !strings.Contains(recorded.Body.String(), `"presets":[]`) {
		t.Errorf("response %s", recorded.Body)
	}
}

func TestAServiceWithoutANameIsNotMounted(t *testing.T) {
	env := vaulttest.New(t, nil)
	backend := service.New(service.Config{GetVault: vaulttest.NewVaults(env.Host), Store: vaulttest.NewFolders(env.Host), Now: vaulttest.NewClock()})

	_, err := servertest.NewHandler(map[string]string{"NUMEN_PLUGIN_TOKEN": mountToken}, func(s *server.Server) error {
		return rpcwire.Mount(s.NewAPI(""), backend.Handlers())
	})
	if err == nil {
		t.Error("the service is mounted under an empty name")
	}
}

func TestTheServiceRejectsARequestWithoutTheHostToken(t *testing.T) {
	handler := newMountedHandler(t, map[string]string{})

	if recorded := postMethod(t, handler, "ListPresets", `{}`, ""); recorded.Code == http.StatusOK {
		t.Errorf("status %d without a token", recorded.Code)
	}
}

func TestTheServiceAnswersAFailureWithItsCode(t *testing.T) {
	handler := newMountedHandler(t, map[string]string{})

	recorded := postMethod(t, handler, "StartSession", `{"vault":"nothing"}`, mountToken)

	if recorded.Code != http.StatusNotFound || !strings.Contains(recorded.Body.String(), `"code":"not_found"`) {
		t.Errorf("status %d: %s", recorded.Code, recorded.Body)
	}
}
