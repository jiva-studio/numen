package launchenv

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func unsetEnv(t *testing.T, name string) {
	t.Helper()
	t.Setenv(name, "")
	if err := os.Unsetenv(name); err != nil {
		t.Fatal(err)
	}
}

func writeText(t *testing.T, text string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "value")
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func linuxMachine(canMakeUserNamespaces bool, drivers ...string) Machine {
	return Machine{
		OS:                    "linux",
		CanMakeUserNamespaces: func() bool { return canMakeUserNamespaces },
		IsDriverLoaded:        func(name string) bool { return slices.Contains(drivers, name) },
	}
}

func parseOne(t *testing.T, rule string) []Rule {
	t.Helper()
	rules, err := ParseRules([]byte("[" + rule + "]"))
	if err != nil {
		t.Fatal(err)
	}
	return rules
}

func apply(t *testing.T, rules []Rule, machine Machine) []RuleResult {
	t.Helper()
	applied, err := ApplyRules(rules, machine)
	if err != nil {
		t.Fatal(err)
	}
	return applied
}

func TestTheBuiltinRulesParse(t *testing.T) {
	rules, err := ReadBuiltinRules()
	if err != nil {
		t.Fatal(err)
	}
	at := slices.IndexFunc(rules, func(one Rule) bool { return one.ID == "ubuntu-unprivileged-userns" })
	if at < 0 {
		t.Fatalf("no rule ubuntu-unprivileged-userns in %v", rules)
	}
	rule := rules[at]
	if rule.Description == "" || !rule.IsEnabled() {
		t.Errorf("the rule is %+v", rule)
	}
	if rule.Set["WEBKIT_DISABLE_SANDBOX_THIS_IS_DANGEROUS"] != "1" || len(rule.Set) != 1 {
		t.Errorf("the rule sets %v", rule.Set)
	}
}

func TestTheSandboxRuleAppliesToAnAppImageWithoutUserNamespaces(t *testing.T) {
	const variable = "WEBKIT_DISABLE_SANDBOX_THIS_IS_DANGEROUS"
	rules, err := ReadBuiltinRules()
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name      string
		machine   Machine
		appImage  bool
		isApplied bool
	}{
		{"an AppImage where user namespaces cannot be made", linuxMachine(false), true, true},
		{"an AppImage where user namespaces can be made", linuxMachine(true), true, false},
		{"a package where user namespaces cannot be made", linuxMachine(false), false, false},
		{"an AppImage on macOS", Machine{OS: "darwin", CanMakeUserNamespaces: func() bool { return false }}, true, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			unsetEnv(t, variable)
			unsetEnv(t, "APPIMAGE")
			if c.appImage {
				t.Setenv("APPIMAGE", "/home/someone/numen.AppImage")
			}
			applied := apply(t, rules, c.machine)
			value, has := os.LookupEnv(variable)
			if c.isApplied != (len(applied) == 1) || c.isApplied != has || (has && value != "1") {
				t.Fatalf("applied %v, %s is %q (%v)", applied, variable, value, has)
			}
		})
	}
}

func TestTheDmabufRuleAppliesWhereTheNvidiaDriverIsLoaded(t *testing.T) {
	const variable = "WEBKIT_DISABLE_DMABUF_RENDERER"
	rules, err := ReadBuiltinRules()
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name      string
		machine   Machine
		isApplied bool
	}{
		{"Linux with the NVIDIA driver", linuxMachine(true, "nvidia"), true},
		{"Linux with the NVIDIA and Intel drivers", linuxMachine(true, "i915", "nvidia"), true},
		{"Linux with the AMD driver", linuxMachine(true, "amdgpu"), false},
		{"Linux with nouveau", linuxMachine(true, "nouveau"), false},
		{"macOS that answers nvidia", Machine{OS: "darwin", CanMakeUserNamespaces: func() bool { return true }, IsDriverLoaded: func(string) bool { return true }}, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			unsetEnv(t, variable)
			unsetEnv(t, "APPIMAGE")
			applied := apply(t, rules, c.machine)
			value, has := os.LookupEnv(variable)
			isApplied := slices.ContainsFunc(applied, func(one RuleResult) bool { return one.ID == "nvidia-dmabuf-renderer" })
			if c.isApplied != isApplied || c.isApplied != has || (has && value != "1") {
				t.Fatalf("applied %v, %s is %q (%v)", applied, variable, value, has)
			}
		})
	}
}

