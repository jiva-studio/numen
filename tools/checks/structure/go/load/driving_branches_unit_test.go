package load

import (
	"go/ast"
	"go/token"
	"go/types"
	"strings"
	"testing"
)

func TestBranchScopeAndDomainDataPredicates(t *testing.T) {
	scope := NewBranchScope("fixture/kernel", "fixture/plugins/", "fixture")
	for _, tc := range []struct {
		path string
		want bool
	}{
		{"fixture/kernel/adapter/window/editor", true},
		{"fixture/kernel/internal/adapterlib/wire/codec", true},
		{"fixture/kernel/adapter/plugin/host/notes", true},
		{"fixture/kernel/adapter/plugin/loader", false},
		{"fixture/plugins/todos/backend/wire/rpc", true},
		{"fixture/plugins/todos/backend/service", false},
		{"fixture/other/backend/wire", false},
	} {
		if got := scope.HasPackage(tc.path); got != tc.want {
			t.Errorf("HasPackage(%q) = %v, want %v", tc.path, got, tc.want)
		}
	}

	// isTransportType
	httpPkg := types.NewPackage("net/http", "http")
	httpReq := types.NewNamed(types.NewTypeName(token.NoPos, httpPkg, "Request", nil), types.NewStruct(nil, nil), nil)
	ctxPkg := types.NewPackage("context", "context")
	ctxType := types.NewNamed(types.NewTypeName(token.NoPos, ctxPkg, "Context", nil), types.NewInterfaceType(nil, nil), nil)
	connPkg := types.NewPackage("connectrpc.com/connect", "connect")
	streamType := types.NewNamed(types.NewTypeName(token.NoPos, connPkg, "ServerStream", nil), types.NewStruct(nil, nil), nil)
	nonStream := types.NewNamed(types.NewTypeName(token.NoPos, connPkg, "Request", nil), types.NewStruct(nil, nil), nil)
	if !isTransportType(types.NewPointer(httpReq)) || !isTransportType(ctxType) || !isTransportType(streamType) {
		t.Error("isTransportType failed for valid transport types")
	}
	if isTransportType(nonStream) || isTransportType(types.Typ[types.Int]) || isTransportType(types.Universe.Lookup("error").Type()) {
		t.Error("isTransportType returned true for non-transport type")
	}

	// isDomainData unwrapping pointer, slice, array, map, chan.
	domPkg := types.NewPackage("fixture/kernel/domain/note", "note")
	domStruct := types.NewNamed(types.NewTypeName(token.NoPos, domPkg, "Note", nil), types.NewStruct(nil, nil), nil)
	wrapped := types.NewPointer(types.NewSlice(types.NewArray(types.NewMap(types.Typ[types.String], types.NewChan(types.SendRecv, domStruct)), 2)))
	if !isDomainData(wrapped) {
		t.Error("isDomainData(wrapped domain struct) = false, want true")
	}
	if isDomainData(types.Typ[types.String]) {
		t.Error("isDomainData(string) = true, want false")
	}
	domIface := types.NewNamed(types.NewTypeName(token.NoPos, domPkg, "Iface", nil), types.NewInterfaceType(nil, nil), nil)
	if isDomainData(domIface) {
		t.Error("isDomainData(domain interface) = true, want false")
	}
	if isDomainData(types.Universe.Lookup("error").Type()) {
		t.Error("isDomainData(error) = true, want false")
	}

	// isDrop / isBracket / getTypeSwitchSubject edge cases.
	if isDrop(nil) || isDrop([]ast.Stmt{&ast.BranchStmt{Tok: token.BREAK}}) {
		t.Error("isDrop returned true for empty or break")
	}
	if !isDrop([]ast.Stmt{&ast.BranchStmt{Tok: token.CONTINUE}}) {
		t.Error("isDrop returned false for single continue")
	}
	if isBracket(&ast.IfStmt{Body: &ast.BlockStmt{}}) {
		t.Error("isBracket(empty body) = true, want false")
	}
	if getTypeSwitchSubject(&ast.EmptyStmt{}) != nil {
		t.Error("getTypeSwitchSubject(EmptyStmt) != nil")
	}
}

