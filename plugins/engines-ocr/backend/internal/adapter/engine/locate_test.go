package engine

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/plugins/engines-ocr/backend/domain/settings"
)

func TestLocateModelResolvesExplicitPath(t *testing.T) {
	dir := t.TempDir()
	explicit := filepath.Join(dir, "custom-model.onnx")
	if err := os.WriteFile(explicit, []byte("custom-model"), 0o644); err != nil {
		t.Fatal(err)
	}

	found, err := locateModel(explicit, "pp-doclayout.onnx", dir)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if found != explicit {
		t.Errorf("got %s, want %s", found, explicit)
	}
}

func TestLocateModelResolvesDirFallback(t *testing.T) {
	dir := t.TempDir()
	fallbackPath := filepath.Join(dir, "pp-doclayout.onnx")
	if err := os.WriteFile(fallbackPath, []byte("dir-fallback-model"), 0o644); err != nil {
		t.Fatal(err)
	}

	found, err := locateModel("", "pp-doclayout.onnx", dir)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if found != fallbackPath {
		t.Errorf("got %s, want %s", found, fallbackPath)
	}
}

func TestLocateModelErrorsWhenNotFound(t *testing.T) {
	dir := t.TempDir()
	_, err := locateModel("", "non-existent.onnx", dir)
	if err == nil {
		t.Fatal("expected error for non-existent model, got nil")
	}
}

func TestLocateModelPrecedence(t *testing.T) {
	dir := t.TempDir()
	explicit := filepath.Join(dir, "explicit.onnx")
	writeFile(t, explicit, []byte("explicit"), 0o644)

	dirPath := filepath.Join(dir, "pp-doclayout.onnx")
	writeFile(t, dirPath, []byte("dir"), 0o644)

	got, err := locateModel(explicit, "pp-doclayout.onnx", dir)
	if err != nil || got != explicit {
		t.Errorf("explicit precedence failed: got %s, err %v", got, err)
	}

}

func TestFindInFolderAndMissingExplicitFile(t *testing.T) {
	dir := t.TempDir()
	if got := findInFolder("", "locate.go"); got != "" {
		t.Fatalf("findInFolder with empty dir = %q, want empty", got)
	}
	if got := findInFolder(dir, ""); got != "" {
		t.Fatalf("findInFolder with empty fileName = %q, want empty", got)
	}

	if _, err := locateModel(filepath.Join(dir, "missing.onnx"), "pp-doclayout.onnx", ""); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("locateModel with missing explicit path = %v, want os.ErrNotExist", err)
	}

}

func writeFile(t *testing.T, path string, content []byte, perm os.FileMode) {
	t.Helper()
	if err := os.WriteFile(path, content, perm); err != nil {
		t.Fatal(err)
	}
}

func TestResolveSelectedModelThroughHost(t *testing.T) {
	address, _ := settings.FindRecognizer("pp-ocrv5-greek")
	if address != "rec-pp-ocrv5-greek" {
		t.Fatalf("pp-ocrv5-greek is fetched as %q", address)
	}
	ctx := t.Context()
	fetch := func(call context.Context, id string) (string, error) {
		if call != ctx || id != address {
			t.Fatalf("unexpected model request %s", id)
		}
		return "/shared/model", nil
	}
	files := modelFiles{dir: t.TempDir(), shouldDownload: true, fetch: fetch}
	got, err := files.resolve(ctx, "", address, "pp-ocr-rec.onnx")
	if err != nil || got != "/shared/model" {
		t.Fatalf("resolve = %q, %v", got, err)
	}
	files.shouldDownload = false
	if _, err := files.resolve(ctx, "", address, "pp-ocr-rec.onnx"); err == nil {
		t.Fatal("downloaded an absent model with downloads disabled")
	}
}

func TestMissingModelIsNamedWithItsID(t *testing.T) {
	address, _ := settings.FindRecognizer("pp-ocrv5-cyrillic")
	refused := errors.New("connection refused")
	fetch := func(context.Context, string) (string, error) { return "", refused }
	files := modelFiles{dir: t.TempDir(), shouldDownload: true, fetch: fetch}
	_, err := files.resolve(t.Context(), "", address, "pp-ocr-rec.onnx")
	got := newModelError("recognize", address, "", err)
	if !errors.Is(got, refused) || !strings.Contains(got.Error(), address) || !strings.Contains(got.Error(), "run Recognize again") {
		t.Fatalf("error = %v", got)
	}
	if shown := newModelError("detect", address, "/models/det.onnx", refused).Error(); !strings.Contains(shown, "/models/det.onnx") {
		t.Fatalf("error = %v", shown)
	}
}

func TestResolveCustomWithoutPathAndModelHelpers(t *testing.T) {
	files := modelFiles{dir: t.TempDir(), shouldDownload: true}
	if _, err := files.resolve(t.Context(), "", settings.RecognizerCustom, "pp-ocr-rec.onnx"); err == nil {
		t.Fatal("custom recognizer without path succeeded")
	}

	if got := getModelName("/opt/models/pp-doclayout.onnx"); got != "pp-doclayout" {
		t.Fatalf("getModelName = %q, want pp-doclayout", got)
	}
	_ = getCacheRoot()

	depths := getDepths([]string{"doc_title", "paragraph_title"})
	if depths["doc_title"] != 0 || depths["paragraph_title"] != 1 || len(depths) != 2 {
		t.Fatalf("getDepths = %v", depths)
	}
	set := createSet([]string{"text", "table"})
	if !set["text"] || !set["table"] || len(set) != 2 {
		t.Fatalf("createSet = %v", set)
	}

	rec := &Recognizer{model: Model{Layout: "l", Recognizer: "r", DPI: 150, From: "dir"}}
	if got := rec.GetRecognitionModel(); got != rec.model {
		t.Fatalf("GetRecognitionModel = %+v, want %+v", got, rec.model)
	}
	if err := rec.Close(); err != nil {
		t.Fatalf("Close on empty Recognizer = %v, want nil", err)
	}

	lib := NewLibrary()
	if lib == nil {
		t.Fatal("NewLibrary() = nil")
	}
	cfg := settings.NewDefaultConfig()
	cfg.Runtime = filepath.Join(t.TempDir(), "missing-onnxruntime.so")
	cfg.ShouldDownload = false
	if _, err := Open(t.Context(), lib, cfg, nil); err == nil {
		t.Fatal("Open with missing runtime succeeded")
	}
}
