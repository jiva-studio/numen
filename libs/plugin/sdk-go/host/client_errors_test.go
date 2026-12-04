package host_test

import (
	"context"
	"errors"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"connectrpc.com/connect"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/hostcall"
	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
)

type fullClientHost struct {
	unimplementedHost
	rpcErr          error
	callError       v1.ErrorCode
	unlockErr       error
	isNilStat       bool
	indexState      v1.HostIndexState
	watchInitialErr error
	isWatchEmpty    bool
}

func (h *fullClientHost) GetHostVault(
	context.Context, *connect.Request[v1.GetHostVaultRequest],
) (*connect.Response[v1.GetHostVaultResponse], error) {
	if h.rpcErr != nil {
		return nil, h.rpcErr
	}
	return connect.NewResponse(&v1.GetHostVaultResponse{Error: h.callError, Id: "v1", Name: "V1", Path: "/v1"}), nil
}

func (h *fullClientHost) StatFile(
	context.Context, *connect.Request[v1.StatFileRequest],
) (*connect.Response[v1.StatFileResponse], error) {
	if h.rpcErr != nil {
		return nil, h.rpcErr
	}
	var stat *v1.FileStat
	if !h.isNilStat {
		stat = &v1.FileStat{Path: "a.md", Size: 5, Mtime: 100, IsNote: true}
	}
	return connect.NewResponse(&v1.StatFileResponse{Error: h.callError, Stat: stat}), nil
}

func (h *fullClientHost) ReadFile(
	context.Context, *connect.Request[v1.ReadFileRequest],
) (*connect.Response[v1.ReadFileResponse], error) {
	if h.rpcErr != nil {
		return nil, h.rpcErr
	}
	return connect.NewResponse(&v1.ReadFileResponse{
		Error:   h.callError,
		Content: []byte("hello"),
		Start:   2,
		Stat:    &v1.FileStat{Path: "a.md", Size: 5, Mtime: 100, IsNote: true},
	}), nil
}

func (h *fullClientHost) WriteFile(
	context.Context, *connect.Request[v1.WriteFileRequest],
) (*connect.Response[v1.WriteFileResponse], error) {
	if h.rpcErr != nil {
		return nil, h.rpcErr
	}
	return connect.NewResponse(&v1.WriteFileResponse{
		Error: h.callError,
		Stat:  &v1.FileStat{Path: "n.md", Size: 12, Mtime: 500, IsNote: true, Hash: "h1", Version: 2},
	}), nil
}

func (h *fullClientHost) CreateFile(
	context.Context, *connect.Request[v1.CreateFileRequest],
) (*connect.Response[v1.CreateFileResponse], error) {
	if h.rpcErr != nil {
		return nil, h.rpcErr
	}
	return connect.NewResponse(&v1.CreateFileResponse{Error: h.callError}), nil
}

func (h *fullClientHost) LockVault(
	context.Context, *connect.Request[v1.LockVaultRequest],
) (*connect.Response[v1.LockVaultResponse], error) {
	if h.rpcErr != nil {
		return nil, h.rpcErr
	}
	return connect.NewResponse(&v1.LockVaultResponse{Error: h.callError, Lock: "L2"}), nil
}

func (h *fullClientHost) UnlockVault(
	context.Context, *connect.Request[v1.UnlockVaultRequest],
) (*connect.Response[v1.UnlockVaultResponse], error) {
	if h.unlockErr != nil {
		return nil, h.unlockErr
	}
	return connect.NewResponse(&v1.UnlockVaultResponse{}), nil
}

func (h *fullClientHost) ScanFiles(
	context.Context, *connect.Request[v1.ScanFilesRequest],
) (*connect.Response[v1.ScanFilesResponse], error) {
	if h.rpcErr != nil {
		return nil, h.rpcErr
	}
	return connect.NewResponse(&v1.ScanFilesResponse{Error: h.callError}), nil
}

