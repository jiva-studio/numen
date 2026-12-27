package pageserve

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func writePluginFile(t *testing.T, dir, name string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte("data"), 0o600); err != nil {
		t.Fatal(err)
	}
}

func servePluginFile(t *testing.T, dir, method, path string) (*httptest.ResponseRecorder, bool) {
	t.Helper()
	response := httptest.NewRecorder()
	request := httptest.NewRequestWithContext(t.Context(), method, path, http.NoBody)
	isAnswered := ServePluginFile(response, request, func(id string) (string, bool) { return dir, id == "p1" })
	return response, isAnswered
}

func TestAPluginFileIsServedWithTheContentTypeOfItsExtension(t *testing.T) {
	dir := t.TempDir()
	for name, want := range map[string]string{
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
	} {
		writePluginFile(t, dir, name)
		for _, method := range []string{http.MethodGet, http.MethodHead} {
			response, isAnswered := servePluginFile(t, dir, method, "/plugin/p1/"+name)
			if got := response.Header().Get("Content-Type"); !isAnswered || response.Code != http.StatusOK || got != want {
				t.Errorf("%s %s returned %d with %q, want 200 with %q", method, name, response.Code, got, want)
			}
		}
	}
}

func TestARequestThatNamesNoPluginFileIsRejected(t *testing.T) {
	dir := t.TempDir()
	writePluginFile(t, dir, "a.js")
	tests := []struct {
		method, path string
		want         int
	}{
		{http.MethodPost, "/plugin/p1/a.js", http.StatusMethodNotAllowed},
		{http.MethodGet, "/plugin/", http.StatusBadRequest},
		{http.MethodGet, "/plugin/p1", http.StatusBadRequest},
		{http.MethodGet, "/plugin//a.js", http.StatusBadRequest},
		{http.MethodGet, "/plugin/p1/", http.StatusBadRequest},
		{http.MethodGet, "/plugin/p1/../escape", http.StatusBadRequest},
		{http.MethodGet, "/plugin/missing/a.js", http.StatusNotFound},
	}
	for _, test := range tests {
		if response, isAnswered := servePluginFile(t, dir, test.method, test.path); !isAnswered || response.Code != test.want {
			t.Errorf("%s %s returned %d, want %d", test.method, test.path, response.Code, test.want)
		}
	}
}

func TestAPathWithNoFileIsForwardedToTheBackend(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "subdir"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"/plugin/p1/nope.js", "/plugin/p1/subdir"} {
		if _, isAnswered := servePluginFile(t, dir, http.MethodGet, path); isAnswered {
			t.Errorf("%s was answered, want it forwarded", path)
		}
	}
	request := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/plugin/p1/a.js", http.NoBody)
	if ServePluginFile(httptest.NewRecorder(), request, nil) {
		t.Error("a window without plugins answered a plugin file")
	}
}

func TestReadPluginFileReturnsItsContent(t *testing.T) {
	dir := t.TempDir()
	writePluginFile(t, dir, "ok.txt")

	if got, err := ReadPluginFile(t.Context(), dir, "ok.txt"); err != nil || string(got) != "data" {
		t.Errorf("ReadPluginFile = %q, %v, want data", got, err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := ReadPluginFile(ctx, dir, "ok.txt"); !errors.Is(err, context.Canceled) {
		t.Errorf("a canceled read returned %v, want context.Canceled", err)
	}
}

func TestAPluginFileOutsideTheFolderIsForbidden(t *testing.T) {
	dir, outside := t.TempDir(), t.TempDir()
	writePluginFile(t, outside, "secret.txt")
	for name, target := range map[string]string{"absolute": filepath.Join(outside, "secret.txt"), "relative": "../escape.txt"} {
		if err := os.Symlink(target, filepath.Join(dir, name)); err != nil {
			t.Fatal(err)
		}
		if _, err := ReadPluginFile(t.Context(), dir, name); !errors.Is(err, errPluginAssetEscapes) {
			t.Errorf("a read through the %s link returned %v, want errPluginAssetEscapes", name, err)
		}
		if response, isAnswered := servePluginFile(t, dir, http.MethodGet, "/plugin/p1/"+name); !isAnswered || response.Code != http.StatusForbidden {
			t.Errorf("a request through the %s link returned %d, want 403", name, response.Code)
		}
	}
	if _, err := ReadPluginFile(t.Context(), dir, "../secret.txt"); !errors.Is(err, errPluginAssetEscapes) {
		t.Errorf("a read of a path outside returned %v, want errPluginAssetEscapes", err)
	}
}

func TestALoopOfLinksIsNotAnEscape(t *testing.T) {
	dir := t.TempDir()
	for name, target := range map[string]string{"loop-a": "loop-b", "loop-b": "loop-a"} {
		if err := os.Symlink(target, filepath.Join(dir, name)); err != nil {
			t.Fatal(err)
		}
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := root.Close(); err != nil {
			t.Error(err)
		}
	})

	if isPluginAssetEscape(root, "loop-a") {
		t.Error("isPluginAssetEscape = true, want false")
	}
}

func TestAFileThatCannotBeReadIsAnsweredByItsError(t *testing.T) {
	for err, want := range map[error]int{
		os.ErrPermission:      http.StatusForbidden,
		errors.New("io fail"): http.StatusInternalServerError,
	} {
		response := httptest.NewRecorder()
		if !answerPluginAssetError(response, err) || response.Code != want {
			t.Errorf("%v returned %d, want %d", err, response.Code, want)
		}
	}
}
