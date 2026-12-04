package compositionroot

import (
	"os"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/tools/checks/structure/go/load"
)

// The rule rejects a package below the root outside its internal folder, and accepts the root, a package of its
// internal folder and a package beside it.
func TestCompositionRootRule_RejectsAPackageBelowTheRoot(t *testing.T) {
	dir := load.WriteTreeFixture(t, map[string]string{
		"container/container.go":                  "package container\n\nfunc New() {}\n",
		"container/settings/settings.go":          "package settings\n\nfunc Load() {}\n",
		"container/internal/vaultwiring/vault.go": "package vaultwiring\n\nfunc Open() {}\n",
		"containerkit/kit.go":                     "package containerkit\n\nfunc Build() {}\n",
	})
	found, isRootRead := getRootSubpackages(load.LoadFixture(t, dir), "fixture/container")
	if want := []string{"settings.go:1 fixture/container/settings"}; !isRootRead || !slices.Equal(load.FormatFindings(found), want) {
		t.Errorf("the rule rejects %v with the root read %v, want %v", load.FormatFindings(found), isRootRead, want)
	}
}

func TestMain(m *testing.M) {
	os.Exit(load.RunTests(m))
}
