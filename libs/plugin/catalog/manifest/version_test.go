package manifest_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
	"github.com/jiva-studio/numen/libs/plugin/catalog/manifestjson"
)

func TestAnIncompatibleManifestReportsItsReason(t *testing.T) {
	read := func(text string) manifest.Manifest {
		t.Helper()
		m, err := manifestjson.Read(strings.NewReader(text))
		if err != nil {
			t.Fatal(err)
		}
		return m
	}
	head := `{"id":"a.b","name":"A","version":"1.0.0"`
	cases := []struct {
		name   string
		m      manifest.Manifest
		env    manifest.Environment
		reason manifest.IncompatibleReason
	}{
		{"another window", read(head + `,"targets":["desktop.cards"]}`), manifest.Environment{Target: "desktop.notes"}, manifest.ReasonTarget},
		{"a newer protocol", manifest.Manifest{Protocol: manifest.ProtocolVersion + 1}, manifest.Environment{Target: "desktop.notes"}, manifest.ReasonProtocol},
	}
	for _, one := range cases {
		err := manifest.NewRequirements(one.m.Targets, one.m.Protocol).Check(one.env)

		var incompatible *manifest.IncompatibleError
		if !errors.As(err, &incompatible) || incompatible.Reason != one.reason || incompatible.Detail == "" {
			t.Errorf("%s: error = %v, want reason %q with a detail", one.name, err, one.reason)
		}
		if !errors.Is(err, manifest.ErrIncompatible) || errors.Is(err, manifest.ErrInvalidID) {
			t.Errorf("%s: error is not ErrIncompatible", one.name)
		}
	}
}

func TestAPluginRunsWhereItsRequirementsAreMet(t *testing.T) {
	if manifest.ProtocolVersion != 1 {
		t.Fatalf("ProtocolVersion = %d, want 1", manifest.ProtocolVersion)
	}
	if got := (manifest.Manifest{}).Protocol.GetVersion(); got != 1 {
		t.Errorf("GetVersion() = %d, want 1", got)
	}
	if got := manifest.Protocol(2).GetVersion(); got != 2 {
		t.Errorf("GetVersion(2) = %d, want 2", got)
	}
	if !(manifest.Manifest{}).Targets.CanRunIn("desktop.notes") {
		t.Error("empty targets should support any target")
	}
	m, err := manifestjson.Read(strings.NewReader(
		`{"id":"a.b","name":"A","version":"1.0.0","targets":["desktop.notes"]}`))
	if err != nil {
		t.Fatal(err)
	}

	env := manifest.Environment{Target: "desktop.notes"}
	if err := manifest.NewRequirements(m.Targets, m.Protocol).Check(env); err != nil {
		t.Errorf("%+v: %v", env, err)
	}
	if !m.Targets.CanRunIn("desktop.notes") || m.Targets.CanRunIn("desktop.cards") {
		t.Error("Supports does not follow the targets")
	}
}
