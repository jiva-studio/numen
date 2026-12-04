package host_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"reflect"
	"slices"
	"testing"

	"connectrpc.com/connect"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/hostcall"
	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
)

// frontmatterHost answers ReadFrontmatter with the notes it holds and records the request.
type frontmatterHost struct {
	unimplementedHost
	asked     *v1.ReadFrontmatterRequest
	vault     string
	refused   bool
	rpcErr    error
	callError v1.ErrorCode
	isBadJSON bool
}

func (h *frontmatterHost) ReadFrontmatter(
	_ context.Context, req *connect.Request[v1.ReadFrontmatterRequest],
) (*connect.Response[v1.ReadFrontmatterResponse], error) {
	h.asked, h.vault = req.Msg, req.Header().Get("Numen-Vault")
	if h.rpcErr != nil {
		return nil, h.rpcErr
	}
	if h.refused {
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("1001 paths, at most 1000"))
	}
	if h.callError != 0 {
		return connect.NewResponse(&v1.ReadFrontmatterResponse{Error: h.callError}), nil
	}
	if h.isBadJSON {
		return connect.NewResponse(&v1.ReadFrontmatterResponse{
			Notes: []*v1.NoteFrontmatter{{Path: "bad.md", Values: []byte("{bad")}},
		}), nil
	}
	return connect.NewResponse(&v1.ReadFrontmatterResponse{
		Notes:         []*v1.NoteFrontmatter{{Path: "a.md", Values: []byte(`{"tags":["river","lake"]}`)}, {Path: "b.md", Values: []byte(`{}`)}},
		NextPageToken: "b.md",
	}), nil
}

func frontmatterClientTo(t *testing.T, h *frontmatterHost) *host.Host {
	t.Helper()
	server := httptest.NewServer(handler(h))
	t.Cleanup(server.Close)
	return host.NewHost(hostcall.Endpoint{BaseURL: server.URL, Token: "tok"})
}

func TestReadFrontmatterSendsTheQueryAndReadsTheValues(t *testing.T) {
	h := &frontmatterHost{}

	page, err := frontmatterClientTo(t, h).With("v2").Notes.ReadFrontmatter(t.Context(), host.FrontmatterQuery{
		Paths: []string{"a.md", "b.md"}, Keys: []string{"tags"}, PageSize: 2, PageToken: "0.md",
	})

	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(h.asked.GetPaths(), []string{"a.md", "b.md"}) || !slices.Equal(h.asked.GetKeys(), []string{"tags"}) ||
		h.asked.GetPageSize() != 2 || h.asked.GetPageToken() != "0.md" || h.vault != "v2" {
		t.Errorf("asked %v of %q", h.asked, h.vault)
	}
	if len(page.Notes) != 2 || page.NextPageToken != "b.md" || page.Notes[0].Path != "a.md" ||
		!reflect.DeepEqual(page.Notes[0].Values["tags"], []any{"river", "lake"}) || len(page.Notes[1].Values) != 0 {
		t.Errorf("read %+v", page)
	}
}

func TestReadFrontmatterOverTheLimitsIsItsOwnError(t *testing.T) {
	_, err := frontmatterClientTo(t, &frontmatterHost{refused: true}).Notes.ReadFrontmatter(t.Context(), host.FrontmatterQuery{})

	if !errors.Is(err, host.ErrInvalidFrontmatterQuery) || connect.CodeOf(err) != connect.CodeInvalidArgument {
		t.Errorf("got %v, want wrapped ErrInvalidFrontmatterQuery with CodeInvalidArgument", err)
	}
}

func TestReadFrontmatterClampsPageSizeAndHandlesErrors(t *testing.T) {
	h := &frontmatterHost{}
	if _, err := frontmatterClientTo(t, h).Notes.ReadFrontmatter(t.Context(), host.FrontmatterQuery{PageSize: (1 << 30) + 1}); err != nil {
		t.Fatal(err)
	}
	if h.asked.GetPageSize() != 1<<30 {
		t.Errorf("pageSize = %d, want %d", h.asked.GetPageSize(), 1<<30)
	}

	_, err := frontmatterClientTo(t, &frontmatterHost{rpcErr: connect.NewError(connect.CodeNotFound, errors.New("missing"))}).
		Notes.ReadFrontmatter(t.Context(), host.FrontmatterQuery{})
	if !errors.Is(err, host.ErrUnknownVault) {
		t.Errorf("rpc error = %v, want ErrUnknownVault", err)
	}

	_, err = frontmatterClientTo(t, &frontmatterHost{callError: v1.ErrorCode_ERROR_CODE_NO_VAULT}).
		Notes.ReadFrontmatter(t.Context(), host.FrontmatterQuery{})
	if !errors.Is(err, host.ErrNoVault) {
		t.Errorf("response error = %v, want ErrNoVault", err)
	}

	_, err = frontmatterClientTo(t, &frontmatterHost{isBadJSON: true}).
		Notes.ReadFrontmatter(t.Context(), host.FrontmatterQuery{})
	if syntaxErr, ok := errors.AsType[*json.SyntaxError](err); !ok {
		t.Fatalf("bad json error = %v (%v), want wrapped *json.SyntaxError", err, syntaxErr)
	}
}
