package hostendpoint

import (
	"context"
	"errors"
	"fmt"
	"github.com/jiva-studio/numen/libs/core/kernel/adapter/plugin/hostendpoint/connections"
	vaultapi "github.com/jiva-studio/numen/libs/core/kernel/adapter/plugin/hostendpoint/vault"
	"net/http"
	"slices"
	"sync"
	"testing"
	"time"

	"connectrpc.com/connect"

	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
	"github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1/numenv1connect"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/transport"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

// callers is a host that resolves the plugins registered with it and
// with the calls on models it was given.
type callers struct {
	mu         sync.Mutex
	plugins    map[string]string
	allowed    map[string]bool
	modelCalls ModelCalls
	rowLists   RowLists
	checked    []string
	vault      *vaultapi.Access
	texts      TextVersions
	search     *SearchAccess
	work       WorkQueue
	window     WindowControl
	list       vaultapi.List
	granted    []string
	confined   bool
	tools      PluginTools
	acquired   map[string]int
	releases   chan string
	audio      AudioReads
}

func (c *callers) GetPluginIDByToken(token string) (string, bool) {
	id, found := c.plugins[token]
	return id, found && token != ""
}

func (c *callers) CheckPluginPermission(pluginID, permission string) error {
	c.mu.Lock()
	c.checked = append(c.checked, pluginID+" "+permission)
	c.mu.Unlock()
	if !c.allowed[pluginID] {
		return plugin.ErrPermissionDenied
	}
	if c.confined && !slices.Contains(c.granted, permission) {
		return plugin.ErrPermissionDenied
	}
	return nil
}

func (c *callers) over(list vaultapi.List, granted ...string) Callers {
	c.list, c.granted, c.confined = list, granted, true
	return c.asCallers()
}

func (c *callers) asCallers() Callers {
	lent := NewServices(func() Lent {
		return Lent{
			ModelCalls: c.modelCalls, RowLists: c.rowLists, Vault: c.vault, Texts: c.texts, Search: c.search, Work: c.work,
			Window: c.window, VaultList: c.list, Audio: c.audio,
		}
	})
	return Callers{
		Activation: c, Lent: lent,
		GetTools: func() PluginTools { return c.tools },
	}
}

func capability[T any](fake any) T {
	found, isFound := fake.(T)
	if !isFound {
		var none T
		return none
	}
	return found
}

type fakeStorage struct {
	vaultapi.StoreOpener
	vaultapi.CacheStore
}

func vaultOf(fake any) *vaultapi.Access {
	return &vaultapi.Access{
		Notes: capability[vaultapi.NoteLookup](fake), Frontmatter: capability[vaultapi.FrontmatterLookup](fake),
		FileChanges: capability[vaultapi.FileChangeLookup](fake),
		Links:       capability[vaultapi.LinkLookup](fake),
		Files:       capability[vaultapi.FileReader](fake), Writer: capability[vaultapi.FileWriter](fake),
		Arranger: capability[vaultapi.Arranger](fake), LinkEditor: capability[vaultapi.LinkEditor](fake),
		Watch: capability[vaultapi.Watch](fake), Switch: capability[vaultapi.Switch](fake),
		Storage: fakeStorage{StoreOpener: capability[vaultapi.StoreOpener](fake), CacheStore: capability[vaultapi.CacheStore](fake)},
	}
}

func searchOf(fake any) *SearchAccess {
	if fake == nil {
		return nil
	}
	return &SearchAccess{
		SearchIndex: capability[SearchIndex](fake), TextSearch: capability[TextSearch](fake),
		SearchFloors: capability[SearchFloors](fake),
	}
}

func (c *callers) AcquireOwn(pluginID, _ string, _ plugin.Holder) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.acquired == nil {
		c.acquired = map[string]int{}
	}
	c.acquired[pluginID]++
	return true
}

func (c *callers) ReleaseOwn(pluginID, _ string, _ plugin.Holder) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.acquired[pluginID]--
	if c.releases != nil {
		c.releases <- pluginID
	}
}

func (c *callers) getAcquireCount(pluginID string) int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.acquired[pluginID]
}

func newCallers() *callers {
	return &callers{
		plugins: map[string]string{"token-a": "md.numen.a", "token-b": "md.numen.b", "token-c": "md.numen.c"},
		allowed: map[string]bool{"md.numen.a": true, "md.numen.c": true},
	}
}

func checkHostCodes(t *testing.T, want connect.Code, results map[string]error) {
	t.Helper()
	for method, err := range results {
		if connect.CodeOf(err) != want {
			t.Errorf("%s: error = %v, want %s", method, err, want)
		}
	}
}

func readCode(t *testing.T, err error) connect.Code {
	t.Helper()
	var failure *connect.Error
	if !errors.As(err, &failure) {
		t.Fatalf("error %v is not a status", err)
	}
	return failure.Code()
}

func TestAHeaderThatIsNoBearerTokenIsRefused(t *testing.T) {
	fakeCallers := newCallers()
	endpoint := &Endpoint{callers: fakeCallers.asCallers()}
	for _, header := range []string{"", "token-a", "Basic token-a", "bearer token-a"} {
		if _, err := endpoint.Authenticate(header); readCode(t, err) != connect.CodeUnauthenticated {
			t.Errorf("header %q was accepted", header)
		}
	}
}