func (h *fullClientHost) ListNoteRefs(
	context.Context, *connect.Request[v1.ListNoteRefsRequest],
) (*connect.Response[v1.ListNoteRefsResponse], error) {
	if h.rpcErr != nil {
		return nil, h.rpcErr
	}
	return connect.NewResponse(&v1.ListNoteRefsResponse{
		Error: h.callError,
		Notes: []*v1.Note{{Path: "a.md", Title: "A", Identifier: "ID1"}},
	}), nil
}

func (h *fullClientHost) ListNoteTypes(
	context.Context, *connect.Request[v1.ListNoteTypesRequest],
) (*connect.Response[v1.ListNoteTypesResponse], error) {
	if h.rpcErr != nil {
		return nil, h.rpcErr
	}
	return connect.NewResponse(&v1.ListNoteTypesResponse{
		Error: h.callError,
		Types: map[string]string{"a.md": "note"},
	}), nil
}

func (h *fullClientHost) ListNamedPaths(
	context.Context, *connect.Request[v1.ListNamedPathsRequest],
) (*connect.Response[v1.ListNamedPathsResponse], error) {
	if h.rpcErr != nil {
		return nil, h.rpcErr
	}
	return connect.NewResponse(&v1.ListNamedPathsResponse{Error: h.callError, Paths: []string{"a.md"}}), nil
}

func (h *fullClientHost) ListPathsOfType(
	context.Context, *connect.Request[v1.ListPathsOfTypeRequest],
) (*connect.Response[v1.ListPathsOfTypeResponse], error) {
	if h.rpcErr != nil {
		return nil, h.rpcErr
	}
	return connect.NewResponse(&v1.ListPathsOfTypeResponse{Error: h.callError, Paths: []string{"a.md"}}), nil
}

func (h *fullClientHost) ListLinks(
	context.Context, *connect.Request[v1.ListLinksRequest],
) (*connect.Response[v1.ListLinksResponse], error) {
	if h.rpcErr != nil {
		return nil, h.rpcErr
	}
	return connect.NewResponse(&v1.ListLinksResponse{Error: h.callError}), nil
}

func (h *fullClientHost) ListBacklinks(
	context.Context, *connect.Request[v1.HostLinkServiceListBacklinksRequest],
) (*connect.Response[v1.HostLinkServiceListBacklinksResponse], error) {
	if h.rpcErr != nil {
		return nil, h.rpcErr
	}
	return connect.NewResponse(&v1.HostLinkServiceListBacklinksResponse{
		Error: h.callError,
		Links: []*v1.HostLink{{From: "b.md", To: "a.md"}},
	}), nil
}

func (h *fullClientHost) ResolveLinks(
	context.Context, *connect.Request[v1.ResolveLinksRequest],
) (*connect.Response[v1.ResolveLinksResponse], error) {
	if h.rpcErr != nil {
		return nil, h.rpcErr
	}
	return connect.NewResponse(&v1.ResolveLinksResponse{
		Error: h.callError,
		Links: map[string]*v1.HostLink{"B": {From: "a.md", To: "b.md"}},
	}), nil
}

func (h *fullClientHost) ListParseProblems(
	context.Context, *connect.Request[v1.ListParseProblemsRequest],
) (*connect.Response[v1.ListParseProblemsResponse], error) {
	if h.rpcErr != nil {
		return nil, h.rpcErr
	}
	return connect.NewResponse(&v1.ListParseProblemsResponse{
		Error:    h.callError,
		Problems: []*v1.HostParseProblem{{Path: "bad.md", Detail: "syntax"}},
	}), nil
}

func (h *fullClientHost) ReadCache(
	context.Context, *connect.Request[v1.ReadCacheRequest],
) (*connect.Response[v1.ReadCacheResponse], error) {
	if h.rpcErr != nil {
		return nil, h.rpcErr
	}
	return connect.NewResponse(&v1.ReadCacheResponse{Error: h.callError, Content: []byte("cached"), IsFound: true}), nil
}

func (h *fullClientHost) WriteCache(
	context.Context, *connect.Request[v1.WriteCacheRequest],
) (*connect.Response[v1.WriteCacheResponse], error) {
	if h.rpcErr != nil {
		return nil, h.rpcErr
	}
	return connect.NewResponse(&v1.WriteCacheResponse{Error: h.callError}), nil
}

