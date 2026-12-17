package embedding_test

import (
	"errors"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/jiva-studio/numen/plugins/connections-compute/backend/domain/embedding"
)

func TestTheRecipeNamesEverythingThatDecidesAVector(t *testing.T) {
	got := embedding.GetComputeModel().GetRecipe()

	if got != "compute|intfloat/multilingual-e5-large|1024|512|mean|e5-prefixes" {
		t.Errorf("recipe = %q", got)
	}
}

func TestPrepareTextsAddsThePrefixOfThePurpose(t *testing.T) {
	passages := embedding.PrepareTexts(embedding.PurposePassage, []string{"Tides follow the moon"})
	queries := embedding.PrepareTexts(embedding.PurposeQuery, []string{"why tides"})

	if passages[0] != "passage: Tides follow the moon" || queries[0] != "query: why tides" {
		t.Errorf("prepared %q and %q", passages[0], queries[0])
	}
}

func TestPrepareTextsTrimsALongTextAtACharacter(t *testing.T) {
	long := strings.Repeat("ж", embedding.MaxTextBytes)

	got := embedding.PrepareTexts(embedding.PurposePassage, []string{long})[0]

	if len(got) > embedding.MaxTextBytes || !utf8.ValidString(got) || !strings.HasPrefix(got, embedding.PassagePrefix+"жж") {
		t.Errorf("cut text has %d bytes, valid %v", len(got), utf8.ValidString(got))
	}
	if len(got) < embedding.MaxTextBytes-1 {
		t.Errorf("cut text has %d bytes, want it cut at the last whole character before %d", len(got), embedding.MaxTextBytes)
	}
}

func TestCheckVectorsRefusesAnotherModelACountAndAWidth(t *testing.T) {
	model := embedding.Model{Name: "tide-model", Dimensions: 2}
	good := [][]float32{{1, 0}, {0, 1}}

	if err := model.CheckVectors("tide-model", good, 2); err != nil {
		t.Errorf("good vectors gave %v", err)
	}
	if err := model.CheckVectors("other-model", good, 2); !errors.Is(err, embedding.ErrModelChanged) {
		t.Errorf("another model gave %v, want ErrModelChanged", err)
	}
	if err := model.CheckVectors("tide-model", good, 3); err == nil {
		t.Error("two vectors for three texts were accepted")
	}
	if err := model.CheckVectors("tide-model", [][]float32{{1, 0}, {1}}, 2); err == nil {
		t.Error("a vector of another width was accepted")
	}
}
