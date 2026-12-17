package indexskips_test

import (
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/usecase/indexskips"
)

func TestCanceledTextIsSkippedUntilAReportedChange(t *testing.T) {
	canceled := indexskips.NewTextSkips()
	canceled.Add("Scan.pdf")
	canceled.Add("")

	if !canceled.IsSkipped("Scan.pdf") {
		t.Error("a canceled source was indexed again")
	}
	if canceled.IsSkipped("Other.pdf") || canceled.IsSkipped("") {
		t.Error("a source nobody canceled was skipped")
	}
	canceled.Clear([]string{"Scan.pdf"})
	if canceled.IsSkipped("Scan.pdf") {
		t.Error("a reported change left the source canceled")
	}
}
