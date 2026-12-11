// Package workspace runs the checks that read the type-checked workspace on one load of it.
package workspace

import (
	"encoding/json"
	"os"
	"slices"
	"testing"

	adapterbuildsnousecase "github.com/jiva-studio/numen/tools/checks/structure/go/adapter-builds-no-use-case"
	ambientstate "github.com/jiva-studio/numen/tools/checks/structure/go/ambient-state"
	apitypes "github.com/jiva-studio/numen/tools/checks/structure/go/api-types"
	clockport "github.com/jiva-studio/numen/tools/checks/structure/go/clock-port"
	compositionroot "github.com/jiva-studio/numen/tools/checks/structure/go/composition-root"
	containerclosures "github.com/jiva-studio/numen/tools/checks/structure/go/container-closures"
	corereexport "github.com/jiva-studio/numen/tools/checks/structure/go/core-reexport"
	deadexports "github.com/jiva-studio/numen/tools/checks/structure/go/dead-exports"
	drivingoneusecase "github.com/jiva-studio/numen/tools/checks/structure/go/driving-one-use-case"
	exhaustructinclude "github.com/jiva-studio/numen/tools/checks/structure/go/exhaustruct-include"
	handlerclock "github.com/jiva-studio/numen/tools/checks/structure/go/handler-clock"
	interfacesize "github.com/jiva-studio/numen/tools/checks/structure/go/interface-size"
	jsonkeys "github.com/jiva-studio/numen/tools/checks/structure/go/json-keys"
	lintconfig "github.com/jiva-studio/numen/tools/checks/structure/go/lint-config"
	"github.com/jiva-studio/numen/tools/checks/structure/go/load"
	mutableusecase "github.com/jiva-studio/numen/tools/checks/structure/go/mutable-use-case"
	portcalls "github.com/jiva-studio/numen/tools/checks/structure/go/port-calls"
	portshape "github.com/jiva-studio/numen/tools/checks/structure/go/port-shape"
	scancomplete "github.com/jiva-studio/numen/tools/checks/structure/go/scan-complete"
	sdkprotocolencapsulation "github.com/jiva-studio/numen/tools/checks/structure/go/sdk-protocol-encapsulation"
	structsize "github.com/jiva-studio/numen/tools/checks/structure/go/struct-size"
	structusecases "github.com/jiva-studio/numen/tools/checks/structure/go/struct-use-cases"
	testskip "github.com/jiva-studio/numen/tools/checks/structure/go/test-skip"
	testswitch "github.com/jiva-studio/numen/tools/checks/structure/go/test-switch"
	usecaseports "github.com/jiva-studio/numen/tools/checks/structure/go/use-case-ports"
	usecasetimer "github.com/jiva-studio/numen/tools/checks/structure/go/use-case-timer"
	wiringonly "github.com/jiva-studio/numen/tools/checks/structure/go/wiring-only"
	wiringpackage "github.com/jiva-studio/numen/tools/checks/structure/go/wiring-package"
)

// A rule is the part of a check that reads the workspace, named after the folder of the check. Its start runs
// before the workspace loads and returns the check.
type rule struct {
	name  string
	start func(t *testing.T) func(*testing.T, load.WorkspacePackages)
}

func listRules() []rule {
	return []rule{
		{"adapter-builds-no-use-case", newStart(adapterbuildsnousecase.Check)},
		{"ambient-state", newStart(ambientstate.Check)},
		{"api-types", newStart(apitypes.Check)},
		{"clock-port", newStart(clockport.Check)},
		{"composition-root", newStart(compositionroot.Check)},
		{"container-closures", newStart(containerclosures.Check)},
		{"core-reexport", newStart(corereexport.Check)},
		{"dead-exports", deadexports.Start},
		{"driving-one-use-case", newStart(drivingoneusecase.Check)},
		{"exhaustruct-include", newStart(exhaustructinclude.Check)},
		{"handler-clock", newStart(handlerclock.Check)},
		{"interface-size", newStart(interfacesize.Check)},
		{"json-keys", newStart(jsonkeys.Check)},
		{"lint-config", newStart(lintconfig.Check)},
		{"mutable-use-case", newStart(mutableusecase.Check)},
		{"port-calls", newStart(portcalls.Check)},
		{"port-shape", newStart(portshape.Check)},
		{"scan-complete", newStart(scancomplete.Check)},
		{"sdk-protocol-encapsulation", newStart(sdkprotocolencapsulation.Check)},
		{"struct-size", newStart(structsize.Check)},
		{"struct-use-cases", newStart(structusecases.Check)},
		{"use-case-ports", newStart(usecaseports.Check)},
		{"test-skip", newStart(testskip.Check)},
		{"test-switch", newStart(testswitch.Check)},
		{"use-case-timer", newStart(usecasetimer.Check)},
		{"wiring-only", newStart(wiringonly.Check)},
		{"wiring-package", newStart(wiringpackage.Check)},
	}
}

func newStart(check func(*testing.T, load.WorkspacePackages)) func(*testing.T) func(*testing.T, load.WorkspacePackages) {
	return func(*testing.T) func(*testing.T, load.WorkspacePackages) { return check }
}

// Each rule runs as a subtest, so `-run 'TestWorkspaceRules/^(a|b)$'` selects rules. The workspace loads after
// every selected rule has started, and not at all when no rule is selected.
func TestWorkspaceRules(t *testing.T) {
	if testing.Short() {
		t.Skip("loads and type-checks the modules of the workspace")
	}
	if marked, rules := listMarkedChecks(t), listRuleNames(); !slices.Equal(marked, rules) {
		t.Fatalf("the checks marked workspace in tools/checks/rules.json are %v, the rules here are %v", marked, rules)
	}
	var workspace load.WorkspacePackages
	selected := 0
	for _, one := range listRules() {
		t.Run(one.name, func(t *testing.T) {
			check := one.start(t)
			selected++
			t.Parallel()
			if workspace == nil {
				t.Fatal("the workspace did not load")
			}
			check(t, workspace)
		})
	}
	if selected > 0 {
		workspace = load.LoadWorkspace(t)
	}
}

func TestMain(m *testing.M) {
	os.Exit(load.RunTests(m))
}

func listRuleNames() []string {
	var names []string
	for _, one := range listRules() {
		names = append(names, one.name)
	}
	slices.Sort(names)
	return names
}

func listMarkedChecks(t *testing.T) []string {
	t.Helper()
	raw, err := os.ReadFile("../../../../tools/checks/rules.json")
	if err != nil {
		t.Fatal(err)
	}
	var registry struct {
		Checks []struct {
			Target    string `json:"target"`
			Workspace bool   `json:"workspace"`
		} `json:"checks"`
	}
	if err := json.Unmarshal(raw, &registry); err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, check := range registry.Checks {
		if check.Workspace {
			names = append(names, check.Target)
		}
	}
	slices.Sort(names)
	return names
}
