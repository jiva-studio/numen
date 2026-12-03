// Package drivingoneusecase is the check `go/driving-one-use-case`.
package drivingoneusecase

import (
	"testing"

	"github.com/jiva-studio/numen/tools/checks/structure/go/load"
)

// A function of a driving adapter reaches one use case: two are a scenario, which belongs in a use case. An
// adapter drives the core when it imports a use case package. A use case is reached through a field of its type,
// through an interface with an Execute method, through a function field of the signature of an Execute
// method, and through an Execute method taken as a value.
func Check(t *testing.T, workspace load.WorkspacePackages) {
	t.Helper()
	pkgs := load.GetModulePackages(t, workspace, "libs/core/kernel")
	found, functions := load.ListManyUseCaseCalls(pkgs, load.CoreImportPath)
	for _, one := range found {
		t.Errorf("%s %s: a driving adapter calls one use case", one.Position, one.Name)
	}
	if functions == 0 {
		t.Fatalf("%d driving-adapter functions reach a use case: the walk is not reading them", functions)
	}
}
