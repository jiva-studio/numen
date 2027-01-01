package engine

import (
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	read "github.com/getcharzp/go-ocr"
	"github.com/jiva-studio/numen/plugins/engines-ocr/backend/domain/settings"
)

type measuredReader struct {
	lineReader
	name string
	t    *testing.T
}

func (r measuredReader) RunOCR(page image.Image) ([]read.RecResult, error) {
	lines, err := r.lineReader.RunOCR(page)
	for _, line := range lines {
		r.t.Logf("MATCH %s %.6f %q", r.name, line.Score, line.Text)
	}
	return lines, err
}

func TestMeasureLineScores(t *testing.T) {
	cfg := settings.NewDefaultConfig()
	cfg.Dir = os.Getenv("RUNNER_TEMP")
	cfg.Runtime = filepath.Join(cfg.Dir, "libonnxruntime.so")
	cfg.ShouldDownload = false
	r, err := Open(t.Context(), NewLibrary(), cfg, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	reader := r.lines
	paths, err := filepath.Glob(filepath.Join(cfg.Dir, "samples", "*.png"))
	if err != nil || len(paths) == 0 {
		t.Fatal("missing samples", err)
	}
	for _, path := range paths {
		name := strings.TrimSuffix(filepath.Base(path), ".png")
		ref, err := os.ReadFile(strings.TrimSuffix(path, ".png") + ".txt")
		if err != nil {
			t.Fatal(err)
		}
		f, err := os.Open(path)
		if err != nil {
			t.Fatal(err)
		}
		img, err := png.Decode(f)
		f.Close()
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("REFERENCE %s %q", name, strings.TrimSpace(string(ref)))
		lines, err := reader.RunOCR(img)
		if err != nil {
			t.Fatal(err)
		}
		for _, line := range lines {
			t.Logf("READ %s %.6f %q", name, line.Score, line.Text)
		}
		if strings.HasPrefix(name, "line-") {
			continue
		}
		r.lines = measuredReader{lineReader: reader, name: name, t: t}
		blocks, err := r.Recognize(t.Context(), img)
		if err != nil {
			t.Fatal(err)
		}
		for _, block := range blocks {
			t.Logf("PAGE %s %q", name, block.Text)
		}
	}
}
