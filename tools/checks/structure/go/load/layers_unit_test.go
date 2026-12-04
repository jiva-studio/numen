package load

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestLayerPredicatesAndFamilyGrouping(t *testing.T) {
	if !IsMachinery("container") || !IsMachinery("container/wire") || !IsMachinery("internal/testsupport") || IsMachinery("usecase/note") {
		t.Error("IsMachinery returned unexpected result")
	}
	if !IsShared("internal/adapterlib/http") || IsShared("internal/adapterlib") || IsShared("adapter/http") {
		t.Error("IsShared returned unexpected result")
	}
	for _, tc := range []struct {
		pkg  string
		want bool
	}{
		{"internal/clock", true},
		{"internal/", false},
		{"internal/a/b", false},
		{"internal/adapter", false},
		{"internal/adapterlib", false},
		{"internal/testsupport", false},
		{"domain/note", false},
	} {
		if got := IsHelper(tc.pkg); got != tc.want {
			t.Errorf("IsHelper(%q) = %v, want %v", tc.pkg, got, tc.want)
		}
	}
	if !IsAdapter("adapter/rpc") || !IsAdapter("internal/adapter/db") || IsAdapter("adapter") || IsAdapter("domain/note") {
		t.Error("IsAdapter returned unexpected result")
	}
	if !IsAmong([]string{"a", "b/c"}, "a") || !IsAmong([]string{"a", "b/c"}, "b/c/d") || IsAmong([]string{"a"}, "ab") {
		t.Error("IsAmong returned unexpected result")
	}
	if !IsUnder("usecase", "usecase") || !IsUnder("usecase/note", "usecase") || IsUnder("usecase2", "usecase") {
		t.Error("IsUnder returned unexpected result")
	}
	for _, tc := range []struct {
		pkg, want string
	}{
		{"adapter/rpc/note", "adapter/rpc"},
		{"adapter/window/editor/tabs", "adapter/window/editor"},
		{"internal/adapter/sqlite/store", "internal/adapter/sqlite"},
		{"internal/adapterlib/codec/v1", "internal/adapterlib/codec"},
		{"domain", "domain"},
		{"usecase/note/sub", "usecase/note"},
	} {
		if got := GetFamily(tc.pkg); got != tc.want {
			t.Errorf("GetFamily(%q) = %q, want %q", tc.pkg, got, tc.want)
		}
	}
	if !IsDriving(map[string]bool{"adapter/rpc": true}, "adapter/rpc/note") || IsDriving(map[string]bool{"adapter/rpc": true}, "adapter/db") {
		t.Error("IsDriving returned unexpected result")
	}
	for _, tc := range []struct {
		pkg  string
		want bool
	}{
		{"usecase/connectiontest", true},
		{"usecase/test", true},
		{"github.com/jiva-studio/numen/libs/core/kernel/usecase/connectiontest", true},
		{"usecase/connection", false},
		{"domain/connectiontest", false},
	} {
		if got := IsUseCaseTestSupport(tc.pkg); got != tc.want {
			t.Errorf("IsUseCaseTestSupport(%q) = %v, want %v", tc.pkg, got, tc.want)
		}
	}
}

func TestGetPackageDirAndListTypeRoots(t *testing.T) {
	if got, want := GetPackageDir("domain"), filepath.Join("..", "..", "..", "shared", "note", "domain"); got != want {
		t.Errorf("GetPackageDir(domain) = %q, want %q", got, want)
	}
	if got, want := GetPackageDir("port"), filepath.Join("..", "port"); got != want {
		t.Errorf("GetPackageDir(port) = %q, want %q", got, want)
	}
	roots := ListTypeRoots()
	if len(roots) != 3 || roots[0].Name != "kernel/domain" || roots[1].Name != "kernel/port" || roots[2].Name != "note/domain" {
		t.Errorf("ListTypeRoots() = %+v", roots)
	}
}

func TestHasHandlerNameSupportsAliasedAndMissingImports(t *testing.T) {
	noImport, err := parser.ParseFile(token.NewFileSet(), "a.go", "package p\nfunc f() {}\n", 0)
	if err != nil {
		t.Fatal(err)
	}
	if HasHandlerName(noImport) {
		t.Error("HasHandlerName returned true without schema import")
	}

	aliased, err := parser.ParseFile(token.NewFileSet(), "b.go", "package p\nimport api \""+Schema+"\"\nfunc f() { var _ api.NoteServiceHandler }\n", 0)
	if err != nil {
		t.Fatal(err)
	}
	if !HasHandlerName(aliased) {
		t.Error("HasHandlerName returned false for aliased schema import")
	}

	wrongPkg, err := parser.ParseFile(token.NewFileSet(), "c.go", "package p\nimport \""+Schema+"\"\nimport \"other\"\nvar _ other.NoteServiceHandler\nvar _ numenv1connect.NoteServiceClient\n", 0)
	if err != nil {
		t.Fatal(err)
	}
	if HasHandlerName(wrongPkg) {
		t.Error("HasHandlerName returned true for non-schema handler and non-handler client")
	}
}

