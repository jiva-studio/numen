package host_test

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"connectrpc.com/connect"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/hostcall"
	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
	"github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1/numenv1connect"
)

// windowHost returns HostWindowService with fixed values and records the requests.
type windowHost struct {
	numenv1connect.UnimplementedHostWindowServiceHandler
	code          v1.ErrorCode
	status        *connect.Error
	authHeader    string
	notes         []*v1.FocusNoteRequest
	focusRequests []*v1.FocusFileRequest
}

func (h *windowHost) FocusNote(_ context.Context, req *connect.Request[v1.FocusNoteRequest]) (*connect.Response[v1.FocusNoteResponse], error) {
	h.authHeader = req.Header().Get("Authorization")
	h.notes = append(h.notes, req.Msg)
	if h.status != nil {
		return nil, h.status
	}
	if h.code != v1.ErrorCode_ERROR_CODE_UNSPECIFIED {
		return connect.NewResponse(&v1.FocusNoteResponse{Error: h.code}), nil
	}
	return connect.NewResponse(&v1.FocusNoteResponse{Path: req.Msg.GetPath(), Title: "Gray Heron", Id: "01J8HERON0000000000000000"}), nil
}

func (h *windowHost) FocusFile(_ context.Context, req *connect.Request[v1.FocusFileRequest]) (*connect.Response[v1.FocusFileResponse], error) {
	h.authHeader = req.Header().Get("Authorization")
	h.focusRequests = append(h.focusRequests, req.Msg)
	if h.status != nil {
		return nil, h.status
	}
	if h.code != v1.ErrorCode_ERROR_CODE_UNSPECIFIED {
		return connect.NewResponse(&v1.FocusFileResponse{Error: h.code}), nil
	}
	return connect.NewResponse(&v1.FocusFileResponse{}), nil
}

func (h *windowHost) ReadOpenTabs(_ context.Context, req *connect.Request[v1.HostWindowServiceReadOpenTabsRequest]) (*connect.Response[v1.HostWindowServiceReadOpenTabsResponse], error) {
	h.authHeader = req.Header().Get("Authorization")
	if h.status != nil {
		return nil, h.status
	}
	if h.code != v1.ErrorCode_ERROR_CODE_UNSPECIFIED {
		return connect.NewResponse(&v1.HostWindowServiceReadOpenTabsResponse{Error: h.code}), nil
	}
	return connect.NewResponse(&v1.HostWindowServiceReadOpenTabsResponse{
		ActiveId: "tab-2",
		Tabs: []*v1.OpenTab{
			{Id: "tab-1", Kind: "note", Path: "notes/Heron.md", Title: "Gray Heron"},
			{Id: "tab-2", Kind: "reader:reader-pdf", Path: "library/Birds.pdf", Title: "Birds", Place: `{"page":4,"pageCount":80}`},
			{Id: "tab-3", Kind: "recording", Path: "talks/Heron Talk.mp3", Title: "Heron Talk", Place: `{"positionSeconds":0}`},
			{Id: "tab-4", Kind: "reader:reader-epub", Path: "library/Marsh.epub", Title: "Marsh", Place: `{"cfi":"epubcfi(/6/4!/4/2/1:0)","chapter":"The Reed Beds"}`},
		},
	}), nil
}

func dialWindow(t *testing.T, h *windowHost) *host.Host {
	t.Helper()
	mux := http.NewServeMux()
	mux.Handle(numenv1connect.NewHostWindowServiceHandler(h))
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	return host.NewHost(hostcall.Endpoint{BaseURL: server.URL, Token: "tok"})
}

func TestClientFocusesANoteAndReadsWhatTheHostFocused(t *testing.T) {
	h := &windowHost{}
	c := dialWindow(t, h)

	got, err := c.Window.FocusNote(t.Context(), "notes/Heron.md")
	if err != nil {
		t.Fatal(err)
	}
	want := host.FocusedNote{Path: "notes/Heron.md", Title: "Gray Heron", ID: "01J8HERON0000000000000000"}
	if got != want {
		t.Errorf("focused %+v, want %+v", got, want)
	}
	if len(h.notes) != 1 || h.notes[0].GetPath() != "notes/Heron.md" || h.authHeader != "Bearer tok" {
		t.Errorf("the host received %v with %q", h.notes, h.authHeader)
	}
}

