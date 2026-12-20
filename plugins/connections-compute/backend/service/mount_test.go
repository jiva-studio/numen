package service

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/command"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/contracts/llm"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/hostcall"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/server/servertest"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/tools"
	"github.com/jiva-studio/numen/libs/shared/netaddr/checkedint"
	"github.com/jiva-studio/numen/plugins/connections-compute/backend/usecase/feed"
	"github.com/jiva-studio/numen/plugins/connections-compute/backend/usecase/hostsettings"
)

const mountedToken = "plugin-token"

// mounted is the backend mounted on a server of the test, over a host that answers no call.
type mounted struct {
	app *App
	url string
}

func newMounted(t *testing.T) mounted {
	t.Helper()
	silentHost := httptest.NewServer(http.NotFoundHandler())
	t.Cleanup(silentHost.Close)
	port := silentHost.URL[strings.LastIndex(silentHost.URL, ":")+1:]
	app := NewApp()
	handler, err := servertest.NewHandler(map[string]string{hostcall.PluginTokenEnv: mountedToken, hostcall.HostPortEnv: port}, app.Mount)
	if err != nil {
		t.Fatal(err)
	}
	web := httptest.NewServer(handler)
	t.Cleanup(web.Close)
	return mounted{app: app, url: web.URL}
}

func (m mounted) configure(t *testing.T, values map[string]string) {
	t.Helper()
	if err := servertest.NewLifecycleClient(http.DefaultClient, m.url, mountedToken).Configure(t.Context(), values); err != nil {
		t.Fatal(err)
	}
}

// post sends the JSON body to the procedure as the host does, framed as a stream for a streaming procedure, and
// returns the answer.
func (m mounted) post(t *testing.T, procedure string, body any, isStream bool) []byte {
	t.Helper()
	message, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	contentType := "application/json"
	if isStream {
		framed := make([]byte, 5, 5+len(message))
		binary.BigEndian.PutUint32(framed[1:], checkedint.ClampUint32(len(message)))
		message, contentType = append(framed, message...), "application/connect+json"
	}
	request, err := http.NewRequestWithContext(t.Context(), http.MethodPost, m.url+procedure, bytes.NewReader(message))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Content-Type", contentType)
	request.Header.Set("Authorization", "Bearer "+mountedToken)
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := response.Body.Close(); err != nil {
			t.Error(err)
		}
	}()
	answer, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	if response.StatusCode != http.StatusOK {
		t.Fatalf("%s answered %d %q", procedure, response.StatusCode, answer)
	}
	return answer
}

func TestAnEventBeforeTheMountDoesNothing(t *testing.T) {
	if err := NewApp().HandleEvent(t.Context(), "onFilesChanged:lectures"); err != nil {
		t.Errorf("an event before the mount answered %v, want nothing done", err)
	}
}

func TestTheBackendIsNotMountedWithoutAHost(t *testing.T) {
	_, err := servertest.NewHandler(map[string]string{hostcall.PluginTokenEnv: mountedToken}, NewApp().Mount)

	if !errors.Is(err, hostcall.ErrNoHost) {
		t.Errorf("the mount without a host answered %v, want %v", err, hostcall.ErrNoHost)
	}
}

func TestTheMountedBackendServesTheConnectionTheCommandAndTheToolWithTheSettingsOfTheHost(t *testing.T) {
	m := newMounted(t)

	m.configure(t, map[string]string{
		hostsettings.SettingServer: "https://compute.example.org/", hostsettings.SettingSignInServer: "https://account.example.org",
		hostsettings.SettingOfferTranscriptionToAgent: "true", feed.SettingAutomatic: "true",
	})

	profile := m.post(t, "/numen.v1.ProviderService/Call", map[string]any{
		"operation": llm.OperationProfile, "call": map[string]any{"connectionId": "compute-1", "type": "numen-compute"},
	}, true)
	if !bytes.Contains(profile, []byte(`"done"`)) {
		t.Errorf("the profile was answered %q, want it done", profile)
	}
	items := m.post(t, "/numen.v1.PluginCommandService/ListCommandItems", map[string]any{"command": command.CreateText, "path": lecture}, false)
	if !bytes.Contains(items, []byte(`"title":"Numen Compute"`)) {
		t.Errorf("the command lists %q, want Numen Compute", items)
	}
	listing, err := tools.NewClient(hostcall.Endpoint{BaseURL: m.url, Token: mountedToken}).ListTools(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if names := listToolNames(listing); !slices.Equal(names, []string{"transcript_create"}) {
		t.Errorf("the tools are %q, want transcript_create as the settings offer it", names)
	}
	if err := m.app.HandleEvent(t.Context(), "onFilesChanged:lectures"); err == nil {
		t.Error("an event read the file changes of a host that answers no call")
	}
}

func listToolNames(listing tools.ToolList) []string {
	names := make([]string, 0, len(listing.Tools))
	for _, tool := range listing.Tools {
		names = append(names, tool.GetName())
	}
	return names
}
