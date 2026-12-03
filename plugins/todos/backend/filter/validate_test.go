package filter

import (
	"strings"
	"testing"

	"github.com/jiva-studio/numen/plugins/todos/backend/todo"
)

func TestAFilterThatAsksForSomethingKnownIsValid(t *testing.T) {
	valid := []Filter{
		{},
		{Status: []todo.Status{todo.StatusOpen, todo.StatusDone, todo.StatusOther}, Due: DueNextSevenDays, Priorities: []string{"B"}},
		{Due: DueRange, From: "2026-11-01", To: "2026-11-30"},
		{Due: DueRange, To: "2026-11-30"},
	}
	for _, f := range valid {
		if err := f.Validate(); err != nil {
			t.Errorf("Validate(%+v) = %v, want nil", f, err)
		}
	}
}

func TestAFilterThatAsksForSomethingUnknownIsRefusedWithTheReason(t *testing.T) {
	cases := []struct {
		name string
		f    Filter
		want string
	}{
		{"status", Filter{Status: []todo.Status{"gone"}}, `status "gone"`},
		{"due", Filter{Due: "soon"}, `due "soon"`},
		{"from without a range", Filter{From: "2026-11-01"}, "need due range"},
		{"to without a range", Filter{Due: DueToday, To: "2026-11-01"}, "need due range"},
		{"from that is no date", Filter{Due: DueRange, From: "2026-02-30"}, `"2026-02-30" is not a YYYY-MM-DD date`},
		{"to that is no date", Filter{Due: DueRange, To: "tomorrow"}, `"tomorrow" is not a YYYY-MM-DD date`},
		{"priority of a digit", Filter{Priorities: []string{"1"}}, `priority "1"`},
		{"priority in lower case", Filter{Priorities: []string{"a"}}, `priority "a"`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if err := c.f.Validate(); err == nil || !strings.Contains(err.Error(), c.want) {
				t.Errorf("Validate = %v, want it to mention %q", err, c.want)
			}
		})
	}
}

func TestParsePriorityReturnsTheLetterInUpperCase(t *testing.T) {
	if got, err := ParsePriority(" b "); got != "B" || err != nil {
		t.Errorf("ParsePriority = %q, %v, want B", got, err)
	}
	if _, err := ParsePriority("ab"); err == nil {
		t.Error("ParsePriority(ab) = nil, want an error")
	}
}
