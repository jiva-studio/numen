package note_test

import (
	"testing"

	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/note"
)

func TestIsCaseClash(t *testing.T) {
	cases := []struct {
		name string
		a, b string
		want bool
	}{
		{"names that differ in case", "Papers/Report.pdf", "Papers/report.pdf", true},
		{"names that differ in composition", "Café.md", "Café.md", false},
		{"names that differ in case and composition", "CafÉ.md", "Café.md", true},
		{"equal names", "Papers/Report.pdf", "Papers/Report.pdf", false},
		{"other names", "Papers/Report.pdf", "Papers/Plan.pdf", false},
		{"names of other folders", "Papers/Report.pdf", "papers2/Report.pdf", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := note.IsCaseClash(c.a, c.b); got != c.want {
				t.Errorf("IsCaseClash(%q, %q) = %v, want %v", c.a, c.b, got, c.want)
			}
		})
	}
}