func TestClientSendsTheSpansInTheirOrder(t *testing.T) {
	h := &windowHost{}
	c := dialWindow(t, h)

	if err := c.Window.FocusFile(t.Context(), "library/Birds.pdf", []host.ByteSpan{{Start: 1500, Length: 80}, {Start: 400, Length: 700}}); err != nil {
		t.Fatal(err)
	}
	if len(h.focusRequests) != 1 {
		t.Fatalf("the host received %d times, want once", len(h.focusRequests))
	}
	r := h.focusRequests[0]
	spans := r.GetSpans()
	if r.GetPath() != "library/Birds.pdf" || len(spans) != 2 ||
		spans[0].GetStart() != 1500 || spans[0].GetEnd() != 1580 || spans[1].GetStart() != 400 || spans[1].GetEnd() != 1100 {
		t.Errorf("the host received %v", r)
	}
}

func TestClientReadsTheOpenTabsWithThePlaceEachReaderReported(t *testing.T) {
	h := &windowHost{}
	c := dialWindow(t, h)

	tabs, activeID, err := c.Window.ReadOpenTabs(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	want := []host.OpenTab{
		{ID: "tab-1", Kind: "note", Path: "notes/Heron.md", Title: "Gray Heron"},
		{ID: "tab-2", Kind: "reader:reader-pdf", Path: "library/Birds.pdf", Title: "Birds", Place: `{"page":4,"pageCount":80}`},
		{ID: "tab-3", Kind: "recording", Path: "talks/Heron Talk.mp3", Title: "Heron Talk", Place: `{"positionSeconds":0}`},
		{ID: "tab-4", Kind: "reader:reader-epub", Path: "library/Marsh.epub", Title: "Marsh", Place: `{"cfi":"epubcfi(/6/4!/4/2/1:0)","chapter":"The Reed Beds"}`},
	}
	if !reflect.DeepEqual(tabs, want) || activeID != "tab-2" {
		t.Errorf("read %s with %q active, want %s with tab-2", formatTabs(tabs), activeID, formatTabs(want))
	}
}

func formatTabs(tabs []host.OpenTab) string {
	var b strings.Builder
	for _, tab := range tabs {
		fmt.Fprintf(&b, "%+v; ", tab)
	}
	return b.String()
}

func TestClientReturnsTheErrorsOfTheWindowCalls(t *testing.T) {
	for name, tc := range map[string]struct {
		h    *windowHost
		want error
	}{
		"no window":         {&windowHost{code: v1.ErrorCode_ERROR_CODE_NO_WINDOW}, host.ErrNoWindow},
		"not found":         {&windowHost{code: v1.ErrorCode_ERROR_CODE_NOT_FOUND}, host.ErrNotExist},
		"permission denied": {&windowHost{status: connect.NewError(connect.CodePermissionDenied, errors.New("plugin lacks window:focus"))}, host.ErrPermissionDenied},
	} {
		t.Run(name, func(t *testing.T) {
			c := dialWindow(t, tc.h)
			ctx := t.Context()

			if _, err := c.Window.FocusNote(ctx, "notes/Heron.md"); !errors.Is(err, tc.want) {
				t.Errorf("FocusNote got %v, want %v", err, tc.want)
			}
			if err := c.Window.FocusFile(ctx, "library/Birds.pdf", nil); !errors.Is(err, tc.want) {
				t.Errorf("FocusFile got %v, want %v", err, tc.want)
			}
			if errors.Is(tc.want, host.ErrNotExist) {
				return
			}
			if _, _, err := c.Window.ReadOpenTabs(ctx); !errors.Is(err, tc.want) {
				t.Errorf("ReadOpenTabs got %v, want %v", err, tc.want)
			}
		})
	}
}

func TestClientReturnsAnInvalidSpanAsTheHostRejectedIt(t *testing.T) {
	h := &windowHost{status: connect.NewError(connect.CodeInvalidArgument, errors.New("highlight at most 8 places of one document"))}
	c := dialWindow(t, h)

	err := c.Window.FocusFile(t.Context(), "library/Birds.pdf", []host.ByteSpan{{Start: -1, Length: 4}})
	if connect.CodeOf(err) != connect.CodeInvalidArgument {
		t.Errorf("got %v, want the invalid argument the host returned", err)
	}
}

func TestClientRejectsSpanPast32BitsWithoutCallingHost(t *testing.T) {
	for name, span := range map[string]host.ByteSpan{
		"a start past the range":  {Start: 1<<32 + 5, Length: 4},
		"a length past the range": {Start: 5, Length: math.MaxInt32 + 1},
		"a start below the range": {Start: math.MinInt32 - 1, Length: 4},
	} {
		t.Run(name, func(t *testing.T) {
			h := &windowHost{}
			c := dialWindow(t, h)

			if err := c.Window.FocusFile(t.Context(), "library/Birds.pdf", []host.ByteSpan{span}); err == nil {
				t.Error("the passage was sent")
			}
			if len(h.focusRequests) != 0 {
				t.Errorf("the host received %v", h.focusRequests)
			}
		})
	}
}
