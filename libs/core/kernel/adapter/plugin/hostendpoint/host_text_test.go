package hostendpoint

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync"
	"testing"

	"connectrpc.com/connect"

	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
	"github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1/numenv1connect"

	"github.com/jiva-studio/numen/libs/shared/note/domain"

	vaultapi "github.com/jiva-studio/numen/libs/core/kernel/adapter/plugin/hostendpoint/vault"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/text"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/transport"
)

// memoryTexts keeps the versions the plugins put, by vault, and returns a version's text as its key.
type memoryTexts struct {
	mu       sync.Mutex
	versions map[domain.VaultID][]domain.TextVersion
}

func newMemoryTexts() *memoryTexts {
	return &memoryTexts{versions: map[domain.VaultID][]domain.TextVersion{}}
}

func (m *memoryTexts) PutVersion(_ context.Context, v domain.Vault, pluginID string, params plugin.TextPut) (domain.TextVersion, error) {
	if params.Key == "" || params.Kind == "" || params.InputHash == "" {
		return domain.TextVersion{}, text.ErrInvalidVersion
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	version := domain.TextVersion{
		Path: params.Path, PluginID: pluginID, Key: params.Key, Source: params.Source, Kind: params.Kind,
		InputHash: params.InputHash, IsPartial: params.IsPartial,
	}
	m.versions[v.ID] = append(m.versions[v.ID], version)
	return version, nil
}

func (m *memoryTexts) ListVersions(_ context.Context, v domain.Vault, path string) (plugin.TextVersionList, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var listing plugin.TextVersionList
	for _, one := range m.versions[v.ID] {
		if one.Path == path {
			listing.Versions = append(listing.Versions, one)
			listing.Live = one.GetID()
		}
	}
	return listing, nil
}

func (m *memoryTexts) ReadText(ctx context.Context, v domain.Vault, path string, id domain.TextVersionID, _ string) (plugin.TextPage, error) {
	listing, err := m.ListVersions(ctx, v, path)
	if err != nil {
		return plugin.TextPage{}, err
	}
	for _, one := range listing.Versions {
		if one.GetID() == id {
			return plugin.TextPage{Segments: []domain.TextSegment{{Text: one.Key, Selector: `{"page":3}`}}}, nil
		}
	}
	return plugin.TextPage{}, text.ErrNoText
}

func newTextClient(t *testing.T, fakeCallers *callers, token string) numenv1connect.HostTextServiceClient {
	t.Helper()
	endpoint := &Endpoint{callers: fakeCallers.asCallers()}
	mux := http.NewServeMux()
	mux.Handle(numenv1connect.NewHostTextServiceHandler(&textEndpoint{endpoint: endpoint}, endpoint.newPermissionOption()))
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	return numenv1connect.NewHostTextServiceClient(server.Client(), server.URL, connect.WithInterceptors(transport.CreateAuthInterceptor(token)))
}

type textFailure struct{ err error }

func (f textFailure) PutVersion(context.Context, domain.Vault, string, plugin.TextPut) (domain.TextVersion, error) {
	return domain.TextVersion{}, f.err
}
func (f textFailure) ListVersions(context.Context, domain.Vault, string) (plugin.TextVersionList, error) {
	return plugin.TextVersionList{}, f.err
}
func (f textFailure) ReadText(context.Context, domain.Vault, string, domain.TextVersionID, string) (plugin.TextPage, error) {
	return plugin.TextPage{}, f.err
}
func (f textFailure) ReadTextRange(context.Context, domain.Vault, string, domain.TextVersionID, int, int) (plugin.TextRange, error) {
	return plugin.TextRange{}, f.err
}

func TestTextServiceErrorsAndCancellation(t *testing.T) {
	fake := newCallers()
	fake.vault = vaultOf(newMemoryVault(nil))
	fake.texts = textFailure{err: errors.New("read failure")}
	endpoint := &textEndpoint{endpoint: &Endpoint{callers: fake.asCallers()}}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	for _, code := range []connect.Code{connect.CodeInternal, connect.CodeCanceled} {
		if code == connect.CodeCanceled {
			cancel()
		}
		_, put := endpoint.PutTextVersion(ctx, authorizeAsA(connect.NewRequest(&v1.PutTextVersionRequest{KeptSegmentCount: new(int64)})))
		_, list := endpoint.ListTextVersions(ctx, authorizeAsA(connect.NewRequest(&v1.ListTextVersionsRequest{})))
		_, page := endpoint.ReadText(ctx, authorizeAsA(connect.NewRequest(&v1.ReadTextRequest{})))
		_, span := endpoint.ReadText(ctx, authorizeAsA(connect.NewRequest(&v1.ReadTextRequest{Length: new(int64)})))
		checkHostCodes(t, code, map[string]error{"put": put, "list": list, "page": page, "range": span})
	}
}

func TestTextWritesRequireSegmentsOrExplicitCount(t *testing.T) {
	fake := newCallers()
	fake.vault = vaultOf(newMemoryVault(nil))
	fake.texts = newMemoryTexts()
	endpoint := &textEndpoint{endpoint: &Endpoint{callers: fake.asCallers()}}
	request := authorizeAsA(connect.NewRequest(&v1.PutTextVersionRequest{Path: "file.pdf", Key: "ocr", Kind: "recognition", InputHash: "f"}))
	result, err := endpoint.PutTextVersion(t.Context(), request)
	if err != nil || result.Msg.GetError() != v1.ErrorCode_ERROR_CODE_INVALID || result.Msg.GetVersion() != nil {
		t.Fatalf("missing segments = %v, %v, want invalid", result, err)
	}
	request.Msg.KeptSegmentCount = new(int64)
	result, err = endpoint.PutTextVersion(t.Context(), request)
	if err != nil || result.Msg.GetError() != 0 || result.Msg.GetVersion() == nil {
		t.Errorf("explicit count = %v, %v, want a version", result, err)
	}
}

func TestTextServiceAuthenticationAndVaultSelection(t *testing.T) {
	fake := newCallers()
	fake.texts = newMemoryTexts()
	fake.vault = vaultOf(newMemoryVault(nil))
	endpoint := &textEndpoint{endpoint: &Endpoint{callers: fake.asCallers()}}
	ctx := t.Context()
	_, put := endpoint.PutTextVersion(ctx, connect.NewRequest(&v1.PutTextVersionRequest{}))
	_, list := endpoint.ListTextVersions(ctx, connect.NewRequest(&v1.ListTextVersionsRequest{}))
	_, read := endpoint.ReadText(ctx, connect.NewRequest(&v1.ReadTextRequest{}))
	checkHostCodes(t, connect.CodeUnauthenticated, map[string]error{"put": put, "list": list, "read": read})
	req := authorizeAsA(connect.NewRequest(&v1.ReadTextRequest{}))
	req.Header().Set(vaultapi.Header, "missing")
	_, err := endpoint.ReadText(ctx, req)
	if connect.CodeOf(err) != connect.CodeNotFound {
		t.Errorf("missing vault: %v, want not found", err)
	}
}

func TestTextServiceWithoutTextOrOpenVault(t *testing.T) {
	fake := newCallers()
	endpoint := &textEndpoint{endpoint: &Endpoint{callers: fake.asCallers()}}
	header := authorizeAsA(connect.NewRequest(&v1.ReadTextRequest{})).Header()
	call, err := endpoint.begin(header)
	if err != nil || call.pluginID != "md.numen.a" || call.texts != nil {
		t.Fatalf("no texts: %v, %v", call, err)
	}
	fake.texts = newMemoryTexts()
	fake.vault = vaultOf(&memoryVault{})
	reply, err := endpoint.ReadText(t.Context(), authorizeAsA(connect.NewRequest(&v1.ReadTextRequest{})))
	if err != nil || reply.Msg.GetError() != v1.ErrorCode_ERROR_CODE_NO_VAULT {
		t.Errorf("closed vault: %v, %v, want NO_VAULT", reply, err)
	}
}

func TestHostEndpointSavesListsAndReadsVersions(t *testing.T) {
	ctx := t.Context()
	fakeCallers := newCallers()
	fakeCallers.vault = vaultOf(newMemoryVault(nil))
	fakeCallers.texts = newMemoryTexts()
	client := newTextClient(t, fakeCallers, "token-a")

	put, err := client.PutTextVersion(ctx, connect.NewRequest(&v1.PutTextVersionRequest{
		Path: "a.pdf", Key: "k", Kind: "recognition", InputHash: "f", Segments: []*v1.TextSegment{{Text: "A scanned page."}},
	}))
	if err != nil {
		t.Fatal(err)
	}
	if put.Msg.GetError() != v1.ErrorCode_ERROR_CODE_UNSPECIFIED || put.Msg.GetVersion().GetId() != "md.numen.a/k" ||
		put.Msg.GetVersion().GetPluginId() != "md.numen.a" {
		t.Fatalf("put answered %v, want the version recorded as the calling plugin's", put.Msg)
	}

	listed, err := client.ListTextVersions(ctx, connect.NewRequest(&v1.ListTextVersionsRequest{Path: "a.pdf"}))
	if err != nil {
		t.Fatal(err)
	}
	if len(listed.Msg.GetVersions()) != 1 || listed.Msg.GetLiveVersionId() != "md.numen.a/k" {
		t.Fatalf("listed %v", listed.Msg)
	}

	read, err := client.ReadText(ctx, connect.NewRequest(&v1.ReadTextRequest{Path: "a.pdf", VersionId: "md.numen.a/k"}))
	if err != nil {
		t.Fatal(err)
	}
	if segments := read.Msg.GetSegments(); len(segments) != 1 || segments[0].GetText() != "k" || segments[0].GetSelector() != `{"page":3}` {
		t.Fatalf("read %v", read.Msg)
	}
	missing, err := client.ReadText(ctx, connect.NewRequest(&v1.ReadTextRequest{Path: "a.pdf", VersionId: "x/y"}))
	if err != nil {
		t.Fatal(err)
	}
	if missing.Msg.GetError() != v1.ErrorCode_ERROR_CODE_NOT_FOUND {
		t.Fatalf("a version that is not there answered %v", missing.Msg)
	}
	if !slices.Contains(fakeCallers.checked, "md.numen.a vault:write") || !slices.Contains(fakeCallers.checked, "md.numen.a vault:read") {
		t.Fatalf("checked %v, want both permissions asked", fakeCallers.checked)
	}
}

func TestHostText_InvalidVersionReturnsErrorCode(t *testing.T) {
	fakeCallers := newCallers()
	fakeCallers.vault = vaultOf(newMemoryVault(nil))
	fakeCallers.texts = newMemoryTexts()
	res, err := newTextClient(t, fakeCallers, "token-a").PutTextVersion(t.Context(), connect.NewRequest(&v1.PutTextVersionRequest{Path: "a.pdf", Key: "k"}))
	if err != nil {
		t.Fatal(err)
	}
	if res.Msg.GetError() != v1.ErrorCode_ERROR_CODE_INVALID || res.Msg.GetVersion() != nil {
		t.Fatalf("answered %v, want INVALID and no version", res.Msg)
	}
}

func TestHostText_ErrorWithoutVaultOrPermission(t *testing.T) {
	fakeCallers := newCallers()
	res, err := newTextClient(t, fakeCallers, "token-a").ListTextVersions(t.Context(), connect.NewRequest(&v1.ListTextVersionsRequest{Path: "a.pdf"}))
	if err != nil {
		t.Fatal(err)
	}
	if res.Msg.GetError() != v1.ErrorCode_ERROR_CODE_NO_VAULT {
		t.Fatalf("a host showing no vault answered %v", res.Msg)
	}
	fakeCallers.texts = newMemoryTexts()
	_, err = newTextClient(t, fakeCallers, "token-b").PutTextVersion(t.Context(), connect.NewRequest(&v1.PutTextVersionRequest{
		Path: "a.pdf", Key: "k", Kind: "article",
	}))
	if code := readCode(t, err); code != connect.CodePermissionDenied {
		t.Fatalf("a plugin without the permission got %v", code)
	}
	_, err = newTextClient(t, fakeCallers, "token-unknown").ListTextVersions(t.Context(), connect.NewRequest(&v1.ListTextVersionsRequest{}))
	if code := readCode(t, err); code != connect.CodeUnauthenticated {
		t.Fatalf("an unknown token got %v", code)
	}
}

func TestTextCallsWithoutVaultReturnNoVault(t *testing.T) {
	fakeCallers := newCallers()
	fakeCallers.texts = newMemoryTexts()
	res, err := newTextClient(t, fakeCallers, "token-a").ListTextVersions(t.Context(), connect.NewRequest(&v1.ListTextVersionsRequest{Path: "a.pdf"}))
	if err != nil {
		t.Fatal(err)
	}
	if res.Msg.GetError() != v1.ErrorCode_ERROR_CODE_NO_VAULT {
		t.Fatalf("a host with texts and no vault answered %v", res.Msg)
	}
}

func TestTextCallsUseVaultFromHeader(t *testing.T) {
	ctx := t.Context()
	physics := newMemoryVault(nil)
	physics.others = map[domain.VaultID]*memoryVault{
		"v2": {vault: &domain.Vault{ID: "v2", Name: "Chemistry", Path: "/vaults/Chemistry"}},
	}
	fakeCallers := newCallers()
	fakeCallers.vault = vaultOf(physics)
	texts := newMemoryTexts()
	fakeCallers.texts = texts
	client := newTextClient(t, fakeCallers, "token-a")

	putRequest := connect.NewRequest(&v1.PutTextVersionRequest{
		Path: "a.pdf", Key: "k", Kind: "recognition", InputHash: "f", Segments: []*v1.TextSegment{{Text: "k"}},
	})
	putRequest.Header().Set("Numen-Vault", "v2")
	if _, err := client.PutTextVersion(ctx, putRequest); err != nil {
		t.Fatal(err)
	}
	list := connect.NewRequest(&v1.ListTextVersionsRequest{Path: "a.pdf"})
	list.Header().Set("Numen-Vault", "v2")
	listed, err := client.ListTextVersions(ctx, list)
	if err != nil {
		t.Fatal(err)
	}
	unknown := connect.NewRequest(&v1.ListTextVersionsRequest{Path: "a.pdf"})
	unknown.Header().Set("Numen-Vault", "v9")
	_, rejected := client.ListTextVersions(ctx, unknown)

	if len(texts.versions["v2"]) != 1 || len(texts.versions["v1"]) != 0 {
		t.Fatalf("versions by vault %v, want the version in v2 and none in the shown v1", texts.versions)
	}
	if len(listed.Msg.GetVersions()) != 1 {
		t.Fatalf("v2 listed %v", listed.Msg)
	}
	if connect.CodeOf(rejected) != connect.CodeNotFound {
		t.Fatalf("an unknown vault was answered %v", rejected)
	}
}

func (m *memoryTexts) ReadTextRange(context.Context, domain.Vault, string, domain.TextVersionID, int, int) (plugin.TextRange, error) {
	return plugin.TextRange{}, errors.New("not implemented")
}
