package transfer_test

import (
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/transfer"
)

func getPaths(batches [][]transfer.File) [][]string {
	paths := make([][]string, 0, len(batches))
	for _, batch := range batches {
		var one []string
		for _, file := range batch {
			one = append(one, file.Path)
		}
		paths = append(paths, one)
	}
	return paths
}

func TestSplitBatches_FillsBatchesUpToTheSizeAndSendsABigFileAlone(t *testing.T) {
	t.Parallel()
	big := &domain.FileStat{Size: 100 << 20}
	files := []transfer.File{
		{Path: "Shopping list.md"}, {Path: "Recipes.md"}, {Path: "Journal.md"},
		{Path: "Lecture.mp4", Stat: big},
		{Path: "Todo.md"},
		{Path: "Holiday.mov", Stat: big}, {Path: "Concert.mov", Stat: big},
	}

	got := getPaths(transfer.SplitBatches(files, 2))

	want := [][]string{
		{"Shopping list.md", "Recipes.md"}, {"Journal.md"}, {"Lecture.mp4"}, {"Todo.md"}, {"Holiday.mov"}, {"Concert.mov"},
	}
	if !slices.EqualFunc(got, want, slices.Equal) {
		t.Errorf("batches = %v, want %v", got, want)
	}
}

func TestSplitBatches_MakesNoBatchOfNoFiles(t *testing.T) {
	t.Parallel()
	if got := transfer.SplitBatches(nil, 100); len(got) != 0 {
		t.Errorf("batches = %v, want none", got)
	}
}

func TestIsBig_IsOneFileReadInRanges(t *testing.T) {
	t.Parallel()
	big := transfer.File{Path: "Lecture.mp4", Stat: &domain.FileStat{Size: 100 << 20}}
	if !transfer.IsBig([]transfer.File{big}) {
		t.Error("a batch of one file read in ranges is not big")
	}
	if transfer.IsBig([]transfer.File{{Path: "Shopping list.md"}}) {
		t.Error("a batch of one file with its content is big")
	}
}
