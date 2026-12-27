package source_test

import (
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/source"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

func TestCandidatesWithoutPluginSourcesKeepTheFirstRows(t *testing.T) {
	candidates := source.NewCandidates[string](2, []domain.SourceKind{domain.KindNote, domain.KindFile})
	if got := candidates.GetRowLimit(); got != 2 {
		t.Errorf("GetRowLimit = %d, want 2", got)
	}

	var canContinue []bool
	for _, path := range []string{"a.md", "a.md", "b.md"} {
		canContinue = append(canContinue, candidates.Add(path, path))
	}

	if want := []bool{true, false, false}; !slices.Equal(canContinue, want) {
		t.Errorf("Add = %v, want %v", canContinue, want)
	}
	if want := []string{"a.md", "a.md"}; !slices.Equal(candidates.GetItems(), want) {
		t.Errorf("items = %v, want %v", candidates.GetItems(), want)
	}
}

func TestACandidateOfANewGroupTakesTheLastSlotOfARepeatedGroup(t *testing.T) {
	const (
		first  = "/plugin/org.example.chat/messages/monday/1"
		second = "/plugin/org.example.chat/messages/monday/2"
		third  = "/plugin/org.example.chat/messages/monday/3"
		other  = "/plugin/org.example.chat/messages/tuesday/1"
	)
	candidates := source.NewCandidates[string](3, []domain.SourceKind{domain.KindNote, domain.KindPlugin})
	if got := candidates.GetRowLimit(); got != -1 {
		t.Errorf("GetRowLimit = %d, want no limit", got)
	}

	var canContinue []bool
	for _, path := range []string{first, second, third, other, third, "a.md", "b.md"} {
		canContinue = append(canContinue, candidates.Add(path, path))
	}

	if want := []bool{true, true, true, true, true, false, false}; !slices.Equal(canContinue, want) {
		t.Errorf("Add = %v, want %v", canContinue, want)
	}
	if want := []string{first, other, "a.md"}; !slices.Equal(candidates.GetItems(), want) {
		t.Errorf("items = %v, want %v", candidates.GetItems(), want)
	}
}

func TestOneCandidateIsTheFirstRow(t *testing.T) {
	candidates := source.NewCandidates[string](1, []domain.SourceKind{domain.KindPlugin})
	if got := candidates.GetRowLimit(); got != 1 {
		t.Errorf("GetRowLimit = %d, want 1", got)
	}
}
