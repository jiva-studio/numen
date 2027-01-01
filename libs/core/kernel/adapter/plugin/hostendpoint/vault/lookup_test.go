package vault

import (
	"context"
	"errors"
	"io/fs"
	"slices"
	"testing"

	"connectrpc.com/connect"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/filechange"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/frontmatter"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
)

type recordedLookup struct {
	err       error
	name      string
	kind      domain.NoteType
	path      string
	addresses []string
}

func (l *recordedLookup) GetNotes(_ context.Context, _ []string) (map[string]domain.NoteRef, error) {
	return map[string]domain.NoteRef{
		"a.md": {Path: "a.md", Title: "Alpha", ID: "one"},
		"b.md": {Path: "b.md", Title: "Beta", ID: "two"},
	}, l.err
}

func (l *recordedLookup) GetTypes(_ context.Context, _ []string) (map[string]domain.NoteType, error) {
	return map[string]domain.NoteType{"a.md": "draft"}, l.err
}

func (l *recordedLookup) ListNamedPaths(_ context.Context, name string) ([]string, error) {
	l.name = name
	return []string{"a.md"}, l.err
}

func (l *recordedLookup) ListPathsOfType(_ context.Context, kind domain.NoteType) ([]string, error) {
	l.kind = kind
	return []string{"b.md"}, l.err
}

func (l *recordedLookup) ListLinks(_ context.Context, path string) ([]domain.ResolvedLink, error) {
	l.path = path
	return []domain.ResolvedLink{{From: "a.md", To: "b.md", ToVault: "v2", Link: domain.Link{Target: domain.ParseAddress("Beta"), Role: domain.RoleParent}}}, l.err
}

func (l *recordedLookup) ListBacklinks(ctx context.Context, path string) ([]domain.ResolvedLink, error) {
	return l.ListLinks(ctx, path)
}

func (l *recordedLookup) ResolveLinks(ctx context.Context, path string, addresses []string) (map[string]domain.ResolvedLink, error) {
	l.addresses = addresses
	links, err := l.ListLinks(ctx, path)
	return map[string]domain.ResolvedLink{"Beta": links[0]}, err
}

func TestNoteLookupsKeepRequestedOrderAndLookupArguments(t *testing.T) {
	t.Parallel()
	index := &recordedLookup{}
	handler := lookupsCalls{createFileCalls(getCaller(), &Access{Notes: index}).calls}
	ctx := t.Context()
	refs, err := handler.ListNoteRefs(ctx, connect.NewRequest(&v1.ListNoteRefsRequest{Paths: []string{"b.md", "unknown.md", "a.md"}}))
	if err != nil || len(refs.Msg.GetNotes()) != 2 || refs.Msg.GetNotes()[0].GetPath() != "b.md" || refs.Msg.GetNotes()[0].GetIdentifier() != "two" || refs.Msg.GetNotes()[1].GetTitle() != "Alpha" {
		t.Errorf("refs = %v, %v", refs, err)
	}
	types, err := handler.ListNoteTypes(ctx, connect.NewRequest(&v1.ListNoteTypesRequest{Paths: []string{"a.md"}}))
	if err != nil || types.Msg.GetTypes()["a.md"] != "draft" {
		t.Errorf("types = %v, %v", types, err)
	}
	named, err := handler.ListNamedPaths(ctx, connect.NewRequest(&v1.ListNamedPathsRequest{Name: "Alpha"}))
	if err != nil || index.name != "Alpha" || !slices.Equal(named.Msg.GetPaths(), []string{"a.md"}) {
		t.Errorf("named paths = %v, %v", named, err)
	}
	typed, err := handler.ListPathsOfType(ctx, connect.NewRequest(&v1.ListPathsOfTypeRequest{Type: "draft"}))
	if err != nil || index.kind != "draft" || !slices.Equal(typed.Msg.GetPaths(), []string{"b.md"}) {
		t.Errorf("typed paths = %v, %v", typed, err)
	}
}

