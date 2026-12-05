package textskips_test

import (
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/usecase/textskips"
)

func TestCanceledTextIsSkippedUntilAReportedChange(t *testing.T) {
	skips := textskips.New()
	skips.Add("Scan.pdf")
	skips.Add("")

	if !skips.IsSkipped("Scan.pdf") {
		t.Error("a canceled source was indexed again")
	}
	if skips.IsSkipped("Other.pdf") || skips.IsSkipped("") {
		t.Error("a source nobody canceled was skipped")
	}
	skips.Clear([]string{"Scan.pdf"})
	if skips.IsSkipped("Scan.pdf") {
		t.Error("a reported change left the source canceled")
	}
}
