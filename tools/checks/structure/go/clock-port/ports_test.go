package clockport

import (
	"testing"

	"github.com/jiva-studio/numen/tools/checks/structure/go/load"
	"golang.org/x/tools/go/packages"
)

func TestGetClockPorts_FindsAPortDeclaredAfterATypeOfATestFile(t *testing.T) {
	dir := load.WriteFiles(t, map[string]string{
		"port/clock.go": `package port

import "time"

type Clock interface {
	Now() time.Time
}
`,
		"port/clock_test.go": `package port

type Alarm struct{}
`,
	})
	var tests []*packages.Package
	for _, pkg := range load.LoadPackages(t, dir, []string{"GOWORK=off"}, "./...") {
		if load.IsTestVariant(pkg) && pkg.PkgPath == "fixture/port" {
			tests = append(tests, pkg)
		}
	}
	if len(tests) != 1 {
		t.Fatalf("%d test packages of fixture/port loaded, want 1", len(tests))
	}
	if got := getClockPorts(tests); len(got) != 1 {
		t.Errorf("getClockPorts found %d ports, want the Clock of clock.go", len(got))
	}
}

func TestGetMachineClockReads_SkipsAPackageWithoutTypeInformation(t *testing.T) {
	dir := load.WriteFiles(t, map[string]string{
		"impl/read.go": `package impl

import "time"

func Read() time.Time { return time.Now() }
`,
	})
	loaded := load.LoadPackages(t, dir, []string{"GOWORK=off"}, "./...")
	untyped := *loaded[0]
	untyped.TypesInfo = nil
	if got := getMachineClockReads([]*packages.Package{&untyped}); len(got) != 0 {
		t.Errorf("getMachineClockReads = %+v from a package without type information, want nothing", got)
	}
}

func TestGetMachineClockReads_RefusesAFunctionNamedNowThatIsNoMethod(t *testing.T) {
	dir := load.WriteFiles(t, map[string]string{
		"port/clock.go": `package port

import "time"

type Clock interface {
	Now() time.Time
}

func Now() time.Time { return time.Now() }
`,
	})
	reads := getMachineClockReads(load.LoadPackages(t, dir, []string{"GOWORK=off"}, "./..."))
	if len(reads) != 1 || reads[0].isSanctioned {
		t.Errorf("getMachineClockReads = %+v, want the one time.Now of the function Now, not sanctioned", reads)
	}
}
