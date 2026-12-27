package editor

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/contenttype"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultreader"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/file"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

// declaredReaders are the types the readers of the enabled plugins declare.
type declaredReaders []domain.ContentType

func (d declaredReaders) ListReaderTypes() []domain.ContentType { return d }

func openAssetWindow(t *testing.T, vault domain.Vault, readers ...domain.ContentType) http.Handler {
	t.Helper()
	api := newBareServices()
	api.readerTypes = declaredReaders(readers)
	api.readFiles(vaultreader.Readers{}, nil, file.NewGetMediaType(contenttype.Open()))
	api.state.Runtime.SetVault(vault)
	return api.NewHandler(http.NotFoundHandler())
}

func askAsset(t *testing.T, handler http.Handler, name string) *httptest.ResponseRecorder {
	t.Helper()
	return ask(t, handler, "/assets/"+name)
}

func TestTheWindowServesAFileOfTheVaultAsAnAsset(t *testing.T) {
	t.Parallel()
	vault := domain.Vault{ID: "v", Name: "v", Path: filepath.Join(t.TempDir(), "vault")}
	writeAssetFile(t, filepath.Join(vault.Path, "pictures", "kiln.png"), "glazed")

	got := askAsset(t, openAssetWindow(t, vault), "pictures/kiln.png")

	if got.Code != http.StatusOK || got.Body.String() != "glazed" || got.Header().Get("Content-Type") != "image/png" {
		t.Fatalf("answered %d %q as %q", got.Code, got.Body.String(), got.Header().Get("Content-Type"))
	}
}

func TestTheWindowServesNoAssetFromOutsideTheVaultOrAFolder(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	vault := domain.Vault{ID: "v", Name: "v", Path: filepath.Join(dir, "vault")}
	writeAssetFile(t, filepath.Join(vault.Path, "notes", "a.md"), "inside")
	writeAssetFile(t, filepath.Join(dir, "vault-other", "secret.txt"), "outside")
	if err := os.Symlink(filepath.Join(dir, "vault-other"), filepath.Join(vault.Path, "door")); err != nil {
		t.Skipf("no symbolic links here: %v", err)
	}
	handler := openAssetWindow(t, vault)

	for _, name := range []string{"..%2Fvault-other%2Fsecret.txt", "door/secret.txt", "%2Fetc%2Fpasswd", "notes", "notes/missing.md"} {
		if got := askAsset(t, handler, name); got.Code != http.StatusNotFound {
			t.Errorf("%s answered %d %q, want not found", name, got.Code, got.Body.String())
		}
	}
}

func writeAssetFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestAnAssetIsShownOnlyWhenItIsAPictureOrAReaderDeclaresItsType(t *testing.T) {
	t.Parallel()
	vault := domain.Vault{ID: "v", Name: "v", Path: filepath.Join(t.TempDir(), "vault")}
	names := []string{"kiln.png", "KILN.PNG", "talk.mp3", "talk.aac", "clip.webm", "book.pdf", "page.html", "page.xhtml", "script.js", "notes.md", "plain.txt", "no-extension"}
	for _, name := range names {
		writeAssetFile(t, filepath.Join(vault.Path, name), "bytes")
	}
	cases := []struct {
		name, wantType string
		wantDownload   bool
	}{
		{"kiln.png", "image/png", false},
		{"KILN.PNG", "image/png", false},
		{"talk.mp3", "audio/mpeg", false},
		{"talk.aac", "audio/aac", false},
		{"clip.webm", "application/octet-stream", true},
		{"book.pdf", "application/pdf", false},
		{"page.html", "application/octet-stream", true},
		{"page.xhtml", "application/octet-stream", true},
		{"script.js", "application/octet-stream", true},
		{"notes.md", "application/octet-stream", true},
		{"plain.txt", "application/octet-stream", true},
		{"no-extension", "application/octet-stream", true},
	}
	handler := openAssetWindow(t, vault, "audio/*", "application/pdf", "text/html", "application/xhtml+xml", "text/javascript", "text/plain", "text/markdown")
	for _, c := range cases {
		head := askAsset(t, handler, c.name).Header()
		if got := head.Get("Content-Type"); got != c.wantType {
			t.Errorf("%s: type %q, want %q", c.name, got, c.wantType)
		}
		if got := head.Get("X-Content-Type-Options"); got != "nosniff" {
			t.Errorf("%s: X-Content-Type-Options %q, want nosniff", c.name, got)
		}
		if got := head.Get("Content-Disposition") == "attachment"; got != c.wantDownload {
			t.Errorf("%s: attachment %v, want %v", c.name, got, c.wantDownload)
		}
	}
}

func TestAnAssetOfAnApplicationTypeIsDownloadedWhenNoReaderDeclaresIt(t *testing.T) {
	t.Parallel()
	vault := domain.Vault{ID: "v", Name: "v", Path: filepath.Join(t.TempDir(), "vault")}
	writeAssetFile(t, filepath.Join(vault.Path, "book.pdf"), "%PDF")

	head := askAsset(t, openAssetWindow(t, vault), "book.pdf").Header()

	if head.Get("Content-Type") != "application/octet-stream" || head.Get("Content-Disposition") != "attachment" {
		t.Errorf("a PDF with no reader is served as %q, %q", head.Get("Content-Type"), head.Get("Content-Disposition"))
	}
}

func TestAnSVGIsSandboxedWhenOpenedAsAPage(t *testing.T) {
	t.Parallel()
	vault := domain.Vault{ID: "v", Name: "v", Path: filepath.Join(t.TempDir(), "vault")}
	writeAssetFile(t, filepath.Join(vault.Path, "diagram.svg"), "<svg/>")

	head := askAsset(t, openAssetWindow(t, vault), "diagram.svg").Header()

	if got := head.Get("Content-Security-Policy"); head.Get("Content-Type") != "image/svg+xml" || !strings.Contains(got, "sandbox") {
		t.Fatalf("served as %q under policy %q, want a sandboxed picture", head.Get("Content-Type"), got)
	}
}
