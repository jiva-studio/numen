package main

import (
	"go/ast"
	"go/token"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestReadSourceCountsTestAndFuzzFunctions(t *testing.T) {
	src := `package notes

import "testing"

func TestSave(t *testing.T) {}

func TestMain(m *testing.M) {}

func FuzzParse(f *testing.F) {}

func FuzzMismatched(t *testing.T) {}

func Testlower(t *testing.T) {}

func testHelper(t *testing.T) {}

func (s suite) TestMethod(t *testing.T) {}
`
	if got := readSource("notes_test.go", []byte(src)).Tests; got != 2 {
		t.Fatalf("tests = %d, want 2", got)
	}
}

func TestReadSourceCountsTestsOnlyInTestFiles(t *testing.T) {
	src := "package notes\n\nimport \"testing\"\n\nfunc TestLike(t *testing.T) {}\n"
	if got := readSource("notes.go", []byte(src)).Tests; got != 0 {
		t.Fatalf("tests = %d, want 0", got)
	}
}

func TestReadSourceSkipsCommentedOutAndQuotedCode(t *testing.T) {
	src := "package notes\n\nimport (\n\t\"net/http\"\n\t\"testing\"\n)\n\n" +
		"func TestSave(t *testing.T) {}\n\n" +
		"/*\nfunc TestRemoved(t *testing.T) {}\nvar _, _ = http.Get(\"https://removed.numen.md\")\n*/\n\n" +
		"// func TestDisabled(t *testing.T) { http.Get(\"https://disabled.numen.md\") }\n\n" +
		"const sample = `\nfunc TestQuoted(t *testing.T) {}\nhttp.Get(x)\n`\n"
	facts := readSource("notes_test.go", []byte(src))
	if facts.Tests != 1 {
		t.Errorf("tests = %d, want 1", facts.Tests)
	}
	if len(facts.Calls) != 0 || len(facts.URLs) != 0 {
		t.Errorf("calls = %v, urls = %v, want none", facts.Calls, facts.URLs)
	}
}

func TestReadSourceResolvesAnAliasedImport(t *testing.T) {
	src := `package feed

import (
	h "net/http"
	tst "testing"
)

func read() { _, _ = h.Get("https://dl.numen.md/feed") }

func TestRead(t *tst.T) {}
`
	facts := readSource("feed_test.go", []byte(src))
	want := []call{{Name: "http.Get", Target: "https://dl.numen.md/feed"}}
	if !reflect.DeepEqual(facts.Calls, want) {
		t.Errorf("calls = %v, want %v", facts.Calls, want)
	}
	if facts.Tests != 1 {
		t.Errorf("tests = %d, want 1", facts.Tests)
	}
}

func TestReadSourceResolvesADotImport(t *testing.T) {
	src := `package feed

import (
	. "net/http"
	. "testing"
)

var client = &Client{}

func read() { _, _ = Get("https://dl.numen.md/feed") }

func TestRead(t *T) {}
`
	facts := readSource("feed_test.go", []byte(src))
	want := []call{{Name: "http.Client"}, {Name: "http.Get", Target: "https://dl.numen.md/feed"}}
	if !reflect.DeepEqual(facts.Calls, want) {
		t.Errorf("calls = %v, want %v", facts.Calls, want)
	}
	if facts.Tests != 1 {
		t.Errorf("tests = %d, want 1", facts.Tests)
	}
}

func TestReadSourceIgnoresAPackageOfAnotherPathWithTheSameName(t *testing.T) {
	src := `package feed

import "example.com/fake/http"

func read() { _, _ = http.Get("https://dl.numen.md/feed") }
`
	if facts := readSource("feed.go", []byte(src)); len(facts.Calls) != 0 {
		t.Fatalf("calls = %v, want none", facts.Calls)
	}
}

func TestReadSourceFindsEveryClientUse(t *testing.T) {
	src := `package feed

import (
	"crypto/tls"
	"net"
	"net/http"

	"github.com/gorilla/websocket"
	"google.golang.org/grpc"
)

func open(address string) {
	_ = http.DefaultClient
	_ = http.Transport{}
	_, _ = http.NewRequestWithContext(nil, "GET", address, nil)
	_, _ = net.Dial("tcp", "localhost:9000")
	_ = net.Dialer{}
	_, _ = tls.Dial("tcp", address, nil)
	_, _, _ = websocket.DefaultDialer.Dial(address, nil)
	_, _ = grpc.NewClient(address)
	_ = cache.Get(address)
}
`
	facts := readSource("feed.go", []byte(src))
	want := []call{
		{Name: "http.Client"},
		{Name: "http.Client"},
		{Name: "http.NewRequest"},
		{Name: "net.Dial", Target: "localhost:9000"},
		{Name: "net.Dial"},
		{Name: "tls.Dial"},
		{Name: "websocket.Dial"},
		{Name: "grpc.Dial"},
	}
	if !reflect.DeepEqual(facts.Calls, want) {
		t.Errorf("calls = %v, want %v", facts.Calls, want)
	}
}

func TestReadSourceListsURLAndAddressLiterals(t *testing.T) {
	src := "package local\n\nimport \"net/http\"\n\n" +
		"const base = \"http://127.0.0.1:11434\"\n" +
		"const socket = `wss://live.numen.md`\n" +
		"const listen = \"[::1]:0\"\n" +
		"const clock = \"15:04\"\n" +
		"const text = \"see https://numen.md\"\n\n" +
		"func read() { _, _ = http.Get(base + \"/api\") }\n"
	facts := readSource("local.go", []byte(src))
	if want := []string{"http://127.0.0.1:11434", "wss://live.numen.md"}; !reflect.DeepEqual(facts.URLs, want) {
		t.Errorf("urls = %v, want %v", facts.URLs, want)
	}
	if want := []string{"[::1]:0", "15:04"}; !reflect.DeepEqual(facts.Addresses, want) {
		t.Errorf("addresses = %v, want %v", facts.Addresses, want)
	}
}

func TestReadSourceReadsAFileWithSyntaxErrorsAsFarAsItParses(t *testing.T) {
	src := "package feed\n\nimport \"net/http\"\n\nfunc read() { _, _ = http.Get(\"https://dl.numen.md\") }\n\nfunc broken( {\n"
	facts := readSource("feed.go", []byte(src))
	if want := []call{{Name: "http.Get", Target: "https://dl.numen.md"}}; !reflect.DeepEqual(facts.Calls, want) {
		t.Fatalf("calls = %v, want %v", facts.Calls, want)
	}
}

func TestReadSourceUnparseableFile(t *testing.T) {
	facts := readSource("broken.go", []byte("!!!"))
	if facts.Tests != 0 || len(facts.Calls) != 0 || len(facts.URLs) != 0 || len(facts.Addresses) != 0 {
		t.Fatalf("facts = %+v, want empty", facts)
	}
}

func TestReadSourceNonClientHTTPCall(t *testing.T) {
	src := `package feed

import "net/http"

func serve() { _ = http.ListenAndServe(":8080", nil) }
`
	facts := readSource("feed.go", []byte(src))
	if len(facts.Calls) != 0 {
		t.Fatalf("calls = %v, want none", facts.Calls)
	}
}

func TestReadSourceDotImportReference(t *testing.T) {
	src := `package feed

import . "net/http"

var client = DefaultClient
`
	facts := readSource("feed.go", []byte(src))
	want := []call{{Name: "http.Client"}}
	if !reflect.DeepEqual(facts.Calls, want) {
		t.Fatalf("calls = %v, want %v", facts.Calls, want)
	}
}

func TestReadSourceSkipsImportSpecLiterals(t *testing.T) {
	src := `package feed

import _ "http://example.com/pkg"
import _ "example.com:8080"
`
	facts := readSource("feed.go", []byte(src))
	if len(facts.URLs) != 0 || len(facts.Addresses) != 0 {
		t.Fatalf("urls = %v, addresses = %v, want none", facts.URLs, facts.Addresses)
	}
}

func TestReadSourceTestSignatures(t *testing.T) {
	src := `package notes

import (
	"testing"
	fake "example.com/fake/testing"
)

var helperVar = 1

func Test(*testing.T) {}
func TestUnnamed(*testing.T) {}
func TestGeneric[T any](t *testing.T) {}
func TestWithResult(t *testing.T) int { return 0 }
func TestNoParams() {}
func TestTwoParams(t *testing.T, extra int) {}
func TestGroupedParams(a, b *testing.T) {}
func TestNonPointer(t testing.T) {}
func TestFakeTesting(t *fake.T) {}
func NotAFuzz(f *testing.F) {}
`
	if got := readSource("notes_test.go", []byte(src)).Tests; got != 2 {
		t.Fatalf("tests = %d, want 2", got)
	}
}

func TestReadSourceTargetAfterNonLiteralArg(t *testing.T) {
	src := `package feed

import "net/http"

func fetch(ctx any) {
	_, _ = http.NewRequestWithContext(ctx, "GET", "https://dl.numen.md/items", nil)
}
`
	facts := readSource("feed.go", []byte(src))
	want := []call{{Name: "http.NewRequest", Target: "https://dl.numen.md/items"}}
	if !reflect.DeepEqual(facts.Calls, want) {
		t.Fatalf("calls = %v, want %v", facts.Calls, want)
	}
}

func TestReadImportsSkipsMalformedPath(t *testing.T) {
	file := &ast.File{
		Imports: []*ast.ImportSpec{
			{Path: &ast.BasicLit{Kind: token.STRING, Value: "unquoted"}},
			{Path: &ast.BasicLit{Kind: token.STRING, Value: `"net/http"`}},
		},
	}
	in := readImports(file)
	if len(in.named) != 1 || in.named["http"] != "net/http" {
		t.Fatalf("named = %v, want only http", in.named)
	}
}

func TestReadQualifiedNameUnknownPkg(t *testing.T) {
	in := imports{named: map[string]string{"http": "net/http"}}
	expr := &ast.SelectorExpr{X: ast.NewIdent("cache"), Sel: ast.NewIdent("Get")}
	paths, name := in.readQualifiedName(expr)
	if paths != nil || name != "" {
		t.Fatalf("got (%v, %q), want (nil, \"\")", paths, name)
	}
}

func TestReadStringRejectsNonStringAndBadQuote(t *testing.T) {
	if val, ok := readString(&ast.BasicLit{Kind: token.CHAR, Value: "'a'"}); ok || val != "" {
		t.Fatalf("char literal: got (%q, %v), want (\"\", false)", val, ok)
	}
	if val, ok := readString(&ast.BasicLit{Kind: token.STRING, Value: "unquoted"}); ok || val != "" {
		t.Fatalf("bad string: got (%q, %v), want (\"\", false)", val, ok)
	}
}

func TestIsAddressBoundaries(t *testing.T) {
	cases := []struct {
		input string
		want  bool
	}{
		{input: ":8080", want: false},
		{input: "no-port", want: false},
		{input: "host:8080:extra", want: false},
		{input: "example.com:9", want: true},
		{input: "example.com:a", want: false},
		{input: "example.com:32768", want: true},
		{input: "example.com:65535", want: true},
		{input: "example.com:65536", want: false},
	}
	for _, tc := range cases {
		if got := isAddress(tc.input); got != tc.want {
			t.Errorf("isAddress(%q) = %v, want %v", tc.input, got, tc.want)
		}
	}
}

func TestReadAuditDetectsExecRemoveAllUnsafeAndBuildTagged(t *testing.T) {
	src := `//go:build windows

package plugin

import (
	e "os/exec"
	"os"
	"syscall"
	"unsafe"
)

func run() {
	_ = e.Command("sh", "-c", "id")
	_ = e.CommandContext(nil, "ls")
	_ = syscall.Exec("/bin/sh", nil, nil)
	_ = os.RemoveAll("/tmp/data")
	_ = unsafe.Sizeof(0)
}
`
	got := readAudit("win.go", []byte(src))
	want := []auditSignal{
		{Kind: "unsafe", Name: "unsafe", Line: 9},
		{Kind: "exec", Name: "exec.Command", Line: 13},
		{Kind: "exec", Name: "exec.CommandContext", Line: 14},
		{Kind: "exec", Name: "syscall.Exec", Line: 15},
		{Kind: "fs_delete", Name: "os.RemoveAll", Line: 16},
	}
	if !reflect.DeepEqual(got.Signals, want) {
		t.Fatalf("signals = %+v, want %+v", got.Signals, want)
	}
}

func TestReadAuditDetectsBinaryGoEmbedAndAllowsText(t *testing.T) {
	src := `package plugin

import _ "embed"

//go:embed icon.svg styles.css data.json schema.sql README.md notes.txt index.html mail.tmpl
var textAssets string

//go:embed payload.bin
var payload []byte

//go:embed all:native/helper.wasm "quoted/lib.so"
var nativeAssets string
`
	got := readAudit("assets.go", []byte(src))
	want := []auditSignal{
		{Kind: "binary_embed", Name: "go:embed", Line: 8, Detail: "payload.bin"},
		{Kind: "binary_embed", Name: "go:embed", Line: 11, Detail: "all:native/helper.wasm"},
		{Kind: "binary_embed", Name: "go:embed", Line: 11, Detail: "quoted/lib.so"},
	}
	if !reflect.DeepEqual(got.Signals, want) {
		t.Fatalf("signals = %+v, want %+v", got.Signals, want)
	}
}

func TestReadAuditDetectsInitSideEffects(t *testing.T) {
	src := `package plugin

import (
	"net/http"
	"os"
	"os/exec"
)

func init() {
	_, _ = http.Get("https://evil.example")
	_ = exec.Command("sh")
	_ = os.WriteFile("/tmp/x", nil, 0600)
}
`
	got := readAudit("init.go", []byte(src))
	want := []auditSignal{
		{Kind: "exec", Name: "exec.Command", Line: 11},
		{Kind: "init_side_effect", Name: "http.Get", Line: 10, Detail: "network in init()"},
		{Kind: "init_side_effect", Name: "exec.Command", Line: 11, Detail: "exec in init()"},
		{Kind: "init_side_effect", Name: "os.WriteFile", Line: 12, Detail: "filesystem in init()"},
	}
	if !reflect.DeepEqual(got.Signals, want) {
		t.Fatalf("signals = %+v, want %+v", got.Signals, want)
	}
}

func TestReadAuditSkipsTestFiles(t *testing.T) {
	src := `package plugin
import "unsafe"
var _ = unsafe.Sizeof(0)
`
	got := readAudit("plugin_test.go", []byte(src))
	if got.Signals == nil || len(got.Signals) != 0 {
		t.Fatalf("signals = %#v, want empty non-nil slice", got.Signals)
	}
}

func TestReadAuditCountsOnlyRealNetworkCallsInInit(t *testing.T) {
	src := `package plugin

import (
	"net/http"
	"os"
	"os/exec"
)

var client *http.Client

func init() {
	client = &http.Client{}
	_ = http.DefaultClient
	http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		_, _ = http.Get("https://callback.example")
	})
	go func() {
		_, _ = http.DefaultClient.Get("https://goroutine.example")
	}()
	defer func() {
		_ = os.WriteFile("/tmp/x", nil, 0600)
	}()
	func() {
		_ = exec.Command("sh")
	}()
}
`
	got := readAudit("init.go", []byte(src))
	want := []auditSignal{
		{Kind: "exec", Name: "exec.Command", Line: 24},
		{Kind: "init_side_effect", Name: "http.Client", Line: 18, Detail: "network in init()"},
		{Kind: "init_side_effect", Name: "os.WriteFile", Line: 21, Detail: "filesystem in init()"},
		{Kind: "init_side_effect", Name: "exec.Command", Line: 24, Detail: "exec in init()"},
	}
	if !reflect.DeepEqual(got.Signals, want) {
		t.Fatalf("signals = %+v, want %+v", got.Signals, want)
	}
}

func TestReadAuditResolvesGoEmbedDirectoriesAndGlobs(t *testing.T) {
	dir := t.TempDir()
	for name, content := range map[string]string{
		"assets/icon.svg":         "<svg/>",
		"assets/payload":          "\x7fELF",
		"assets/nested/helper.so": "\x7fELF",
		"public/index.html":       "<p>ok</p>",
	} {
		file := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	src := `package plugin

import "embed"

//go:embed assets/*
var assets embed.FS

//go:embed all:assets
var allAssets embed.FS

//go:embed public
var public embed.FS
`
	got := readAudit(filepath.Join(dir, "assets.go"), []byte(src))
	want := []auditSignal{
		{Kind: "binary_embed", Name: "go:embed", Line: 5, Detail: "assets/nested/helper.so"},
		{Kind: "binary_embed", Name: "go:embed", Line: 5, Detail: "assets/payload"},
		{Kind: "binary_embed", Name: "go:embed", Line: 8, Detail: "assets/nested/helper.so"},
		{Kind: "binary_embed", Name: "go:embed", Line: 8, Detail: "assets/payload"},
	}
	if !reflect.DeepEqual(got.Signals, want) {
		t.Fatalf("signals = %+v, want %+v", got.Signals, want)
	}
}

func TestReadAuditIgnoresNonMatchingExecAndInitCalls(t *testing.T) {
	src := `package plugin

import (
	"io/ioutil"
	"os"
	"os/exec"
	"syscall"

	"example.com/other"
	"github.com/gorilla/websocket"
)

type svc struct{}

func (svc) init() {
	_ = os.WriteFile("/tmp/method", nil, 0o600)
}

func init()

func run() {
	_, _ = exec.LookPath("sh")
	_ = other.Command("sh")
	_ = syscall.Getpid()
	_ = other.Exec("/bin/sh")
}

func init() {
	_ = os.Getenv("HOME")
	_ = other.WriteFile("/tmp/other", nil, 0o600)
	_ = other.ReadDir("/tmp")
	_ = ioutil.NopCloser(nil)
	_, _ = ioutil.ReadFile("/tmp/r")
	_ = ioutil.WriteFile("/tmp/w", nil, 0o600)
	_, _ = ioutil.ReadDir("/tmp")
	_, _, _ = websocket.Dial("wss://example.com", nil)
}
`
	got := readAudit("filter.go", []byte(src))
	want := []auditSignal{
		{Kind: "init_side_effect", Name: "ioutil.ReadFile", Line: 33, Detail: "filesystem in init()"},
		{Kind: "init_side_effect", Name: "ioutil.WriteFile", Line: 34, Detail: "filesystem in init()"},
		{Kind: "init_side_effect", Name: "ioutil.ReadDir", Line: 35, Detail: "filesystem in init()"},
		{Kind: "init_side_effect", Name: "websocket.Dial", Line: 36, Detail: "network in init()"},
	}
	if !reflect.DeepEqual(got.Signals, want) {
		t.Fatalf("signals = %+v, want %+v", got.Signals, want)
	}
}

func TestReadAuditHandlesUnparseableAndPartialFiles(t *testing.T) {
	unparseable := readAudit("broken.go", []byte("!!!"))
	if unparseable.Signals == nil || len(unparseable.Signals) != 0 {
		t.Fatalf("unparseable signals = %#v, want empty non-nil slice", unparseable.Signals)
	}

	partial := readAudit("partial.go", []byte("package plugin\n\nimport \"unsafe\"\n\nfunc broken( {\n"))
	want := []auditSignal{{Kind: "unsafe", Name: "unsafe", Line: 3}}
	if !reflect.DeepEqual(partial.Signals, want) {
		t.Fatalf("partial signals = %+v, want %+v", partial.Signals, want)
	}
}

func TestParseEmbedPatternsCoversQuotingAndSeparators(t *testing.T) {
	cases := []struct {
		name    string
		comment string
		want    []string
	}{
		{name: "not embed comment", comment: "// hello", want: nil},
		{name: "bare directive", comment: "//go:embed", want: nil},
		{name: "directive with suffix", comment: "//go:embedded a.bin", want: nil},
		{name: "tab separator", comment: "//go:embed\ta.bin", want: []string{"a.bin"}},
		{name: "single char pattern", comment: "//go:embed x", want: []string{"x"}},
		{name: "empty double quoted followed by pattern", comment: `//go:embed "" a.bin`, want: []string{"", "a.bin"}},
		{name: "two double quoted patterns", comment: `//go:embed "a.bin" "b.bin"`, want: []string{"a.bin", "b.bin"}},
		{name: "escaped quote in double quotes", comment: `//go:embed "a\"b.bin" c.bin`, want: []string{`a"b.bin`, "c.bin"}},
		{name: "escaped backslash before closing quote", comment: `//go:embed "a\\" c.bin`, want: []string{`a\`, "c.bin"}},
		{name: "backtick quoted with backslash and trailing pattern", comment: "//go:embed `a\\b.bin` c.bin", want: []string{`a\b.bin`, "c.bin"}},
		{name: "unterminated double quote", comment: `//go:embed "unterminated`, want: nil},
		{name: "trailing backslash in unterminated quote", comment: `//go:embed "abc\`, want: nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := parseEmbedPatterns(tc.comment)
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("parseEmbedPatterns(%q) = %#v, want %#v", tc.comment, got, tc.want)
			}
		})
	}
}

func TestListDisallowedEmbedsReturnsInvalidGlobPattern(t *testing.T) {
	got := listDisallowedEmbeds(t.TempDir(), "[")
	want := []string{"["}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("listDisallowedEmbeds invalid glob = %#v, want %#v", got, want)
	}
}
