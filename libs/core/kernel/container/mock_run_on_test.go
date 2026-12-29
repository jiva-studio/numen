//go:build numen_debug

package container

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
)

func TestAMockRunProvisionsPlaceholders(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	t.Setenv("HOME", t.TempDir())
	_, roles := newPluginRoles(GetClock(NewResources()), "md.numen.test", "")
	registry := roles.newDependencyRegistry(RunModeMock, "")

	model := manifest.DependencyRequirement{
		ID: "pp-ocr-det", Kind: manifest.DependencyKindModel,
		SourceURL:      "https://models.invalid/det.onnx",
		ChecksumSHA256: "a431985659dc921974177a95adcfbb90fd9e51989a5e04d70d0b75f597b6e61d",
		Metadata:       map[string]string{"fileName": "pp-ocr-det.onnx", "envVar": "NUMEN_DEPENDENCY_PP_OCR_DET"},
	}
	resolved, err := registry.Provision(t.Context(), model, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := resolved.EnvVars["NUMEN_DEPENDENCY_PP_OCR_DET"]; got != resolved.PrimaryPath || filepath.Base(got) != "pp-ocr-det.onnx" {
		t.Errorf("the model is named %v, want the placeholder %s", resolved.EnvVars, resolved.PrimaryPath)
	}
	if info, err := os.Stat(resolved.PrimaryPath); err != nil || info.Size() != 0 {
		t.Errorf("the placeholder is %v, %v; want an empty file", info, err)
	}

	runtime := manifest.DependencyRequirement{ID: "sample-runtime", Kind: manifest.DependencyKindRuntime, Metadata: map[string]string{"envVar": "SAMPLE_RUNTIME_LIB"}}
	resolved, err = registry.Provision(t.Context(), runtime, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(resolved.EnvVars) != 1 || resolved.EnvVars["SAMPLE_RUNTIME_LIB"] != resolved.PrimaryPath {
		t.Errorf("the runtime is named %v", resolved.EnvVars)
	}
}
