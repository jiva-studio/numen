package host_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"connectrpc.com/connect"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/hostcall"
	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
)

// answering is a host that serves a few calls and records the callers.
type answering struct {
	unimplementedHost
	code         v1.ErrorCode
	authHeader   string
	unlocked     string
	named        string
	baselines    []*v1.FileStat
	watchFailure error
}

func (a *answering) StatFile(_ context.Context, req *connect.Request[v1.StatFileRequest]) (*connect.Response[v1.StatFileResponse], error) {
	a.authHeader = req.Header().Get("Authorization")
	return connect.NewResponse(&v1.StatFileResponse{
		Error: a.code,
		Stat:  &v1.FileStat{Path: req.Msg.GetPath(), Size: 7, Mtime: 1_700_000_000_123_456_789, Hash: "ab12", Version: 9},
	}), nil
}

func (a *answering) GetHostVault(_ context.Context, req *connect.Request[v1.GetHostVaultRequest]) (*connect.Response[v1.GetHostVaultResponse], error) {
	a.named = req.Header().Get("Numen-Vault")
	if a.named == "nobody" {
		return nil, connect.NewError(connect.CodeNotFound, errors.New("no such vault"))
	}
	return connect.NewResponse(&v1.GetHostVaultResponse{Id: a.named, Name: "N", Path: "/p"}), nil
}

func (a *answering) ListVaults(context.Context, *connect.Request[v1.ListVaultsRequest]) (*connect.Response[v1.ListVaultsResponse], error) {
	return connect.NewResponse(&v1.ListVaultsResponse{Vaults: []*v1.Vault{{Id: "a", Name: "A", Path: "/a"}, {Id: "b", Name: "B", Path: "/b"}}}), nil
}

func (a *answering) IndexVault(context.Context, *connect.Request[v1.IndexVaultRequest]) (*connect.Response[v1.IndexVaultResponse], error) {
	return connect.NewResponse(&v1.IndexVaultResponse{State: v1.HostIndexState_HOST_INDEX_STATE_FAILED, Reason: "disk"}), nil
}

func (a *answering) WatchIndexChanges(ctx context.Context, _ *connect.Request[v1.WatchIndexChangesRequest], stream *connect.ServerStream[v1.WatchIndexChangesResponse]) error {
	for range 2 {
		if err := stream.Send(&v1.WatchIndexChangesResponse{}); err != nil {
			return err
		}
		if a.watchFailure != nil {
			return a.watchFailure
		}
	}
	<-ctx.Done()
	return nil
}

func (a *answering) WriteFile(_ context.Context, req *connect.Request[v1.WriteFileRequest]) (*connect.Response[v1.WriteFileResponse], error) {
	a.baselines = append(a.baselines, req.Msg.GetBaseline())
	return connect.NewResponse(&v1.WriteFileResponse{Error: a.code}), nil
}

func (a *answering) ListLinks(context.Context, *connect.Request[v1.ListLinksRequest]) (*connect.Response[v1.ListLinksResponse], error) {
	return connect.NewResponse(&v1.ListLinksResponse{Links: []*v1.HostLink{{
		From: "a.md", To: "b.md", ToVault: "v", LinkType: "cites", TargetScheme: "name", TargetValue: "B", Label: "see", IsAmbiguous: true,
	}}}), nil
}

func (a *answering) LockVault(context.Context, *connect.Request[v1.LockVaultRequest]) (*connect.Response[v1.LockVaultResponse], error) {
	return connect.NewResponse(&v1.LockVaultResponse{Lock: "L1"}), nil
}

func (a *answering) UnlockVault(_ context.Context, req *connect.Request[v1.UnlockVaultRequest]) (*connect.Response[v1.UnlockVaultResponse], error) {
	a.unlocked = req.Msg.GetLock()
	return connect.NewResponse(&v1.UnlockVaultResponse{}), nil
}

func clientTo(t *testing.T, a *answering) *host.Host {
	t.Helper()
	mux := httptest.NewServer(handler(a))
	t.Cleanup(mux.Close)
	return host.NewHost(hostcall.Endpoint{BaseURL: mux.URL, Token: "tok"})
}

