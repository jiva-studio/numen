package process_test

import (
	"errors"
	"io"
	"os"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/plugins/engines-ocr/backend/internal/adapter/process"
)

func TestIsMockMLReadsEnv(t *testing.T) {
	var p process.Process

	t.Setenv(process.EnvMockML, "")
	if p.IsMockML() {
		t.Fatal("IsMockML() = true when unset, want false")
	}
	t.Setenv(process.EnvMockML, "false")
	if p.IsMockML() {
		t.Fatal("IsMockML() = true for false, want false")
	}
	t.Setenv(process.EnvMockML, "true")
	if !p.IsMockML() {
		t.Fatal("IsMockML() = false for true, want true")
	}
}

func TestGetConfigReadsEnvironmentOverrides(t *testing.T) {
	var p process.Process

	t.Setenv("NUMEN_OCR_DIR", "")
	t.Setenv("NUMEN_MODELS_DIR", "")
	t.Setenv("NUMEN_OCR_RUNTIME", "")
	cfg := p.GetConfig()
	if cfg.Dir != "" || cfg.Runtime != "" {
		t.Fatalf("default config = %+v, want empty dir and runtime", cfg)
	}

	t.Setenv("NUMEN_MODELS_DIR", "/models/shared")
	cfg = p.GetConfig()
	if cfg.Dir != "/models/shared" {
		t.Fatalf("Dir = %q, want /models/shared", cfg.Dir)
	}

	t.Setenv("NUMEN_OCR_DIR", "/models/ocr")
	t.Setenv("NUMEN_OCR_RUNTIME", "/opt/onnx/libonnxruntime.so")
	cfg = p.GetConfig()
	if cfg.Dir != "/models/ocr" || cfg.Runtime != "/opt/onnx/libonnxruntime.so" {
		t.Fatalf("override config = %+v, want dir=/models/ocr runtime=/opt/onnx/libonnxruntime.so", cfg)
	}
}

func captureStderr(t *testing.T, fn func()) string {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	orig := os.Stderr
	os.Stderr = w
	defer func() {
		os.Stderr = orig
	}()

	fn()

	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	out, err := io.ReadAll(r)
	if err != nil {
		t.Fatal(err)
	}
	if err := r.Close(); err != nil {
		t.Fatal(err)
	}
	return string(out)
}

func TestReportCloseErrorAndReportErrorWriteToStderr(t *testing.T) {
	var p process.Process

	out := captureStderr(t, func() {
		p.ReportCloseError(errors.New("close boom"))
	})
	if !strings.Contains(out, "engines-ocr: close the recognizer: close boom") {
		t.Fatalf("ReportCloseError output = %q", out)
	}

	out = captureStderr(t, func() {
		p.ReportError("background step", nil)
	})
	if out != "" {
		t.Fatalf("ReportError(nil) wrote %q, want empty", out)
	}

	out = captureStderr(t, func() {
		p.ReportError("background step", errors.New("step boom"))
	})
	if !strings.Contains(out, "engines-ocr: background step: step boom") {
		t.Fatalf("ReportError output = %q", out)
	}
}
