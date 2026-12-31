package client_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"connectrpc.com/connect"

	"github.com/jiva-studio/numen/libs/shared/accountprotocol"
	"github.com/jiva-studio/numen/libs/shared/syncprotocol"
	syncclient "github.com/jiva-studio/numen/libs/shared/syncprotocol/client"
	syncv1 "github.com/jiva-studio/numen/libs/shared/syncprotocol/gen/numen/sync/v1"
	"github.com/jiva-studio/numen/libs/shared/syncprotocol/gen/numen/sync/v1/syncv1connect"
)

type pagedCatalog struct {
	syncv1connect.UnimplementedCatalogServiceHandler
	calls    atomic.Int64
	maxCalls int64
	advance  func(call int64, since uint64) []*syncv1.CatalogEntry
}

func (s *pagedCatalog) GetCatalog(_ context.Context, req *connect.Request[syncv1.GetCatalogRequest]) (*connect.Response[syncv1.GetCatalogResponse], error) {
	call := s.calls.Add(1)
	if call > s.maxCalls {
		return nil, connect.NewError(connect.CodeInternal, errors.New("unexpected additional catalog page"))
	}
	return connect.NewResponse(&syncv1.GetCatalogResponse{Entries: s.advance(call, req.Msg.GetSinceVersion()), HasMore: true}), nil
}

func serveCatalog(t *testing.T, maxCalls int64, advance func(call int64, since uint64) []*syncv1.CatalogEntry) (*pagedCatalog, *syncclient.CatalogClient) {
	t.Helper()
	stub := &pagedCatalog{advance: advance, maxCalls: maxCalls}
	mux := http.NewServeMux()
	mux.Handle(syncv1connect.NewCatalogServiceHandler(stub, connect.WithInterceptors(accountprotocol.NewVersionHandlerInterceptor(accountprotocol.Version))))
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	return stub, syncclient.NewCatalogClient(server.URL, http.DefaultClient, func() string { return "t" })
}

func TestGetCatalog_APageThatDoesNotAdvanceTheVersionEndsTheRead(t *testing.T) {
	t.Parallel()
	stub, catalog := serveCatalog(t, 1, func(_ int64, since uint64) []*syncv1.CatalogEntry {
		return []*syncv1.CatalogEntry{{Version: since}}
	})

	_, err := catalog.GetCatalog(t.Context(), 7)

	if err == nil || !strings.Contains(err.Error(), "not after 7") {
		t.Fatal("a server that repeats a version was believed")
	}
	if got := stub.calls.Load(); got != 1 {
		t.Errorf("the read asked %d times, want it to stop at the first page that did not advance", got)
	}
}

func TestGetCatalog_AServerThatNeverEndsIsStoppedAtTheEntryLimit(t *testing.T) {
	t.Parallel()
	const pages = syncprotocol.MaxCatalogEntries / syncprotocol.MaxPageSize
	stub, catalog := serveCatalog(t, pages, func(_ int64, since uint64) []*syncv1.CatalogEntry {
		entries := make([]*syncv1.CatalogEntry, syncprotocol.MaxPageSize)
		for i := range entries {
			entries[i] = &syncv1.CatalogEntry{Version: since + uint64(i) + 1}
		}
		return entries
	})

	entries, err := catalog.GetCatalog(t.Context(), 0)

	if err == nil || !strings.Contains(err.Error(), "catalog entries") || len(entries) != 0 {
		t.Fatalf("got %d entries and %v, want the limit as an error", len(entries), err)
	}
	if got := stub.calls.Load(); got != int64(syncprotocol.MaxCatalogEntries/syncprotocol.MaxPageSize) {
		t.Errorf("the read asked %d times", got)
	}
}

func TestGetCatalogRejectsAnEmptyPageWithMoreEntries(t *testing.T) {
	t.Parallel()
	stub, catalog := serveCatalog(t, 1, func(_ int64, _ uint64) []*syncv1.CatalogEntry { return nil })
	entries, err := catalog.GetCatalog(t.Context(), 7)
	if entries != nil || err == nil || stub.calls.Load() != 1 {
		t.Errorf("empty page = (%v, %v) after %d calls, want an error on the first page", entries, err, stub.calls.Load())
	}
}

type pagedShareLog struct {
	syncv1connect.UnimplementedShareServiceHandler
	calls    atomic.Int64
	maxCalls int64
	advance  func(since uint64) []*syncv1.ShareLogEntry
}

func (s *pagedShareLog) GetShareLog(_ context.Context, req *connect.Request[syncv1.GetShareLogRequest]) (*connect.Response[syncv1.GetShareLogResponse], error) {
	if s.calls.Add(1) > s.maxCalls {
		return nil, connect.NewError(connect.CodeInternal, errors.New("unexpected additional share log page"))
	}
	return connect.NewResponse(&syncv1.GetShareLogResponse{Entries: s.advance(req.Msg.GetSinceVersion()), HasMore: true}), nil
}

func serveShareLog(t *testing.T, maxCalls int64, advance func(since uint64) []*syncv1.ShareLogEntry) (*pagedShareLog, *syncclient.ShareClient) {
	t.Helper()
	stub := &pagedShareLog{advance: advance, maxCalls: maxCalls}
	mux := http.NewServeMux()
	mux.Handle(syncv1connect.NewShareServiceHandler(stub, connect.WithInterceptors(accountprotocol.NewVersionHandlerInterceptor(accountprotocol.Version))))
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	return stub, syncclient.NewShareClient(server.URL, http.DefaultClient, func() string { return "t" })
}

func TestGetShareLog_APageThatDoesNotAdvanceTheVersionEndsTheRead(t *testing.T) {
	t.Parallel()
	stub, shares := serveShareLog(t, 1, func(since uint64) []*syncv1.ShareLogEntry {
		return []*syncv1.ShareLogEntry{{Version: since}}
	})

	_, err := shares.GetShareLog(t.Context(), []byte{1}, 7)

	if err == nil || !strings.Contains(err.Error(), "not after 7") {
		t.Fatalf("GetShareLog = %v, want an error at the page that repeats the version", err)
	}
	if got := stub.calls.Load(); got != 1 {
		t.Errorf("the read asked %d times, want it to stop at the first page that did not advance", got)
	}
}

func TestGetShareLog_AServerThatNeverEndsIsStoppedAtTheEntryLimit(t *testing.T) {
	t.Parallel()
	const pages = syncprotocol.MaxShareLogEntries / syncprotocol.MaxPageSize
	stub, shares := serveShareLog(t, pages, func(since uint64) []*syncv1.ShareLogEntry {
		entries := make([]*syncv1.ShareLogEntry, syncprotocol.MaxPageSize)
		for i := range entries {
			entries[i] = &syncv1.ShareLogEntry{Version: since + uint64(i) + 1}
		}
		return entries
	})

	_, err := shares.GetShareLog(t.Context(), []byte{1}, 0)

	if err == nil || !strings.Contains(err.Error(), "share log entries") {
		t.Fatalf("GetShareLog = %v, want the limit as an error", err)
	}
	if got := stub.calls.Load(); got != int64(syncprotocol.MaxShareLogEntries/syncprotocol.MaxPageSize) {
		t.Errorf("the read asked %d times", got)
	}
}