func TestGetTypeNameAndGetFieldsNamed(t *testing.T) {
	src := `package p
type NotStruct int
type Sample struct {
	VaultID string
	NoteID  pkg.ID
	hiddenID string
	Title   string
	PtrID   *string
}
type Second struct {
	UserID string
}
`
	file, err := parser.ParseFile(token.NewFileSet(), "s.go", src, 0)
	if err != nil {
		t.Fatal(err)
	}
	got := GetFieldsNamed(file, "ID")
	want := []Identity{
		{In: "Sample", Field: "VaultID", Spelled: "string"},
		{In: "Sample", Field: "NoteID", Spelled: "pkg.ID"},
		{In: "Sample", Field: "PtrID", Spelled: ""},
		{In: "Second", Field: "UserID", Spelled: "string"},
	}
	if !slices.Equal(got, want) {
		t.Errorf("GetFieldsNamed() = %+v, want %+v", got, want)
	}
	if got := GetTypeName(&ast.StarExpr{X: ast.NewIdent("T")}); got != "" {
		t.Errorf("GetTypeName(*T) = %q, want empty", got)
	}
}

func TestListDrivingReadTreeAndParseSourceFiles(t *testing.T) {
	root := t.TempDir()
	files := map[string]string{
		"adapter/rpc/server.go":            "package rpc\nimport _ \"" + Module + "usecase/note\"\n",
		"adapter/rpc/extra.go":             "package rpc\nfunc helper() {}\n",
		"adapter/rpc/server_test.go":       "package rpc\n",
		"adapter/db/store.go":              "package db\nimport _ \"fmt\"\n",
		"adapter/db/store_test.go":         "package db\nimport _ \"" + Module + "usecase/note\"\n",
		"adapter/db/testdata/ignored.go":   "package td\nimport _ \"" + Module + "usecase/note\"\n",
		"internal/adapterlib/api/serve.go": "package api\nimport \"" + Schema + "\"\nvar _ numenv1connect.NoteServiceHandler\n",
		"domain/note/note.go":              "package note\nimport _ \"" + Module + "usecase/note\"\n",
		"adapter/rpc/notes.txt":            "not go\n",
	}
	for rel, content := range files {
		full := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	driving, err := ListDriving(root)
	if err != nil {
		t.Fatalf("ListDriving: %v", err)
	}
	if len(driving) != 2 || !driving["adapter/rpc"] || !driving["internal/adapterlib/api"] || driving["adapter/db"] || driving["domain/note"] {
		t.Errorf("ListDriving() = %v, want only adapter/rpc and internal/adapterlib/api", driving)
	}

	emptyDir := t.TempDir()
	if _, err := ListDriving(emptyDir); err == nil {
		t.Error("ListDriving on empty directory returned nil error, want error")
	}

	badRoot := t.TempDir()
	goodFile := filepath.Join(badRoot, "adapter", "aaa", "good.go")
	if err := os.MkdirAll(filepath.Dir(goodFile), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(goodFile, []byte("package aaa\nimport _ \""+Module+"usecase/note\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	badFile := filepath.Join(badRoot, "adapter", "broken", "bad.go")
	if err := os.MkdirAll(filepath.Dir(badFile), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(badFile, []byte("not valid go"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := ListDriving(badRoot); err == nil {
		t.Error("ListDriving on invalid Go file returned nil error, want parse error")
	}

	entries, err := ReadTree(filepath.Join(root, "adapter", "rpc"))
	if err != nil {
		t.Fatalf("ReadTree: %v", err)
	}
	if len(entries) != 4 || entries[0].IsDir() {
		t.Errorf("ReadTree() = %+v, want 4 non-dir entries", entries)
	}
	if _, err := ReadTree(filepath.Join(root, "missing")); err == nil {
		t.Error("ReadTree on missing directory returned nil error")
	}

	parsed := ParseSourceFiles(t, filepath.Join(root, "adapter", "rpc"))
	if len(parsed) != 2 {
		t.Errorf("ParseSourceFiles() returned %d files, want 2 non-test .go files", len(parsed))
	}
}
