package indexgeneration_test

import (
	"testing"

	"github.com/jiva-studio/numen/libs/shared/note/domain"

	"github.com/jiva-studio/numen/libs/core/kernel/usecase/indexgeneration"
)

func TestGetGenerationCountsTheChangesOfEachVaultUnderTheEpoch(t *testing.T) {
	generations := indexgeneration.New("e7")
	orchard, garden := domain.VaultID("orchard"), domain.VaultID("garden")

	if got := generations.GetGeneration(orchard); got != "e7.0" {
		t.Fatalf("generation before a change = %q, want e7.0", got)
	}
	generations.BumpGeneration(orchard)
	generations.BumpGeneration(orchard)

	if got := generations.GetGeneration(orchard); got != "e7.2" {
		t.Errorf("generation of orchard after two changes = %q, want e7.2", got)
	}
	if got := generations.GetGeneration(garden); got != "e7.0" {
		t.Errorf("generation of garden = %q, want e7.0", got)
	}
}
