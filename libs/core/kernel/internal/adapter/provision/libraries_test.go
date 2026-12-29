package provision

import (
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
)

func TestARuntimeTheApplicationShipsIsReadyUnderItsName(t *testing.T) {
	t.Parallel()
	provisioner := NewFileProvisioner(Config{
		Libraries: map[string]string{"sample-runtime": "libsample.so"}, Dir: t.TempDir(), Offline: true,
	})
	runtime := manifest.DependencyRequirement{ID: "sample-runtime", Kind: manifest.DependencyKindRuntime, Metadata: map[string]string{"envVar": "SAMPLE_RUNTIME_LIB"}}

	resolved, state, err := provisioner.Resolve(runtime)
	if err != nil || state != plugin.DependencyStateReady || resolved.EnvVars["SAMPLE_RUNTIME_LIB"] != "libsample.so" {
		t.Errorf("resolved %v, %v, %v; want the shipped library ready", resolved, state, err)
	}
	provisioned, err := provisioner.Provision(t.Context(), runtime, nil)
	if err != nil || provisioned.PrimaryPath != "libsample.so" {
		t.Errorf("provisioned %v, %v; want the shipped library", provisioned, err)
	}

	model := manifest.DependencyRequirement{ID: "sample-runtime", Kind: manifest.DependencyKindModel}
	if _, err := provisioner.Provision(t.Context(), model, nil); err == nil {
		t.Error("a model of the same id was taken for the shipped library")
	}
}