func TestTheClientPresentsItsTokenAndReadsTheFingerprint(t *testing.T) {
	a := &answering{}

	fp, err := clientTo(t, a).Files.StatFile(t.Context(), "n.md")

	want := domain.FileStat{Path: "n.md", Kind: domain.KindFile, Size: 7, ModTime: time.Unix(0, 1_700_000_000_123_456_789), Hash: "ab12", Version: 9}
	if err != nil || fp != want || a.authHeader != "Bearer tok" {
		t.Errorf("got %+v (%v) authHeader as %q", fp, err, a.authHeader)
	}
}

func TestClient_ReturnsTheErrorOfEachCodeOfTheHost(t *testing.T) {
	cases := map[v1.ErrorCode]error{
		v1.ErrorCode_ERROR_CODE_NO_VAULT:       host.ErrNoVault,
		v1.ErrorCode_ERROR_CODE_NOT_FOUND:      host.ErrNotExist,
		v1.ErrorCode_ERROR_CODE_OUTSIDE_VAULT:  host.ErrOutside,
		v1.ErrorCode_ERROR_CODE_CONFLICT:       host.ErrStale,
		v1.ErrorCode_ERROR_CODE_ALREADY_EXISTS: host.ErrAlreadyExists,
		v1.ErrorCode_ERROR_CODE_LOCKED:         host.ErrLockedByAnother,
		v1.ErrorCode_ERROR_CODE_NOT_A_NOTE:     host.ErrNotANote,
		v1.ErrorCode_ERROR_CODE_IS_FOLDER:      host.ErrIsFolder,
		v1.ErrorCode_ERROR_CODE_READ_ONLY:      host.ErrReadOnly,
		v1.ErrorCode_ERROR_CODE_INVALID_NAME:   domain.ErrInvalidName,
		v1.ErrorCode_ERROR_CODE_NOT_TEXT:       host.ErrNotText,
		v1.ErrorCode_ERROR_CODE_NOT_ATTEMPTED:  host.ErrNotAttempted,
		v1.ErrorCode_ERROR_CODE_HASH_MISMATCH:  host.ErrHashMismatch,
		v1.ErrorCode_ERROR_CODE_INVALID_RANGE:  host.ErrInvalidRange,
		v1.ErrorCode_ERROR_CODE_FILE_ABSENT:    host.ErrFileAbsent,
		v1.ErrorCode_ERROR_CODE_FILE_PRESENT:   host.ErrFilePresent,
		v1.ErrorCode_ERROR_CODE_CHANGED:        host.ErrChanged,
	}
	for code, want := range cases {
		_, err := clientTo(t, &answering{code: code}).Files.StatFile(t.Context(), "n.md")
		if !errors.Is(err, want) {
			t.Errorf("code %s: got %v, want %v", code, err, want)
		}
	}
}

func TestAWriteSendsTheBaselineAndReportsStale(t *testing.T) {
	a := &answering{code: v1.ErrorCode_ERROR_CODE_CONFLICT}
	baseline := domain.FileStat{Path: "n.md", Size: 3, ModTime: time.Unix(5, 6)}

	_, err := clientTo(t, a).Files.Write(t.Context(), "n.md", []byte("abc"), baseline)

	if !errors.Is(err, host.ErrStale) || len(a.baselines) != 1 || a.baselines[0].GetMtime() != baseline.ModTime.UnixNano() {
		t.Errorf("got %v and %v", err, a.baselines)
	}
}

func TestAWriteSendsTheHashOfTheBaseline(t *testing.T) {
	a := &answering{}
	baseline := domain.FileStat{Path: "n.md", Size: 3, ModTime: time.Unix(5, 6), Hash: "cd34", Version: 4}

	_, err := clientTo(t, a).Files.Write(t.Context(), "n.md", []byte("abc"), baseline)

	if err != nil || len(a.baselines) != 1 || a.baselines[0].GetHash() != "cd34" || a.baselines[0].GetVersion() != 4 {
		t.Errorf("got %v and %v", err, a.baselines)
	}
}

func TestAWriteWithTheZeroBaselineSendsNoBaseline(t *testing.T) {
	a := &answering{}

	_, err := clientTo(t, a).Files.Write(t.Context(), "n.md", []byte("abc"), domain.FileStat{})

	if err != nil || len(a.baselines) != 1 || a.baselines[0] != nil {
		t.Errorf("got %v and %v", err, a.baselines)
	}
}