func (h *fullClientHost) ListVaults(
	context.Context, *connect.Request[v1.ListVaultsRequest],
) (*connect.Response[v1.ListVaultsResponse], error) {
	if h.rpcErr != nil {
		return nil, h.rpcErr
	}
	return connect.NewResponse(&v1.ListVaultsResponse{}), nil
}

func (h *fullClientHost) IndexVault(
	context.Context, *connect.Request[v1.IndexVaultRequest],
) (*connect.Response[v1.IndexVaultResponse], error) {
	if h.rpcErr != nil {
		return nil, h.rpcErr
	}
	return connect.NewResponse(&v1.IndexVaultResponse{Error: h.callError, State: h.indexState}), nil
}

func (h *fullClientHost) WatchIndexChanges(
	_ context.Context, _ *connect.Request[v1.WatchIndexChangesRequest], _ *connect.ServerStream[v1.WatchIndexChangesResponse],
) error {
	if h.watchInitialErr != nil {
		return h.watchInitialErr
	}
	if h.isWatchEmpty {
		return nil
	}
	return h.rpcErr
}

func newFullClient(t *testing.T, h *fullClientHost) *host.Host {
	t.Helper()
	server := httptest.NewServer(handler(h))
	t.Cleanup(server.Close)
	return host.NewHost(hostcall.Endpoint{BaseURL: server.URL, Token: "tok"})
}

func TestClientTransportAndResponseErrors(t *testing.T) {
	ctx := t.Context()
	notFound := connect.NewError(connect.CodeNotFound, errors.New("unknown"))
	rpcClient := newFullClient(t, &fullClientHost{rpcErr: notFound})

	rpcChecks := []struct {
		name string
		err  error
	}{
		{"StatFile", func() error { _, err := rpcClient.Files.StatFile(ctx, "a.md"); return err }()},
		{"Read", func() error { _, _, err := rpcClient.Files.Read(ctx, "a.md"); return err }()},
		{"ReadRange", func() error { _, err := rpcClient.Files.ReadRange(ctx, "a.md", 0, 5); return err }()},
		{"Write", func() error { _, err := rpcClient.Files.Write(ctx, "a.md", []byte("x"), domain.FileStat{}); return err }()},
		{"Create", rpcClient.Files.Create(ctx, "a.md", []byte("x"))},
		{"Lock", func() error { _, err := rpcClient.Files.Lock(ctx); return err }()},
		{"Scan", rpcClient.Vaults.Scan(ctx, []string{"a.md"})},
		{"GetNotes", func() error { _, err := rpcClient.Notes.GetNotes(ctx, []string{"a.md"}); return err }()},
		{"GetTypes", func() error { _, err := rpcClient.Notes.GetTypes(ctx, []string{"a.md"}); return err }()},
		{"ListNamedPaths", func() error { _, err := rpcClient.Notes.ListNamedPaths(ctx, "a"); return err }()},
		{"ListPathsOfType", func() error { _, err := rpcClient.Notes.ListPathsOfType(ctx, "note"); return err }()},
		{"ListLinks", func() error { _, err := rpcClient.Links.ListLinks(ctx, "a.md"); return err }()},
		{"ListBacklinks", func() error { _, err := rpcClient.Links.ListBacklinks(ctx, "a.md"); return err }()},
		{"ResolveLinks", func() error { _, err := rpcClient.Links.ResolveLinks(ctx, "a.md", []string{"B"}); return err }()},
		{"ListParseProblems", func() error { _, err := rpcClient.Vaults.ListParseProblems(ctx); return err }()},
		{"ReadCache", func() error { _, _, err := rpcClient.Cache.ReadCache(ctx, "k"); return err }()},
		{"WriteCache", rpcClient.Cache.WriteCache(ctx, "k", []byte("v"))},
		{"GetVaults", func() error { _, err := rpcClient.Vaults.GetVaults(ctx); return err }()},
		{"EnsureIndexed", func() error { _, err := rpcClient.Vaults.EnsureIndexed(ctx); return err }()},
	}
	for _, tc := range rpcChecks {
		if !errors.Is(tc.err, host.ErrUnknownVault) {
			t.Errorf("rpc %s error = %v, want ErrUnknownVault", tc.name, tc.err)
		}
	}

	noVaultClient := newFullClient(t, &fullClientHost{callError: v1.ErrorCode_ERROR_CODE_NO_VAULT})
	codeChecks := []struct {
		name string
		err  error
	}{
		{"GetVault", func() error { _, err := noVaultClient.Vaults.GetVault(ctx); return err }()},
		{"Read", func() error { _, _, err := noVaultClient.Files.Read(ctx, "a.md"); return err }()},
		{"Lock", func() error { _, err := noVaultClient.Files.Lock(ctx); return err }()},
		{"GetNotes", func() error { _, err := noVaultClient.Notes.GetNotes(ctx, []string{"a.md"}); return err }()},
		{"GetTypes", func() error { _, err := noVaultClient.Notes.GetTypes(ctx, []string{"a.md"}); return err }()},
		{"ListNamedPaths", func() error { _, err := noVaultClient.Notes.ListNamedPaths(ctx, "a"); return err }()},
		{"ListPathsOfType", func() error { _, err := noVaultClient.Notes.ListPathsOfType(ctx, "note"); return err }()},
		{"ListLinks", func() error { _, err := noVaultClient.Links.ListLinks(ctx, "a.md"); return err }()},
		{"ListBacklinks", func() error { _, err := noVaultClient.Links.ListBacklinks(ctx, "a.md"); return err }()},
		{"ResolveLinks", func() error { _, err := noVaultClient.Links.ResolveLinks(ctx, "a.md", []string{"B"}); return err }()},
		{"ListParseProblems", func() error { _, err := noVaultClient.Vaults.ListParseProblems(ctx); return err }()},
		{"ReadCache", func() error { _, _, err := noVaultClient.Cache.ReadCache(ctx, "k"); return err }()},
		{"EnsureIndexed", func() error { _, err := noVaultClient.Vaults.EnsureIndexed(ctx); return err }()},
	}
	for _, tc := range codeChecks {
		if !errors.Is(tc.err, host.ErrNoVault) {
			t.Errorf("code %s error = %v, want ErrNoVault", tc.name, tc.err)
		}
	}
}

