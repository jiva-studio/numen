package containerclosures

import (
	"slices"
	"testing"

	"github.com/jiva-studio/numen/tools/checks/structure/go/load"
)

func TestCapturedAssignmentRule_RejectsANestedClosureAssigningAVariableOfItsEnclosingClosure(t *testing.T) {
	dir := load.WriteTreeFixture(t, map[string]string{
		"container/wire.go": `package container

func Wire() func() {
	return func() {
		ready := false
		mark := func() {
			ready = true
		}
		mark()
		_ = ready
	}
}
`,
	})
	want := []string{"wire.go:7 assigns ready, a variable the function literal captures"}
	if got := load.FormatFindings(listCapturedAssignments(load.LoadFixture(t, dir)[0])); !slices.Equal(got, want) {
		t.Errorf("the rule rejects %v, want %v", got, want)
	}
}

func TestCapturedAssignmentRule_KeepsAFindingBeforeAnAssignmentThroughACall(t *testing.T) {
	dir := load.WriteTreeFixture(t, map[string]string{
		"container/wire.go": `package container

func slot() *int { x := 0; return &x }

func Wire() func() {
	count := 0
	return func() {
		count = 1
		*slot() = 2
		_ = count
	}
}
`,
	})
	want := []string{"wire.go:8 assigns count, a variable the function literal captures"}
	if got := load.FormatFindings(listCapturedAssignments(load.LoadFixture(t, dir)[0])); !slices.Equal(got, want) {
		t.Errorf("the rule rejects %v, want %v", got, want)
	}
}