func TestLinkLookupsRetainTargetVaultAndInverseRole(t *testing.T) {
	t.Parallel()
	index := &recordedLookup{}
	handler := lookupsCalls{createFileCalls(getCaller(), &Access{Links: index}).calls}
	ctx := t.Context()
	links, err := handler.ListLinks(ctx, connect.NewRequest(&v1.ListLinksRequest{Path: "a.md"}))
	if err != nil || len(links.Msg.GetLinks()) != 1 || links.Msg.GetLinks()[0].GetToVault() != "v2" || links.Msg.GetLinks()[0].GetTargetValue() != "Beta" || index.path != "a.md" {
		t.Errorf("links = %v, %v", links, err)
	}
	back, err := handler.ListBacklinks(ctx, connect.NewRequest(&v1.HostLinkServiceListBacklinksRequest{Path: "b.md"}))
	if err != nil || len(back.Msg.GetLinks()) != 1 || readRole(back.Msg.GetLinks()[0].GetSourceRole()) != domain.RoleChild || index.path != "b.md" {
		t.Errorf("backlinks = %v, %v", back, err)
	}
	resolved, err := handler.ResolveLinks(ctx, connect.NewRequest(&v1.ResolveLinksRequest{Path: "a.md", Addresses: []string{"Beta"}}))
	if err != nil || resolved.Msg.GetLinks()["Beta"].GetTo() != "b.md" || !slices.Equal(index.addresses, []string{"Beta"}) {
		t.Errorf("resolution = %v, %v", resolved, err)
	}
}

func TestMetadataLookupsReportMissingVaultAndIndexErrors(t *testing.T) {
	t.Parallel()
	index := &recordedLookup{err: fs.ErrNotExist}
	for _, test := range []struct {
		access *Access
		code   v1.ErrorCode
	}{
		{nil, noVault},
		{&Access{Notes: index, Links: index}, v1.ErrorCode_ERROR_CODE_NOT_FOUND},
	} {
		handler := lookupsCalls{createFileCalls(getCaller(), test.access).calls}
		ctx := t.Context()
		refs, err := handler.ListNoteRefs(ctx, connect.NewRequest(&v1.ListNoteRefsRequest{}))
		if err != nil || refs.Msg.GetError() != test.code || len(refs.Msg.GetNotes()) != 0 {
			t.Errorf("refs = %v, %v", refs, err)
		}
		types, err := handler.ListNoteTypes(ctx, connect.NewRequest(&v1.ListNoteTypesRequest{}))
		if err != nil || types.Msg.GetError() != test.code || len(types.Msg.GetTypes()) != 0 {
			t.Errorf("types = %v, %v", types, err)
		}
		named, err := handler.ListNamedPaths(ctx, connect.NewRequest(&v1.ListNamedPathsRequest{}))
		if err != nil || named.Msg.GetError() != test.code || len(named.Msg.GetPaths()) != 0 {
			t.Errorf("named = %v, %v", named, err)
		}
		typed, err := handler.ListPathsOfType(ctx, connect.NewRequest(&v1.ListPathsOfTypeRequest{}))
		if err != nil || typed.Msg.GetError() != test.code || len(typed.Msg.GetPaths()) != 0 {
			t.Errorf("typed = %v, %v", typed, err)
		}
		links, err := handler.ListLinks(ctx, connect.NewRequest(&v1.ListLinksRequest{}))
		if err != nil || links.Msg.GetError() != test.code || len(links.Msg.GetLinks()) != 0 {
			t.Errorf("links = %v, %v", links, err)
		}
		back, err := handler.ListBacklinks(ctx, connect.NewRequest(&v1.HostLinkServiceListBacklinksRequest{}))
		if err != nil || back.Msg.GetError() != test.code || len(back.Msg.GetLinks()) != 0 {
			t.Errorf("back = %v, %v", back, err)
		}
		resolved, err := handler.ResolveLinks(ctx, connect.NewRequest(&v1.ResolveLinksRequest{}))
		if err != nil || resolved.Msg.GetError() != test.code || len(resolved.Msg.GetLinks()) != 0 {
			t.Errorf("resolved = %v, %v", resolved, err)
		}
	}
}

