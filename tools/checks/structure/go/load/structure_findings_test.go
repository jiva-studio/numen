package load

import (
	"go/token"
	"slices"
	"testing"
)

func TestFindingsAreSortedWithoutRepeatsAndPrintedWithTheNameOfTheFile(t *testing.T) {
	fset := token.NewFileSet()
	file := fset.AddFile("dir/sample.go", fset.Base(), 100)
	file.SetLines([]int{0, 10, 20})
	sorted := SortFindings([]Finding{
		NewFinding(fset, file.Pos(12), "B"),
		NewFinding(fset, file.Pos(12), "A"),
		NewFinding(fset, file.Pos(2), "C"),
		NewFinding(fset, file.Pos(12), "A"),
	})
	want := []Finding{
		{Position: "dir/sample.go:1", Name: "C"},
		{Position: "dir/sample.go:2", Name: "A"},
		{Position: "dir/sample.go:2", Name: "B"},
	}
	if !slices.Equal(sorted, want) {
		t.Errorf("SortFindings() = %+v, want %+v", sorted, want)
	}

	lines := FormatFindings(sorted)
	if want := []string{"sample.go:1 C", "sample.go:2 A", "sample.go:2 B"}; !slices.Equal(lines, want) {
		t.Errorf("FormatFindings() = %v, want %v", lines, want)
	}
}