func TestTheDmabufRuleKeepsAVariableThePersonSet(t *testing.T) {
	const variable = "WEBKIT_DISABLE_DMABUF_RENDERER"
	t.Setenv(variable, "0")
	unsetEnv(t, "APPIMAGE")
	rules, err := ReadBuiltinRules()
	if err != nil {
		t.Fatal(err)
	}
	apply(t, rules, linuxMachine(true, "nvidia"))
	if got := os.Getenv(variable); got != "0" {
		t.Fatalf("%s became %q, want the person's 0", variable, got)
	}
}

func TestConditionKinds(t *testing.T) {
	one := writeText(t, "1\n")
	t.Setenv("NUMEN_TEST_PRESENT", "")
	unsetEnv(t, "NUMEN_TEST_ABSENT")
	for _, c := range []struct {
		condition string
		isMet     bool
	}{
		{`{"os":"linux"}`, true},
		{`{"os":"windows"}`, false},
		{`{"env":"NUMEN_TEST_PRESENT"}`, true},
		{`{"env":"NUMEN_TEST_ABSENT"}`, false},
		{`{"file":"` + one + `","equals":"1"}`, true},
		{`{"file":"` + one + `","equals":"0"}`, false},
		{`{"file":"` + filepath.Join(t.TempDir(), "missing") + `","equals":"1"}`, false},
		{`{"userNamespaces":false}`, true},
		{`{"userNamespaces":true}`, false},
		{`{"gpuDriver":"nvidia"}`, true},
		{`{"gpuDriver":"amdgpu"}`, false},
	} {
		t.Run(c.condition, func(t *testing.T) {
			unsetEnv(t, "NUMEN_TEST_SET")
			rules := parseOne(t, `{"id":"a","when":[`+c.condition+`],"set":{"NUMEN_TEST_SET":"x"}}`)
			applied := apply(t, rules, linuxMachine(false, "nvidia"))
			_, has := os.LookupEnv("NUMEN_TEST_SET")
			if c.isMet != (len(applied) == 1) || c.isMet != has {
				t.Fatalf("met %v, applied %v, set %v", c.isMet, applied, has)
			}
		})
	}
}

func TestARuleAppliesOnlyWhenAllItsConditionsHold(t *testing.T) {
	one := writeText(t, "1")
	t.Setenv("NUMEN_TEST_PRESENT", "yes")
	unsetEnv(t, "NUMEN_TEST_SET")
	rules := parseOne(t, `{"id":"a","when":[{"os":"linux"},{"env":"NUMEN_TEST_PRESENT"},{"file":"`+one+`","equals":"0"}],"set":{"NUMEN_TEST_SET":"x"}}`)
	if applied := apply(t, rules, linuxMachine(false)); len(applied) != 0 {
		t.Fatalf("applied %v with one condition false", applied)
	}
	if _, has := os.LookupEnv("NUMEN_TEST_SET"); has {
		t.Fatal("the variable was set")
	}
}

func TestEnvironmentVariablePrecedence(t *testing.T) {
	t.Setenv("NUMEN_TEST_OWN", "mine")
	unsetEnv(t, "NUMEN_TEST_SET")
	rules := parseOne(t, `{"id":"a","set":{"NUMEN_TEST_OWN":"rule","NUMEN_TEST_SET":"rule"}}`)
	applied := apply(t, rules, linuxMachine(false))
	if got := os.Getenv("NUMEN_TEST_OWN"); got != "mine" {
		t.Fatalf("the person's variable became %q", got)
	}
	if got := os.Getenv("NUMEN_TEST_SET"); got != "rule" {
		t.Fatalf("the rule's variable is %q", got)
	}
	want := []RuleResult{{ID: "a", Set: []string{"NUMEN_TEST_SET"}, Kept: []string{"NUMEN_TEST_OWN"}}}
	if len(applied) != 1 || !slices.Equal(applied[0].Set, want[0].Set) || !slices.Equal(applied[0].Kept, want[0].Kept) {
		t.Fatalf("applied %+v, want %+v", applied, want)
	}
}