func TestDrivingBranchesAndSequencedCollaboratorsOnTypedFixture(t *testing.T) {
	dir := WriteTreeFixture(t, map[string]string{
		"kernel/domain/note/note.go": `package note
type Note struct {
	ID    string
	Count int
	Items []string
}
`,
		"kernel/usecase/save/save.go": `package save
import (
	"context"
	"fixture/kernel/domain/note"
)
type Service struct{}
func (*Service) Execute(ctx context.Context, id string) (note.Note, error) {
	return note.Note{ID: id}, nil
}
func (*Service) Query(id string) note.Note {
	return note.Note{ID: id}
}
func (*Service) Act(id string) error { return nil }
func (*Service) PureCheck() bool     { return true }
`,
		"kernel/usecase/other/other.go": `package other
import "context"
type Service struct{}
func (*Service) Execute(ctx context.Context, id string) error { return nil }
`,
		"kernel/adapter/window/editor/handler.go": `package editor

import (
	"context"
	"math"
	"net/http"

	"fixture/kernel/domain/note"
	"fixture/kernel/usecase/other"
	"fixture/kernel/usecase/save"
)

type protoMsg struct{}
func (*protoMsg) ProtoReflect() {}

var globalCounter int

type Handler struct {
	svc   *save.Service
	other *other.Service
	fn    func(context.Context, string) error
	count int
	msg   *protoMsg
}

func (h *Handler) localMethod() {}

// Deciding if over tainted data via AssignStmt, ValueSpec, and outer state IncDec/Assign + Go/Defer/Send.
func (h *Handler) BranchesOverData(ctx context.Context, req *http.Request, ch chan int) {
	n, _ := h.svc.Execute(ctx, "a")
	var copyN = n
	if copyN.Count > 0 {
		h.count++
	}
	if copyN.ID != "" {
		globalCounter = 1
	}
	// Absence guard (== nil) and math bound guard should NOT be reported.
	var np *note.Note
	if np != nil {
		h.count++
	}
	if copyN.Count < math.MaxInt && copyN.Count > math.MinInt {
		h.count++
	}
	// Transport lookup guard should NOT be reported.
	if h.svc.Query(req.URL.Path).ID != "" {
		_ = h.svc.PureCheck()
	}
	// Defer-only bracket should NOT be reported.
	if copyN.Count > 1 {
		defer h.localMethod()
	}
	// Else block acting and continue drop.
	for range copyN.Items {
		if copyN.Count == 2 {
			continue
		} else {
			h.count++
		}
	}
	// Switch with tag, switch without tag (case expr data) + drop clause, type switch (assign and expr).
	switch copyN.ID {
	case "x":
		go h.localMethod()
	}
	switch {
	case copyN.Count == 3:
		ch <- 1
	}
	var anyVal any = copyN
	switch anyVal.(type) {
	case note.Note:
		_ = h.svc.Act("x")
	}
	switch v := anyVal.(type) {
	case note.Note:
		_ = v
		_ = h.fn(ctx, "y")
	}
	// Range acting over domain slice.
	for _, item := range copyN.Items {
		_ = item
		_ = h.svc.Act("z")
	}
	// Proto message method is not repository behavior.
	h.msg.ProtoReflect()
}

// Sequences svc -> other via AssignStmt, ValueSpec, and RangeStmt.
func (h *Handler) SequencesTwo(ctx context.Context) {
	n, _ := h.svc.Execute(ctx, "a")
	var id = n.ID
	_ = h.other.Execute(ctx, id)
	for _, item := range n.Items {
		_ = h.fn(ctx, item)
	}
}

// Package-level function (no receiver) is skipped by ListSequencedCollaborators.
func freeHelper() {}
`,
	})

	pkgs := LoadFixture(t, dir)
	scope := NewBranchScope("fixture/kernel", "fixture/plugins/", "fixture")

	branches, branchFns := ListBranchesOverData(pkgs, scope)
	if branchFns != 5 {
		t.Errorf("ListBranchesOverData functions = %d, want 5", branchFns)
	}
	branchNames := make([]string, len(branches))
	for i, f := range branches {
		branchNames[i] = f.Name
	}
	joinedBranches := strings.Join(branchNames, "\n")
	for _, want := range []string{
		"BranchesOverData if over copyN.Count > 0",
		"BranchesOverData if over copyN.ID != \"\"",
		"BranchesOverData if over copyN.Count == 2",
		"BranchesOverData switch over copyN.ID",
		"BranchesOverData switch over copyN.Count == 3",
		"BranchesOverData switch over anyVal",
		"BranchesOverData range over copyN.Items",
	} {
		if !strings.Contains(joinedBranches, want) {
			t.Errorf("missing branch finding %q in:\n%s", want, joinedBranches)
		}
	}
	for _, unwanted := range []string{
		"np != nil",
		"math.MaxInt",
		"copyN.Count > 1",
	} {
		if strings.Contains(joinedBranches, unwanted) {
			t.Errorf("unexpected guarded/bracketed branch %q in:\n%s", unwanted, joinedBranches)
		}
	}

	seqs, seqFns := ListSequencedCollaborators(pkgs, scope)
	if seqFns != 4 {
		t.Errorf("ListSequencedCollaborators functions = %d, want 4", seqFns)
	}
	if len(seqs) != 1 || !strings.Contains(seqs[0].Name, "SequencesTwo sequences fn, other, svc") {
		t.Errorf("ListSequencedCollaborators = %+v, want SequencesTwo sequences fn, other, svc", seqs)
	}
}