func TestGetLink_PreservesHostFields(t *testing.T) {
	links, err := clientTo(t, &answering{}).Links.ListLinks(t.Context(), "a.md")

	want := domain.ResolvedLink{
		Link:        domain.Link{Target: domain.Address{Scheme: "name", Value: "B"}, Type: "cites", Label: "see"},
		From:        "a.md",
		To:          "b.md",
		ToVault:     "v",
		IsAmbiguous: true,
	}
	if err != nil || len(links) != 1 || links[0] != want {
		t.Errorf("got %+v (%v)", links, err)
	}
}

func TestReleasingTheLockPassesItBack(t *testing.T) {
	a := &answering{}

	release, err := clientTo(t, a).Files.Lock(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if err := release(); err != nil {
		t.Fatal(err)
	}

	if a.unlocked != "L1" {
		t.Errorf("unlocked %q", a.unlocked)
	}
}

func TestClient_SendsVaultIdentityHeader(t *testing.T) {
	a := &answering{}
	client := clientTo(t, a)

	got, err := client.With("v2").Vaults.GetVault(t.Context())
	_, unknown := client.With("nobody").Vaults.GetVault(t.Context())

	if err != nil || got.ID != "v2" || a.named != "nobody" {
		t.Errorf("got %+v (%v), the header was %q", got, err, a.named)
	}
	if !errors.Is(unknown, host.ErrUnknownVault) {
		t.Errorf("an unknown vault was answered %v", unknown)
	}
	displayed, err := client.Vaults.GetVault(t.Context())
	if err != nil || a.named != "" || displayed.ID != "" {
		t.Errorf("the shown vault was asked for with the header %q (%+v, %v)", a.named, displayed, err)
	}
}

func TestEveryKnownVaultIsListed(t *testing.T) {
	vaults, err := clientTo(t, &answering{}).Vaults.GetVaults(t.Context())

	if err != nil || len(vaults) != 2 || vaults[1] != (domain.Vault{ID: "b", Name: "B", Path: "/b"}) {
		t.Errorf("got %+v (%v)", vaults, err)
	}
}

func TestWhereTheIndexExistsReachesWithItsReason(t *testing.T) {
	state, err := clientTo(t, &answering{}).Vaults.EnsureIndexed(t.Context())

	if err != nil || state != (host.IndexState{Status: host.IndexFailed, Reason: "disk"}) {
		t.Errorf("got %+v (%v)", state, err)
	}
}

func TestAWatchOfMovesBeginsAfterTheFirstMessage(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	moves, err := clientTo(t, &answering{}).Vaults.WatchIndexChanges(ctx)
	if err != nil {
		t.Fatal(err)
	}

	if _, open := <-moves; !open {
		t.Error("the watch closed before it told anything")
	}
	cancel()
	for range moves {
	}
}

func TestAWatchOfMovesThatFailsSendsTheFailureLast(t *testing.T) {
	failure := connect.NewError(connect.CodeUnavailable, errors.New("host gone"))
	moves, err := clientTo(t, &answering{watchFailure: failure}).Vaults.WatchIndexChanges(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	var last host.Move
	for move := range moves {
		last = move
	}
	if connect.CodeOf(last.Err) != connect.CodeUnavailable {
		t.Errorf("the last move was %+v, want the failure of the watch", last)
	}
}

func TestAFingerprintPreservesWhatSortOfSourceTheFileIs(t *testing.T) {
	a := &answering{}
	baseline := domain.FileStat{Path: "n.md", Kind: domain.KindNote, Size: 3, ModTime: time.Unix(5, 6)}

	if _, err := clientTo(t, a).Files.Write(t.Context(), "n.md", []byte("abc"), baseline); err != nil {
		t.Fatal(err)
	}

	if len(a.baselines) != 1 || !a.baselines[0].GetIsNote() {
		t.Errorf("the host was sent %v", a.baselines)
	}
}

func TestGetRequestVaultReadsTheVaultHeader(t *testing.T) {
	header := http.Header{}
	if got := host.GetRequestVault(header); got != "" {
		t.Errorf("vault = %q, want none", got)
	}
	header.Set("Numen-Vault", "v-1")
	if got := host.GetRequestVault(header); got != "v-1" {
		t.Errorf("vault = %q, want v-1", got)
	}
}
