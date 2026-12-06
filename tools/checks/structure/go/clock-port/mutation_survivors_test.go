package clockport

import (
	"go/ast"
	"go/token"
	"go/types"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/tools/checks/structure/go/load"
	"golang.org/x/tools/go/packages"
)

func TestClockPortMutationSurvivors(t *testing.T) {
	dir := load.WriteFiles(t, map[string]string{
		"port/a_first.go": `package port

import "time"

const AConst = 1

type Clock interface {
	Now() time.Time
}

type TwoResults interface {
	Now() (time.Time, error)
}
`,
		"port/b_test.go": `package port

import "time"

type TestClock interface {
	Now() time.Time
}
`,
		"z_file/z.go": `package zfile

import "time"

type ValClock struct{}

func (ValClock) Now() time.Time {
	return time.Now()
}

type PtrClock struct{}

func (*PtrClock) Now() time.Time {
	return time.Now()
}

func (*PtrClock) Other() time.Time {
	return time.Now()
}

func FreeRead() time.Time {
	return time.Now()
}
`,
		"a_file/a.go": `package afile

import "time"

func EarlyRead() time.Time {
	return time.Now()
}
`,
	})

	pkgs := load.LoadPackages(t, dir, []string{"GOWORK=off"}, "./...")

	// Put a nil-Types package BEFORE the real packages so continue vs break is tested.
	withNilFirst := append([]*packages.Package{{PkgPath: "fixture/nilfirst"}}, pkgs...)
	ports := getClockPorts(withNilFirst)
	if len(ports) != 1 {
		t.Fatalf("getClockPorts(with nil first) = %d, want 1", len(ports))
	}

	// Reverse package order to verify getMachineClockReads sorts by position.
	reversed := slices.Clone(pkgs)
	slices.Reverse(reversed)
	reversedWithNil := append([]*packages.Package{{PkgPath: "fixture/nilfirst"}}, reversed...)
	reads := getMachineClockReads(reversedWithNil)
	if len(reads) != 5 {
		t.Fatalf("getMachineClockReads() = %+v (len %d), want 5", reads, len(reads))
	}
	for i := 1; i < len(reads); i++ {
		if reads[i-1].position > reads[i].position {
			t.Errorf("reads not sorted: %s > %s", reads[i-1].position, reads[i].position)
		}
	}

	sanctioned := 0
	for _, r := range reads {
		if r.isSanctioned {
			sanctioned++
		}
	}
	if sanctioned != 2 {
		t.Fatalf("sanctioned = %d, want 2 (ValClock.Now and PtrClock.Now)", sanctioned)
	}

	// Direct isClockMethod checks for decl.Body == nil, decl.Recv == nil, wrong name.
	emptyInfo := &types.Info{Defs: map[*ast.Ident]types.Object{}}
	if isClockMethod(&ast.FuncDecl{
		Recv: &ast.FieldList{},
		Name: &ast.Ident{Name: nowName},
		Body: nil,
	}, emptyInfo, ports) {
		t.Error("isClockMethod(nil body) = true, want false")
	}
	if isClockMethod(&ast.FuncDecl{
		Recv: nil,
		Name: &ast.Ident{Name: nowName},
		Body: &ast.BlockStmt{},
	}, emptyInfo, ports) {
		t.Error("isClockMethod(nil recv) = true, want false")
	}

	// Verify TwoResults signature is rejected by isClockSignature.
	timePkg := types.NewPackage("time", "time")
	timeNamed := types.NewNamed(types.NewTypeName(token.NoPos, timePkg, "Time", nil), types.NewStruct(nil, nil), nil)
	twoResSig := types.NewSignatureType(nil, nil, nil, nil, types.NewTuple(
		types.NewVar(token.NoPos, nil, "", timeNamed),
		types.NewVar(token.NoPos, nil, "", types.Universe.Lookup("error").Type()),
	), false)
	if isClockSignature(twoResSig) {
		t.Error("isClockSignature(2 results) = true, want false")
	}
}
