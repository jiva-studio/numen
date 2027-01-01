package vault

import (
	"context"
	"errors"
	"testing"

	"connectrpc.com/connect"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
	"github.com/jiva-studio/numen/libs/shared/note/edit"
	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
)

type recordedEdits struct {
	LinkEditor
	writes []plugin.FrontmatterWrite
	added  []plugin.LinkAddition
	err    error
}

func (e *recordedEdits) WriteFrontmatter(_ context.Context, writes []plugin.FrontmatterWrite) ([]plugin.FrontmatterResult, error) {
	e.writes = writes
	return []plugin.FrontmatterResult{
		{Stat: domain.FileStat{Path: "a.md", Version: 3}}, {Err: edit.ErrStale}, {Err: plugin.ErrNotAttempted},
	}, e.err
}

func (e *recordedEdits) AddLinks(_ context.Context, additions []plugin.LinkAddition) ([]plugin.LinkResult, error) {
	e.added = additions
	return []plugin.LinkResult{
		{Stat: domain.FileStat{Path: "a.md", Version: 3}}, {Err: edit.ErrStale}, {Err: plugin.ErrNotAttempted},
	}, e.err
}

func TestFrontmatterReportsEachWriteAndRejectsInvalidValues(t *testing.T) {
	t.Parallel()
	edits := &recordedEdits{}
	handler := arrangeCalls{createFileCalls(getCaller(), &Access{LinkEditor: edits}).calls}
	ctx := t.Context()
	for _, raw := range []string{"null", "[]", "{"} {
		req := connect.NewRequest(&v1.WriteFrontmatterRequest{Notes: []*v1.NoteFrontmatterWrite{{Path: "a.md", Values: []byte(raw)}}})
		if _, err := handler.WriteFrontmatter(ctx, req); connect.CodeOf(err) != connect.CodeInvalidArgument || len(edits.writes) != 0 {
			t.Errorf("values %q = %v, writes = %v", raw, err, edits.writes)
		}
	}
	req := connect.NewRequest(&v1.WriteFrontmatterRequest{Notes: []*v1.NoteFrontmatterWrite{
		{Path: "a.md", Values: []byte("{\"title\":\"Alpha\"}"), Baseline: &v1.FileStat{Path: "a.md", Version: 2}},
		{Path: "b.md", Values: []byte("{}")}, {Path: "c.md", Values: []byte("{}")},
	}})
	got, err := handler.WriteFrontmatter(ctx, req)
	if err != nil || len(edits.writes) != 3 || edits.writes[0].Values["title"] != "Alpha" || edits.writes[0].Baseline.Version != 2 {
		t.Fatalf("writes = %+v, err = %v", edits.writes, err)
	}
	results := got.Msg.GetResults()
	if len(results) != 3 || results[0].GetStat().GetVersion() != 3 || results[1].GetError() != v1.ErrorCode_ERROR_CODE_CONFLICT || results[2].GetError() != v1.ErrorCode_ERROR_CODE_NOT_ATTEMPTED {
		t.Errorf("write results = %v", results)
	}
	edits.err = errors.New("index failed")
	if _, err := handler.WriteFrontmatter(ctx, req); connect.CodeOf(err) != connect.CodeInternal {
		t.Errorf("failed write = %v", err)
	}
}

func TestLinkAdditionsPreserveTargetAndPerNoteErrors(t *testing.T) {
	t.Parallel()
	edits := &recordedEdits{}
	handler := arrangeCalls{createFileCalls(getCaller(), &Access{LinkEditor: edits}).calls}
	req := connect.NewRequest(&v1.HostLinkServiceAddLinksRequest{Links: []*v1.HostLinkAddition{
		{From: "a.md", To: "[[Beta]]", Role: v1.Role_ROLE_PARENT, Label: "parent"},
		{From: "b.md", To: "[[Gamma]]"}, {From: "c.md", To: "[[Delta]]"},
	}})
	got, err := handler.AddLinks(t.Context(), req)
	if err != nil || len(edits.added) != 3 || edits.added[0].Link.Target.Value != "Beta" || edits.added[0].Link.Role != domain.RoleParent || edits.added[0].Link.Label != "parent" {
		t.Fatalf("additions = %+v, err = %v", edits.added, err)
	}
	results := got.Msg.GetResults()
	if len(results) != 3 || results[0].GetStat().GetVersion() != 3 || results[1].GetError() != v1.ErrorCode_ERROR_CODE_CONFLICT || results[2].GetError() != v1.ErrorCode_ERROR_CODE_NOT_ATTEMPTED {
		t.Errorf("add results = %v", results)
	}
}

func TestRelatedNoteValidatesRoleAndRelativePath(t *testing.T) {
	t.Parallel()
	for _, req := range []*v1.HostNoteServiceCreateRelatedNoteRequest{
		{From: "a.md", Role: v1.Role_ROLE_UNSPECIFIED},
		{From: ".", Role: v1.Role_ROLE_PARENT},
		{From: "../a.md", Role: v1.Role_ROLE_PARENT},
		{From: "a\\b.md", Role: v1.Role_ROLE_PARENT},
	} {
		if _, err := readRelatedNote(req); !errors.Is(err, domain.ErrNotCreatable) {
			t.Errorf("invalid request %v = %v", req, err)
		}
	}
	req := &v1.HostNoteServiceCreateRelatedNoteRequest{From: "folder/a.md", Role: v1.Role_ROLE_CHILD, Title: "Child"}
	note, err := readRelatedNote(req)
	if err != nil || note.From != "folder/a.md" || note.Role != domain.RoleChild || note.Title != "Child" {
		t.Errorf("related note = %+v, %v", note, err)
	}
}

func TestOversizedNoteAndLinkBatchesAreRejectedBeforeEditing(t *testing.T) {
	t.Parallel()
	handler := arrangeCalls{createFileCalls(getCaller(), nil).calls}
	ctx := t.Context()
	paths := make([]string, batchLimit+1)
	if _, err := handler.MoveNotes(ctx, connect.NewRequest(&v1.HostNoteServiceMoveNotesRequest{Paths: paths})); connect.CodeOf(err) != connect.CodeInvalidArgument {
		t.Errorf("move = %v", err)
	}
	if _, err := handler.RemoveNotes(ctx, connect.NewRequest(&v1.HostNoteServiceRemoveNotesRequest{Paths: paths})); connect.CodeOf(err) != connect.CodeInvalidArgument {
		t.Errorf("remove = %v", err)
	}
	links := make([]*v1.HostLinkAddition, batchLimit+1)
	if _, err := handler.AddLinks(ctx, connect.NewRequest(&v1.HostLinkServiceAddLinksRequest{Links: links})); connect.CodeOf(err) != connect.CodeInvalidArgument {
		t.Errorf("links = %v", err)
	}
	notes := make([]*v1.NoteFrontmatterWrite, frontmatterWriteLimit+1)
	if _, err := handler.WriteFrontmatter(ctx, connect.NewRequest(&v1.WriteFrontmatterRequest{Notes: notes})); connect.CodeOf(err) != connect.CodeInvalidArgument {
		t.Errorf("frontmatter = %v", err)
	}
}
