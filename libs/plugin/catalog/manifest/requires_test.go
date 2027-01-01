package manifest_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
)

func TestABackendThatRequiresTheIdentityReportsIt(t *testing.T) {
	m, err := readBackendManifest(`{"entrypoint":"bin/atlas","requires":[{"name":"identity"}]}`)
	if err != nil {
		t.Fatal(err)
	}

	if !slices.Equal(m.Backend.Requires, []manifest.BackendRequirement{{Name: manifest.RequirementIdentity}}) || !m.Backend.HasRequirement(manifest.RequirementIdentity) {
		t.Errorf("requires = %v", m.Backend.Requires)
	}
}

func TestABackendThatNamesNoRequirementRequiresNothing(t *testing.T) {
	m, err := readBackendManifest(`{"entrypoint":"bin/atlas"}`)
	if err != nil {
		t.Fatal(err)
	}

	if m.Backend.HasRequirement(manifest.RequirementIdentity) {
		t.Error("the backend requires the identity")
	}
}

func TestAnUnknownOrRepeatedRequirementIsRefused(t *testing.T) {
	for _, requires := range []string{`[{"name":"plan"}]`, `[{"name":"Identity"}]`, `[{"name":"identity"},{"name":"identity","when":"true"}]`} {
		_, err := readBackendManifest(`{"entrypoint":"bin/atlas","requires":` + requires + `}`)
		if !errors.Is(err, manifest.ErrInvalidBackend) {
			t.Errorf("requires %s: error = %v, want ErrInvalidBackend", requires, err)
		}
	}
}

func TestBackendRequirementsReadOnlyActivationFacts(t *testing.T) {
	const condition = "app.target != 'mobile.notes' || activation.kind != 'call'"
	m, err := readBackendManifest(`{"entrypoint":"bin/atlas","requires":[{"name":"identity","when":"` + condition + `"}]}`)
	if err != nil || len(m.Backend.Requires) != 1 || m.Backend.Requires[0].When != condition {
		t.Fatalf("requirements = %v, error = %v", m.Backend.Requires, err)
	}
	for _, when := range []string{"app.platform == 'linux'", "window.isVaultOpen", "app.target", "activation.kind == 1"} {
		_, err := readBackendManifest(`{"entrypoint":"bin/atlas","requires":[{"name":"identity","when":"` + when + `"}]}`)
		if !errors.Is(err, manifest.ErrInvalidBackend) {
			t.Errorf("when %q: error = %v, want ErrInvalidBackend", when, err)
		}
	}
}