func TestThePersonTurnsOffABuiltinRule(t *testing.T) {
	const variable = "WEBKIT_DISABLE_SANDBOX_THIS_IS_DANGEROUS"
	unsetEnv(t, variable)
	t.Setenv("APPIMAGE", "/home/someone/numen.AppImage")
	builtin, err := ReadBuiltinRules()
	if err != nil {
		t.Fatal(err)
	}
	own := parseOne(t, `{"id":"ubuntu-unprivileged-userns","enabled":false}`)
	if applied := apply(t, MergeRules(builtin, own), linuxMachine(false)); len(applied) != 0 {
		t.Fatalf("applied %v", applied)
	}
	if _, has := os.LookupEnv(variable); has {
		t.Fatalf("%s was set", variable)
	}
}

func TestThePersonAddsAndReplacesRules(t *testing.T) {
	unsetEnv(t, "NUMEN_TEST_A")
	unsetEnv(t, "NUMEN_TEST_B")
	builtin := parseOne(t, `{"id":"a","set":{"NUMEN_TEST_A":"builtin"}}`)
	own, err := ParseRules([]byte(`[{"id":"b","set":{"NUMEN_TEST_B":"own"}},{"id":"a","set":{"NUMEN_TEST_A":"own"}}]`))
	if err != nil {
		t.Fatal(err)
	}
	merged := MergeRules(builtin, own)
	if ids := []string{merged[0].ID, merged[1].ID}; len(merged) != 2 || !slices.Equal(ids, []string{"a", "b"}) {
		t.Fatalf("merged %+v", merged)
	}
	apply(t, merged, linuxMachine(false))
	if os.Getenv("NUMEN_TEST_A") != "own" || os.Getenv("NUMEN_TEST_B") != "own" {
		t.Fatalf("A is %q, B is %q", os.Getenv("NUMEN_TEST_A"), os.Getenv("NUMEN_TEST_B"))
	}
}

func TestRulesThatCannotBeReadAreRefused(t *testing.T) {
	for _, c := range []struct {
		rules string
		want  error
	}{
		{`[{"set":{"A":"1"}}]`, errNoID},
		{`[{"id":"a","when":[{}]}]`, errNoKind},
		{`[{"id":"a","when":[{"os":"linux","env":"A"}]}]`, errManyKinds},
		{`[{"id":"a","when":[{"file":"/proc/x"}]}]`, errFileNoEquals},
		{`[{"id":"a","when":[{"equals":"1"}]}]`, errEqualsNoFile},
		{`[{"id":"a","when":[{"env":"A","equals":"1"}]}]`, errEqualsNoFile},
		{`[{"id":"a","set":{"A=B":"1"}}]`, errInvalidName},
		{`[{"id":"a","when":[{"gpuDriver":"../nvidia"}]}]`, errInvalidDriver},
		{`[{"id":"a","when":[{"gpuDriver":"nvidia","os":"linux"}]}]`, errManyKinds},
		{`[{"id":"a","set":{"":"1"}}]`, errInvalidName},
		{`[{"id":"a"},{"id":"a"}]`, errDuplicateRule},
	} {
		if _, err := ParseRules([]byte(c.rules)); !errors.Is(err, c.want) {
			t.Errorf("%s gave %v, want %v", c.rules, err, c.want)
		}
	}
	if _, err := ParseRules([]byte(`[{"id":"a","when":[{"kernel":"6"}]}]`)); err == nil {
		t.Error("a condition of an unknown kind was read")
	}
	if _, err := ParseRules([]byte(`[{"id":"a","priority":"high","set":{"A":"1"}}]`)); err == nil {
		t.Error("a rule with a field of no meaning was read")
	}
}

func TestRulesThatAreNotAListFailWithTheDecoderError(t *testing.T) {
	rules, err := ParseRules([]byte(`[{"id":"a",`))
	if !errors.Is(err, io.ErrUnexpectedEOF) || rules != nil {
		t.Errorf("cut-off JSON gave %v and %v, want the decoder's unexpected end", rules, err)
	}
	rules, err = ParseRules([]byte(`{"id":"a"}`))
	var mistyped *json.UnmarshalTypeError
	if !errors.As(err, &mistyped) || rules != nil {
		t.Errorf("an object in place of the list gave %v and %v, want the decoder's type fault", rules, err)
	}
}

