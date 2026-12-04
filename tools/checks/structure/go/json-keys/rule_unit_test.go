package jsonkeys

import (
	"go/ast"
	"go/token"
	"go/types"
	"path/filepath"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/tools/checks/structure/go/load"
	"golang.org/x/tools/go/packages"
)

func TestCamelCaseKeyBoundaries(t *testing.T) {
	for _, tc := range []struct {
		key  string
		want bool
	}{
		{"", false},
		{"a", true},
		{"z", true},
		{"aZ", true},
		{"aA", true},
		{"a0", true},
		{"a9", true},
		{"az", true},
		{"`", false},
		{"{", false},
		{"A", false},
		{"1", false},
		{"a`", false},
		{"a{", false},
		{"a@", false},
		{"a[", false},
		{"a/", false},
		{"a:", false},
		{"a_b", false},
	} {
		if got := isCamelCaseKey(tc.key); got != tc.want {
			t.Errorf("isCamelCaseKey(%q) = %v, want %v", tc.key, got, tc.want)
		}
	}
}

func TestHelpersPredicatesAndBoundaryChecks(t *testing.T) {
	if isImportingExternalWire(&packages.Package{Imports: map[string]*packages.Package{}}) {
		t.Error("isImportingExternalWire(empty) = true, want false")
	}
	if !isImportingExternalWire(&packages.Package{Imports: map[string]*packages.Package{"os/exec": {}}}) {
		t.Error("isImportingExternalWire(os/exec) = false, want true")
	}
	if !isImportingExternalWire(&packages.Package{Imports: map[string]*packages.Package{"net/http": {}}}) {
		t.Error("isImportingExternalWire(net/http) = false, want true")
	}

	// isCheckedNamedType: universe error (Pkg == nil), load.Wire, numen, fixture, third-party.
	errNamed, ok := types.Universe.Lookup("error").Type().(*types.Named)
	if !ok {
		t.Fatal("error is not *types.Named")
	}
	if isCheckedNamedType(errNamed) {
		t.Error("isCheckedNamedType(error) = true, want false")
	}
	makeNamed := func(pkgPath, name string) *types.Named {
		pkg := types.NewPackage(pkgPath, "p")
		tn := types.NewTypeName(token.NoPos, pkg, name, nil)
		return types.NewNamed(tn, types.NewStruct(nil, nil), nil)
	}
	if isCheckedNamedType(makeNamed(load.Wire+"/gen", "Msg")) {
		t.Error("isCheckedNamedType(wire) = true, want false")
	}
	if !isCheckedNamedType(makeNamed("github.com/jiva-studio/numen/libs/core", "Note")) {
		t.Error("isCheckedNamedType(numen) = false, want true")
	}
	if !isCheckedNamedType(makeNamed("fixture/app", "Item")) {
		t.Error("isCheckedNamedType(fixture) = false, want true")
	}
	if isCheckedNamedType(makeNamed("example.com/thirdparty", "Other")) {
		t.Error("isCheckedNamedType(thirdparty) = true, want false")
	}

	// isJSONBoundaryGeneric
	if isJSONBoundaryGeneric(types.NewVar(0, nil, "v", types.Typ[types.Int])) {
		t.Error("isJSONBoundaryGeneric(var) = true, want false")
	}
	if isJSONBoundaryGeneric(types.NewFunc(0, nil, "f", types.NewSignatureType(nil, nil, nil, nil, nil, false))) {
		t.Error("isJSONBoundaryGeneric(nil pkg) = true, want false")
	}
	sdkPkg := types.NewPackage("fixture/sdk", "sdk")
	if !isJSONBoundaryGeneric(types.NewFunc(0, sdkPkg, "Handle", types.NewSignatureType(nil, nil, nil, nil, nil, false))) {
		t.Error("isJSONBoundaryGeneric(fixture/sdk.Handle) = false, want true")
	}
	if isJSONBoundaryGeneric(types.NewFunc(0, sdkPkg, "Other", types.NewSignatureType(nil, nil, nil, nil, nil, false))) {
		t.Error("isJSONBoundaryGeneric(fixture/sdk.Other) = true, want false")
	}

	// isMarshalIndentCall on non-selector call.
	nonSel := &ast.CallExpr{Fun: ast.NewIdent("localFn")}
	if isMarshalIndentCall(nonSel, &types.Info{}) {
		t.Error("isMarshalIndentCall(non-selector) = true, want false")
	}
}

