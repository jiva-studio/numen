package jsonkeys

import (
	"go/token"
	"go/types"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/tools/checks/structure/go/load"
)

// The rule rejects snake_case and PascalCase JSON struct tags and untagged boundary struct fields,
// and accepts camelCase tags and ignored fields.
func TestJSONKeysRule_RejectsSnakeCaseAndUntaggedBoundaryFields(t *testing.T) {
	dir := load.WriteFiles(t, map[string]string{
		"sdk/sdk.go": `package sdk

func Handle[Req, Res any](fn func(Req) Res) {}

func Cache[V any]() {}
`,
		"app/shapes.go": `package app

import "fixture/sdk"

type ValidConfig struct {
	MaxTokens int    ` + "`json:\"maxTokens\"`" + `
	FloorHint string ` + "`json:\"floorHint,omitempty\"`" + `
	Internal  string ` + "`json:\"-\"`" + `
}

type BadExported struct {
	MaxTokens int ` + "`json:\"max_tokens\"`" + `
	Count     int ` + "`json:\"Count\"`" + `
}

type badUnexported struct {
	QueryPrefix string ` + "`json:\"query_prefix\"`" + `
}

type cachedModel struct {
	Name  string
	Title string ` + "`json:\"title\"`" + `
}

func register() {
	sdk.Handle(func(in ValidConfig) ValidConfig { return in })
	sdk.Cache[[]cachedModel]()
}
`,
	})
	pkgs := load.LoadPackages(t, dir, []string{"GOWORK=off"}, "./...")
	violations, checked := getJSONKeyViolations(pkgs)
	var got []string
	for _, one := range violations {
		got = append(got, filepath.Base(one.position)+" "+one.detail)
	}
	want := []string{
		`shapes.go:12 MaxTokens has non-camelCase json tag "max_tokens"`,
		`shapes.go:13 Count has non-camelCase json tag "Count"`,
		`shapes.go:17 QueryPrefix has non-camelCase json tag "query_prefix"`,
		`shapes.go:21 Name has no json tag`,
	}
	if !slices.Equal(got, want) {
		t.Errorf("violations = %v, want %v", got, want)
	}
	if checked != 11 {
		t.Errorf("checked = %d, want the 11 tags and fields of the fixture", checked)
	}
}

func TestIsCamelCaseKey_AcceptsLettersAndDigitsAfterALowerCaseLetter(t *testing.T) {
	for key, want := range map[string]bool{
		"":    false,
		"a":   true,
		"z":   true,
		"aZ":  true,
		"aA":  true,
		"a0":  true,
		"a9":  true,
		"az":  true,
		"aa":  true,
		"`":   false,
		"{":   false,
		"A":   false,
		"1":   false,
		"a`":  false,
		"a{":  false,
		"a@":  false,
		"a[":  false,
		"a/":  false,
		"a:":  false,
		"a_b": false,
	} {
		if got := isCamelCaseKey(key); got != want {
			t.Errorf("isCamelCaseKey(%q) = %v, want %v", key, got, want)
		}
	}
}

func TestIsCheckedNamedType_SkipsProtocolTypes(t *testing.T) {
	for path, want := range map[string]bool{
		load.Wire + "/gen": false,
		"github.com/jiva-studio/numen/libs/core/kernel": true,
	} {
		name := types.NewTypeName(token.NoPos, types.NewPackage(path, "p"), "Note", nil)
		if got := isCheckedNamedType(types.NewNamed(name, types.NewStruct(nil, nil), nil)); got != want {
			t.Errorf("isCheckedNamedType(%s.Note) = %v, want %v", path, got, want)
		}
	}
	if builtin, isNamed := types.Universe.Lookup("error").Type().(*types.Named); !isNamed || isCheckedNamedType(builtin) {
		t.Error("the builtin type error is checked, want it skipped")
	}
}

func TestMain(m *testing.M) {
	os.Exit(load.RunTests(m))
}
