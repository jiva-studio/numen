package tools

import (
	"context"
	"slices"
	"testing"
)

func newRegistryWithRequires(t *testing.T) *Registry {
	t.Helper()
	registry := New()
	for _, spec := range []Spec{
		{Name: "fixture_write", Description: "Writes the fixture.", Effect: ReadWrite, Requires: []string{"vault:manage"}},
		{Name: "fixture_read", Description: "Reads the fixture.", Effect: ReadOnly},
	} {
		if err := Add(registry, spec, func(context.Context, greetIn) (greetOut, error) { return greetOut{}, nil }); err != nil {
			t.Fatal(err)
		}
	}
	return registry
}

func TestToolRequiredPermissionsAreSentOverTheWire(t *testing.T) {
	listing, err := serveRegistry(t, newRegistryWithRequires(t)).ListTools(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	if len(listing.Tools) != 2 || !slices.Equal(listing.Tools[0].Requires, []string{"vault:manage"}) || len(listing.Tools[1].Requires) != 0 {
		t.Errorf("the client read the tools %+v", listing.Tools)
	}
}
