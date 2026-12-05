package pageserve

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestServePluginFileContentTypesAndStatusCodes(t *testing.T) {
	dir := t.TempDir()
	files := map[string]string{
		"a.js":   "application/javascript",
		"b.mjs":  "application/javascript",
		"c.css":  "text/css",
		"d.json": "application/json",
		"e.md":   "text/markdown; charset=utf-8",
		"f.svg":  "image/svg+xml",
		"g.png":  "image/png",
		"h.jpg":  "image/jpeg",
		"i.jpeg": "image/jpeg",
		"j.webp": "image/webp",
		"k.gif":  "image/gif",
		"l.wasm": "application/wasm",
	}
	for name := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("data"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(filepath.Join(dir, "subdir"), 0o755); err != nil {
		t.Fatal(err)
	}
	getDir := func(id string) (string, bool) {
		if id == "p1" {
			return dir, true
		}
		return "", false
	}

	// Non-GET/HEAD returns 405 and handled=true.
	rec := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/plugin/p1/a.js", http.NoBody)
	if !ServePluginFile(rec, req, getDir) || rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("POST = (%d)", rec.Code)
	}

	// nil getPluginDir returns false.
	rec = httptest.NewRecorder()
	req = httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/plugin/p1/a.js", http.NoBody)
	if ServePluginFile(rec, req, nil) {
		t.Fatalf("nil getPluginDir should return false")
	}

	// Invalid paths return 400.
	for _, bad := range []string{"/plugin/", "/plugin/p1", "/plugin//a.js", "/plugin/p1/", "/plugin/p1/../escape"} {
		rec = httptest.NewRecorder()
		req = httptest.NewRequestWithContext(t.Context(), http.MethodGet, bad, http.NoBody)
		if !ServePluginFile(rec, req, getDir) || rec.Code != http.StatusBadRequest {
			t.Fatalf("bad path %q = (%d)", bad, rec.Code)
		}
	}

	// Unknown plugin returns 404.
	rec = httptest.NewRecorder()
	req = httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/plugin/missing/a.js", http.NoBody)
	if !ServePluginFile(rec, req, getDir) || rec.Code != http.StatusNotFound {
		t.Fatalf("unknown plugin = (%d)", rec.Code)
	}

	// Missing file and directory return handled=false.
	for _, miss := range []string{"/plugin/p1/nope.js", "/plugin/p1/subdir"} {
		rec = httptest.NewRecorder()
		req = httptest.NewRequestWithContext(t.Context(), http.MethodGet, miss, http.NoBody)
		if ServePluginFile(rec, req, getDir) {
			t.Fatalf("missing/dir %q should return false", miss)
		}
	}

	// Every extension sets its Content-Type and serves 200 for GET and HEAD.
	for name, wantType := range files {
		rec = httptest.NewRecorder()
		req = httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/plugin/p1/"+name, http.NoBody)
		if !ServePluginFile(rec, req, getDir) || rec.Code != http.StatusOK {
			t.Fatalf("GET %s = %d", name, rec.Code)
		}
		if got := rec.Header().Get("Content-Type"); got != wantType {
			t.Fatalf("Content-Type(%s) = %q, want %q", name, got, wantType)
		}
	}
	rec = httptest.NewRecorder()
	req = httptest.NewRequestWithContext(t.Context(), http.MethodHead, "/plugin/p1/a.js", http.NoBody)
	if !ServePluginFile(rec, req, getDir) || rec.Code != http.StatusOK {
		t.Fatalf("HEAD a.js = %d", rec.Code)
	}
}

func TestReadPluginFileAndEscapeChecks(t *testing.T) {
	ctx := t.Context()
	dir := t.TempDir()
	outside := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "ok.txt"), []byte("hello"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(outside, "secret.txt"), []byte("secret"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(outside, "secret.txt"), filepath.Join(dir, "abs-escape")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("../escape.txt", filepath.Join(dir, "rel-escape")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("loop-b", filepath.Join(dir, "loop-a")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("loop-a", filepath.Join(dir, "loop-b")); err != nil {
		t.Fatal(err)
	}

	// Valid read.
	got, err := ReadPluginFile(ctx, dir, "ok.txt")
	if err != nil || string(got) != "hello" {
		t.Fatalf("ReadPluginFile ok = (%q, %v)", got, err)
	}

	// Non-local path fails with errPluginAssetEscapes.
	if _, err := ReadPluginFile(ctx, dir, "../secret.txt"); !errors.Is(err, errPluginAssetEscapes) {
		t.Fatalf("non-local = %v, want errPluginAssetEscapes", err)
	}

	// Symlink escaping plugin dir returns errPluginAssetEscapes and HTTP 403.
	for _, name := range []string{"abs-escape", "rel-escape"} {
		if _, err := ReadPluginFile(ctx, dir, name); !errors.Is(err, errPluginAssetEscapes) {
			t.Fatalf("%s = %v, want errPluginAssetEscapes", name, err)
		}
		rec := httptest.NewRecorder()
		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/plugin/p1/"+name, http.NoBody)
		handled := ServePluginFile(rec, req, func(_ string) (string, bool) { return dir, true })
		if !handled || rec.Code != http.StatusForbidden {
			t.Fatalf("ServePluginFile(%s) = (%v, %d)", name, handled, rec.Code)
		}
	}

	// Symlink loop does not hang and is not classified as escape.
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if closeErr := root.Close(); closeErr != nil {
			t.Errorf("close root: %v", closeErr)
		}
	}()
	if isPluginAssetEscape(root, "loop-a") {
		t.Fatalf("symlink loop should not be classified as escape")
	}

	// Canceled context fails fast.
	cancelCtx, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := ReadPluginFile(cancelCtx, dir, "ok.txt"); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled ReadPluginFile = %v", err)
	}

	// answerPluginAssetError handles NotExist, Permission, Escapes, and generic errors.
	rec := httptest.NewRecorder()
	if answerPluginAssetError(rec, os.ErrNotExist) {
		t.Fatalf("ErrNotExist should return false")
	}
	rec = httptest.NewRecorder()
	if !answerPluginAssetError(rec, os.ErrPermission) || rec.Code != http.StatusForbidden {
		t.Fatalf("ErrPermission = %d", rec.Code)
	}
	rec = httptest.NewRecorder()
	if !answerPluginAssetError(rec, errors.New("io fail")) || rec.Code != http.StatusInternalServerError || !strings.Contains(rec.Body.String(), "cannot read") {
		t.Fatalf("generic error = %d %q", rec.Code, rec.Body.String())
	}
}