// A rule turned on in so many words applies as one that says nothing does.
func TestARuleTurnedOnApplies(t *testing.T) {
	unsetEnv(t, "NUMEN_TEST_SET")
	rules := parseOne(t, `{"id":"a","enabled":true,"set":{"NUMEN_TEST_SET":"x"}}`)
	if applied := apply(t, rules, linuxMachine(false)); len(applied) != 1 || os.Getenv("NUMEN_TEST_SET") != "x" {
		t.Fatalf("applied %v, the variable is %q", applied, os.Getenv("NUMEN_TEST_SET"))
	}
}

// A rule turned off, or one whose conditions fail, leaves the rules after it to apply.
func TestTheRulesAfterOneThatDoesNotApplyStillApply(t *testing.T) {
	unsetEnv(t, "NUMEN_TEST_OFF")
	unsetEnv(t, "NUMEN_TEST_OTHER_OS")
	unsetEnv(t, "NUMEN_TEST_SET")
	rules, err := ParseRules([]byte(`[
		{"id":"off","enabled":false,"set":{"NUMEN_TEST_OFF":"x"}},
		{"id":"windows","when":[{"os":"windows"}],"set":{"NUMEN_TEST_OTHER_OS":"x"}},
		{"id":"last","set":{"NUMEN_TEST_SET":"x"}}
	]`))
	if err != nil {
		t.Fatal(err)
	}
	applied := apply(t, rules, linuxMachine(false))
	if len(applied) != 1 || applied[0].ID != "last" || os.Getenv("NUMEN_TEST_SET") != "x" {
		t.Fatalf("applied %+v, the last rule's variable is %q", applied, os.Getenv("NUMEN_TEST_SET"))
	}
	for _, name := range []string{"NUMEN_TEST_OFF", "NUMEN_TEST_OTHER_OS"} {
		if _, has := os.LookupEnv(name); has {
			t.Errorf("%s was set by a rule that does not apply", name)
		}
	}
}

// The system cannot set a variable with no name: the rule that names one returns the system error, the rules
// before it stay applied and the rules after it do not apply.
func TestAVariableTheSystemCannotSetStopsTheRules(t *testing.T) {
	unsetEnv(t, "NUMEN_TEST_BEFORE")
	unsetEnv(t, "NUMEN_TEST_SET")
	rules := []Rule{
		{ID: "before", Set: map[string]string{"NUMEN_TEST_BEFORE": "x"}},
		{ID: "nameless", Set: map[string]string{"": "x"}},
		{ID: "after", Set: map[string]string{"NUMEN_TEST_SET": "x"}},
	}
	applied, err := ApplyRules(rules, linuxMachine(false))
	var syscallError *os.SyscallError
	if !errors.As(err, &syscallError) || !strings.Contains(err.Error(), "rule nameless") {
		t.Fatalf("a variable with no name gave %v, want the system error", err)
	}
	if len(applied) != 1 || applied[0].ID != "before" {
		t.Errorf("applied %+v before the fault, want the rule before it", applied)
	}
	if _, has := os.LookupEnv("NUMEN_TEST_SET"); has {
		t.Error("a rule after the fault was applied")
	}
}

// A file condition with no value to compare to is met by no file, and a file that cannot be read meets no value,
// the empty one included.
func TestAFileConditionIsMetOnlyByAReadableFileWithTheValue(t *testing.T) {
	empty := ""
	for name, condition := range map[string]Condition{
		"no value":            {File: writeText(t, "1")},
		"a missing file":      {File: filepath.Join(t.TempDir(), "missing"), Equals: &empty},
		"a folder for a file": {File: t.TempDir(), Equals: &empty},
	} {
		t.Run(name, func(t *testing.T) {
			unsetEnv(t, "NUMEN_TEST_SET")
			rules := []Rule{{ID: "a", When: []Condition{condition}, Set: map[string]string{"NUMEN_TEST_SET": "x"}}}
			if applied := apply(t, rules, linuxMachine(false)); len(applied) != 0 {
				t.Fatalf("applied %v", applied)
			}
		})
	}
}