func TestClientNilStatWriteStatUnlockErrorAndWatchStartup(t *testing.T) {
	ctx := t.Context()

	// readFileStat(nil) returns zero FileStat (ModTime.IsZero() == true).
	stat, err := newFullClient(t, &fullClientHost{isNilStat: true}).Files.StatFile(ctx, "a.md")
	if err != nil || !stat.IsZero() {
		t.Errorf("nil stat = %+v (%v), want zero FileStat", stat, err)
	}

	// Write returns non-zero FileStat from response.
	stat, err = newFullClient(t, &fullClientHost{}).Files.Write(ctx, "n.md", []byte("abc"), domain.FileStat{})
	if err != nil || stat.Path != "n.md" || stat.Size != 12 || stat.Kind != domain.KindNote || stat.Hash != "h1" || stat.Version != 2 {
		t.Errorf("Write stat = %+v (%v), want populated stat", stat, err)
	}

	// UnlockVault failure is returned by release().
	release, err := newFullClient(t, &fullClientHost{unlockErr: connect.NewError(connect.CodeUnavailable, errors.New("lost"))}).Files.Lock(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := release(); connect.CodeOf(err) != connect.CodeUnavailable {
		t.Errorf("release error = %v, want CodeUnavailable", err)
	}

	// WatchIndexChanges: initial error mapped via readError.
	_, err = newFullClient(t, &fullClientHost{watchInitialErr: connect.NewError(connect.CodeNotFound, errors.New("missing"))}).Vaults.WatchIndexChanges(ctx)
	if !errors.Is(err, host.ErrUnknownVault) {
		t.Errorf("watch initial error = %v, want ErrUnknownVault", err)
	}

	// WatchIndexChanges: stream ends cleanly before first message.
	_, err = newFullClient(t, &fullClientHost{isWatchEmpty: true}).Vaults.WatchIndexChanges(ctx)
	if err == nil || !strings.Contains(err.Error(), "watch ended before it began") {
		t.Errorf("empty watch error = %v, want ended-before-began error", err)
	}

	// WatchIndexChanges: canceled context fails stream start.
	canceledCtx, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := newFullClient(t, &fullClientHost{}).Vaults.WatchIndexChanges(canceledCtx); err == nil {
		t.Error("expected error when starting watch with canceled context")
	}
}

func TestClientReadCreateScanLookupCacheAndEnv(t *testing.T) {
	ctx := t.Context()
	client := newFullClient(t, &fullClientHost{indexState: v1.HostIndexState_HOST_INDEX_STATE_INDEXED})

	content, stat, err := client.Files.Read(ctx, "a.md")
	if err != nil || string(content) != "hello" || stat.Kind != domain.KindNote {
		t.Errorf("Read = (%q, %+v, %v)", content, stat, err)
	}
	if err := client.Files.Create(ctx, "a.md", []byte("x")); err != nil {
		t.Errorf("Create error = %v", err)
	}
	if err := client.Vaults.Scan(ctx, []string{"a.md"}); err != nil {
		t.Errorf("Scan error = %v", err)
	}
	types, err := client.Notes.GetTypes(ctx, []string{"a.md"})
	if err != nil || types["a.md"] != domain.NoteType("note") {
		t.Errorf("GetTypes = (%v, %v)", types, err)
	}
	named, err := client.Notes.ListNamedPaths(ctx, "a")
	if err != nil || !slices.Equal(named, []string{"a.md"}) {
		t.Errorf("ListNamedPaths = (%v, %v)", named, err)
	}
	ofType, err := client.Notes.ListPathsOfType(ctx, "note")
	if err != nil || !slices.Equal(ofType, []string{"a.md"}) {
		t.Errorf("ListPathsOfType = (%v, %v)", ofType, err)
	}
	backlinks, err := client.Links.ListBacklinks(ctx, "a.md")
	if err != nil || len(backlinks) != 1 || backlinks[0].From != "b.md" {
		t.Errorf("ListBacklinks = (%+v, %v)", backlinks, err)
	}
	resolved, err := client.Links.ResolveLinks(ctx, "a.md", []string{"B"})
	if err != nil || resolved["B"].To != "b.md" {
		t.Errorf("ResolveLinks = (%+v, %v)", resolved, err)
	}
	problems, err := client.Vaults.ListParseProblems(ctx)
	if err != nil || len(problems) != 1 || problems[0].Path != "bad.md" || problems[0].Kind != domain.CheckParse {
		t.Errorf("ListParseProblems = (%+v, %v)", problems, err)
	}
	cached, found, err := client.Cache.ReadCache(ctx, "k")
	if err != nil || !found || string(cached) != "cached" {
		t.Errorf("ReadCache = (%q, %v, %v)", cached, found, err)
	}
	if err := client.Cache.WriteCache(ctx, "k", []byte("v")); err != nil {
		t.Errorf("WriteCache error = %v", err)
	}
	state, err := client.Vaults.EnsureIndexed(ctx)
	if err != nil || state.Status != host.Indexed {
		t.Errorf("EnsureIndexed (indexed) = (%+v, %v)", state, err)
	}
	state, err = newFullClient(t, &fullClientHost{indexState: v1.HostIndexState_HOST_INDEX_STATE_INDEXING}).Vaults.EnsureIndexed(ctx)
	if err != nil || state.Status != host.Indexing {
		t.Errorf("EnsureIndexed (indexing) = (%+v, %v)", state, err)
	}

	t.Setenv(hostcall.HostPortEnv, "")
	if _, err := host.NewHostFromEnv(); !errors.Is(err, hostcall.ErrNoHost) {
		t.Errorf("NewClientFromEnv empty = %v, want ErrNoHost", err)
	}
	t.Setenv(hostcall.HostPortEnv, "8080")
	t.Setenv(hostcall.PluginTokenEnv, "tok")
	if envClient, err := host.NewHostFromEnv(); err != nil || envClient == nil {
		t.Errorf("NewClientFromEnv valid = (%v, %v)", envClient, err)
	}
}