type recordedPages struct {
	frontmatterQuery frontmatter.Query
	changeQuery      filechange.Query
	err              error
}

func (p *recordedPages) ReadFrontmatter(_ context.Context, q frontmatter.Query) (frontmatter.Page, error) {
	p.frontmatterQuery = q
	return frontmatter.Page{
		Notes: []frontmatter.Note{{Path: "a.md", SourceID: 4, Values: map[string]any{"title": "Alpha"}}},
		After: "a.md", Cursor: filechange.Cursor{FeedID: "feed", Seq: 9},
	}, p.err
}

func (p *recordedPages) ListFileChanges(_ context.Context, q filechange.Query) (filechange.Page, error) {
	p.changeQuery = q
	return filechange.Page{
		Changes: []filechange.Change{{Path: "a.md", SourceID: 4, Seq: 10, Event: "write", Hash: "hash", Size: 42, ModifiedAt: 123}},
		Next:    filechange.Cursor{FeedID: "feed", Seq: 11}, HasMore: true,
	}, p.err
}

func TestMetadataPagesPreserveTheCursorAndRejectInvalidQueries(t *testing.T) {
	t.Parallel()
	index := &recordedPages{}
	handler := lookupsCalls{createFileCalls(getCaller(), &Access{Frontmatter: index, FileChanges: index}).calls}
	ctx := t.Context()
	req := connect.NewRequest(&v1.ReadFrontmatterRequest{PageToken: "before.md", PageSize: 5, Keys: []string{"title"}})
	page, err := handler.ReadFrontmatter(ctx, req)
	if err != nil || len(page.Msg.GetNotes()) != 1 || string(page.Msg.GetNotes()[0].GetValues()) != "{\"title\":\"Alpha\"}" ||
		page.Msg.GetNextPageToken() != "a.md" || page.Msg.GetCursor().GetSeq() != 9 ||
		index.frontmatterQuery.After != "before.md" || index.frontmatterQuery.Limit != 5 {
		t.Errorf("frontmatter = %v, %v, query = %+v", page, err, index.frontmatterQuery)
	}
	changes := connect.NewRequest(&v1.ListFileChangesRequest{Since: &v1.FileChangeCursor{FeedId: "feed", Seq: 9}, Limit: 8})
	feed, err := handler.ListFileChanges(ctx, changes)
	if err != nil || len(feed.Msg.GetChanges()) != 1 || feed.Msg.GetChanges()[0].GetSourceId() != 4 ||
		feed.Msg.GetChanges()[0].GetMtime() != 123 || feed.Msg.GetNext().GetSeq() != 11 ||
		!feed.Msg.GetHasMore() || index.changeQuery.Since.Seq != 9 || index.changeQuery.Limit != 8 {
		t.Errorf("changes = %v, %v, query = %+v", feed, err, index.changeQuery)
	}
	index.err = frontmatter.ErrInvalidQuery
	if _, err := handler.ReadFrontmatter(ctx, req); connect.CodeOf(err) != connect.CodeInvalidArgument {
		t.Errorf("invalid frontmatter query = %v", err)
	}
	index.err = filechange.ErrInvalidQuery
	if _, err := handler.ListFileChanges(ctx, changes); connect.CodeOf(err) != connect.CodeInvalidArgument {
		t.Errorf("invalid change query = %v", err)
	}
	index.err = errors.New("index unavailable")
	if _, err := handler.ListFileChanges(ctx, changes); connect.CodeOf(err) != connect.CodeInternal {
		t.Errorf("index failure = %v", err)
	}
}