func TestJSONKeysRule_CoversBoundaryTypesExternalWireAndGeneratedFiles(t *testing.T) {
	dir := load.WriteFiles(t, map[string]string{
		"sdk/sdk.go": `package sdk

func Handle[Req, Res any](fn func(Req) Res) {}
`,
		"exthttp/http.go": `package exthttp

import "net/http"

var _ = http.MethodGet

type unexportedExt struct {
	SnakeField int ` + "`json:\"snake_field\"`" + `
}

type ExportedExt struct {
	BadExported int ` + "`json:\"bad_exported\"`" + `
}

var pkgVarExt = struct {
	IgnoredVar int ` + "`json:\"ignored_var\"`" + `
}{}

func localFn() {
	_ = struct {
		IgnoredLocal int ` + "`json:\"ignored_local\"`" + `
	}{}
}
`,
		"app/more.go": `package app

import (
	"encoding/json"
	"fixture/sdk"
)

type Embedded struct {
	OkField string ` + "`json:\"okField\"`" + `
}

type CustomMarshaler struct {
	UntaggedAllowed string
	BadTagged       string ` + "`json:\"bad_custom\"`" + `
}

func (*CustomMarshaler) MarshalJSON() ([]byte, error) { return nil, nil }

type TextMarshaler struct {
	UntaggedText string
}

func (*TextMarshaler) MarshalText() ([]byte, error) { return nil, nil }

type IgnoredNested struct {
	NoTag int
}

type DeepNested struct {
	MissingTag int
}

type NamedSlice []DeepNested

type Outer struct {
	Embedded
	unexported     DeepNested
	Skip           IgnoredNested ` + "`json:\"-\"`" + `
	Ptr            *DeepNested   ` + "`json:\"ptr\"`" + `
	Arr            [1]DeepNested ` + "`json:\"arr\"`" + `
	Map            map[string]DeepNested ` + "`json:\"map\"`" + `
	Slice          NamedSlice    ` + "`json:\"slice\"`" + `
	Inline         struct {
		InlineBad int
	} ` + "`json:\"inline\"`" + `
	Custom         CustomMarshaler ` + "`json:\"custom\"`" + `
	Text           TextMarshaler   ` + "`json:\"text\"`" + `
}

type MarshalIndentPayload struct {
	UntaggedIndent int
}

type UntouchedNoTags struct {
	Plain int
}

var pkgVar = struct {
	BadVar int ` + "`json:\"bad_var\"`" + `
}{}

func helperFn(v any) {}

func run() {
	_ = struct {
		BadLocal int ` + "`json:\"bad_local\"`" + `
	}{}
	sdk.Handle(func(in Outer) Outer { return in })
	_, _ = json.MarshalIndent(MarshalIndentPayload{}, "", "  ")
	_, _ = json.Marshal(UntouchedNoTags{})
	helperFn(UntouchedNoTags{})
}
`,
		"app/generated.go": `// Code generated by test; DO NOT EDIT.

package app

type GeneratedBad struct {
	BadGen int ` + "`json:\"bad_gen\"`" + `
}
`,
	})
	pkgs := load.LoadPackages(t, dir, []string{"GOWORK=off"}, "./...")
	// Append a package with nil TypesInfo and a wire package to ensure both are skipped.
	pkgs = append(pkgs,
		&packages.Package{PkgPath: "fixture/nilinfo", TypesInfo: nil},
		&packages.Package{PkgPath: load.Wire + "/gen", TypesInfo: &types.Info{}},
	)

	violations, checked := getJSONKeyViolations(pkgs)
	var got []string
	for _, one := range violations {
		got = append(got, filepath.Base(one.position)+" "+one.detail)
	}
	want := []string{
		`more.go:14 BadTagged has non-camelCase json tag "bad_custom"`,
		`more.go:30 MissingTag has no json tag`,
		`more.go:44 InlineBad has no json tag`,
		`more.go:51 UntaggedIndent has no json tag`,
		`more.go:59 BadVar has non-camelCase json tag "bad_var"`,
		`more.go:66 BadLocal has non-camelCase json tag "bad_local"`,
		`http.go:12 BadExported has non-camelCase json tag "bad_exported"`,
	}
	if !slices.Equal(got, want) {
		t.Errorf("violations =\n%v\nwant:\n%v", got, want)
	}
	if checked < 10 {
		t.Errorf("checked = %d, want >= 10 across both packages", checked)
	}
}
