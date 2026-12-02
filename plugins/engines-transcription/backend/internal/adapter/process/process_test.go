package process

import (
	"errors"
	"testing"
)

func TestGetConfigOverridesFromEnv(t *testing.T) {
	t.Setenv(envModelsDir, "")
	t.Setenv("NUMEN_ONNX_RUNTIME", "")
	base := Process{}.GetConfig()
	if base.Dir != "" || base.Runtime != "" {
		t.Fatalf("expected empty Dir and Runtime, got %+v", base)
	}

	t.Setenv(envModelsDir, "/env/models")
	t.Setenv("NUMEN_ONNX_RUNTIME", "/env/ort.so")
	fromEnv := Process{}.GetConfig()
	if fromEnv.Dir != "/env/models" || fromEnv.Runtime != "/env/ort.so" {
		t.Fatalf("expected env overrides, got %+v", fromEnv)
	}
}

func TestIsMockML(t *testing.T) {
	t.Setenv(EnvMockML, "")
	if (Process{}).IsMockML() {
		t.Error("IsMockML() = true when unset, want false")
	}
	t.Setenv(EnvMockML, "false")
	if (Process{}).IsMockML() {
		t.Error("IsMockML() = true when false, want false")
	}
	t.Setenv(EnvMockML, "true")
	if !(Process{}).IsMockML() {
		t.Error("IsMockML() = false when true, want true")
	}
}

func TestReportErrors(t *testing.T) {
	var p Process
	p.ReportCloseError(errors.New("close failed"))
	p.ReportError("transcribe", errors.New("boom"))
	p.ReportError("transcribe", nil)
}