func TestHostEndpointRegistersStoreCollectionAndTools(t *testing.T) {
	host := newCallers()
	host.tools = &recordedTools{}
	endpoint, err := Open(t.Context(), Address, host.asCallers(), AccountCalls{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := endpoint.Close(context.WithoutCancel(t.Context())); err != nil {
			t.Error(err)
		}
	})
	url := fmt.Sprintf("http://127.0.0.1:%d", endpoint.GetPort())
	auth := connect.WithInterceptors(transport.CreateAuthInterceptor("token-a"))
	store := numenv1connect.NewHostStoreServiceClient(http.DefaultClient, url, auth)
	collections := numenv1connect.NewHostCollectionServiceClient(http.DefaultClient, url, auth)
	tools := numenv1connect.NewHostToolServiceClient(http.DefaultClient, url, auth)
	reply, err := store.ListStoreFiles(t.Context(), connect.NewRequest(&v1.ListStoreFilesRequest{}))
	if err != nil || reply.Msg.GetError() != v1.ErrorCode_ERROR_CODE_NO_VAULT {
		t.Errorf("store = %v, %v, want NO_VAULT", reply, err)
	}
	if _, err := collections.SetCollectionEnabled(t.Context(), connect.NewRequest(&v1.SetCollectionEnabledRequest{})); connect.CodeOf(err) != connect.CodePermissionDenied {
		t.Errorf("collections = %v, want permission denied", err)
	}
	if _, err := tools.ReportToolsChanged(t.Context(), connect.NewRequest(&v1.ReportToolsChangedRequest{})); err != nil {
		t.Errorf("tools = %v, want success", err)
	}
}

// The endpoint binds the loopback interface and responds for a token.
func TestHostEndpoint_BindsLoopbackAndServes(t *testing.T) {
	fakeCallers := newCallers()
	fakeCallers.modelCalls = &scriptedCalls{done: "ok"}
	endpoint, err := Open(t.Context(), Address, fakeCallers.asCallers(), AccountCalls{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := endpoint.Close(context.WithoutCancel(t.Context())); err != nil {
			t.Error(err)
		}
	})
	if endpoint.server.ReadHeaderTimeout != 10*time.Second {
		t.Errorf("header timeout = %v, want 10s", endpoint.server.ReadHeaderTimeout)
	}
	if endpoint.GetPort() <= 0 {
		t.Fatalf("port = %d", endpoint.GetPort())
	}

	client := numenv1connect.NewConnectionCallServiceClient(http.DefaultClient,
		fmt.Sprintf("http://127.0.0.1:%d", endpoint.GetPort()),
		connect.WithInterceptors(transport.CreateAuthInterceptor("token-a")))
	request := &v1.ConnectionCallServiceCallRequest{Operation: "llm.complete", Payload: []byte("u")}
	got, err := call(t.Context(), client, request)
	if err != nil || string(got.done) != "ok" {
		t.Fatalf("answered %+v, %v", got, err)
	}

	if err := endpoint.Close(t.Context()); err != nil {
		t.Fatal(err)
	}
	if _, err := call(t.Context(), client, request); err == nil {
		t.Error("a closed endpoint answered")
	}
}

type manifestPolicy struct{}

func (manifestPolicy) IsTakingFile(pluginID, path string, _ []domain.NoteType) bool {
	return pluginID == "md.numen.a" && path == "book.epub"
}

func (manifestPolicy) IsVaultProvider(pluginID string) bool { return pluginID == "md.numen.b" }
func (manifestPolicy) IsCollectionProvider(string) bool     { return false }

func TestHostManifestDefaultsAndPluginSpecificChecks(t *testing.T) {
	endpoint := &Endpoint{callers: newCallers().asCallers()}
	if !endpoint.IsTakingFile("md.numen.a", "book.epub", nil) || endpoint.IsVaultProvider("md.numen.b") {
		t.Error("host without manifests must accept files and offer no vault provider")
	}
	endpoint.callers.Manifests = manifestPolicy{}
	if !endpoint.IsTakingFile("md.numen.a", "book.epub", nil) || endpoint.IsTakingFile("md.numen.b", "book.epub", nil) {
		t.Error("only md.numen.a accepts book.epub")
	}
	if endpoint.IsVaultProvider("md.numen.a") || !endpoint.IsVaultProvider("md.numen.b") {
		t.Error("only md.numen.b provides a vault")
	}
}

func TestHostEndpointClosePropagatesServeError(t *testing.T) {
	failure := errors.New("serve failure")
	results := make(chan error, 1)
	results <- failure
	close(results)
	endpoint := &Endpoint{
		server:      &http.Server{ReadHeaderTimeout: time.Second},
		serveResult: results, connections: connections.NewTracker(),
	}
	if err := endpoint.Close(t.Context()); !errors.Is(err, failure) {
		t.Errorf("close = %v, want serve failure", err)
	}
}

func TestHostEndpointAddressErrorsPreserveCause(t *testing.T) {
	if err := checkLoopback("127.0.0.1"); err == nil || errors.Unwrap(err) == nil {
		t.Errorf("missing port: error = %v, want wrapped address error", err)
	}
	for _, address := range []string{"localhost:0", "0.0.0.0:0"} {
		if err := checkLoopback(address); !errors.Is(err, errNotLoopback) {
			t.Errorf("%s: error = %v, want loopback error", address, err)
		}
	}
}

func TestOpenRejectsAnAddressThatIsNotLoopback(t *testing.T) {
	for _, address := range []string{":0", "0.0.0.0:0", "[::]:0", "localhost:0", "192.168.1.5:0", "127.0.0.1", ""} {
		endpoint, err := Open(t.Context(), address, newCallers().asCallers(), AccountCalls{})
		if err == nil {
			if closeErr := endpoint.Close(t.Context()); closeErr != nil {
				t.Error(closeErr)
			}
			t.Errorf("address %q was bound", address)
		}
	}
	if Address != "127.0.0.1:0" {
		t.Errorf("a host listens on %q by default", Address)
	}
}
