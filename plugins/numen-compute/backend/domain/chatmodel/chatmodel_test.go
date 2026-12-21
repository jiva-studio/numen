package chatmodel_test

import (
	"slices"
	"testing"

	"github.com/jiva-studio/numen/plugins/numen-compute/backend/domain/chatmodel"
)

func TestARowThatNamesNoModelIsAnsweredWithTheDefault(t *testing.T) {
	if got := chatmodel.GetID(""); got != chatmodel.DefaultID {
		t.Errorf("GetID(\"\") = %q, want %q", got, chatmodel.DefaultID)
	}
	if got := chatmodel.GetID("example/heron-small"); got != "example/heron-small" {
		t.Errorf("GetID kept %q, want the model the row names", got)
	}
}

func TestTheDefaultModelIsOfferedFirstThenTheFreeOnesThenTheRestInTheirOrder(t *testing.T) {
	models := []chatmodel.Model{
		{ID: "example/heron-small"}, {ID: "example/wren-large", IsFree: true}, {ID: chatmodel.DefaultID, IsFree: true},
		{ID: "example/kite"}, {ID: "example/finch", IsFree: true},
	}

	got := chatmodel.SortModels(models)

	want := []chatmodel.Model{
		{ID: chatmodel.DefaultID, IsFree: true}, {ID: "example/wren-large", IsFree: true}, {ID: "example/finch", IsFree: true},
		{ID: "example/heron-small"}, {ID: "example/kite"},
	}
	if !slices.Equal(got, want) {
		t.Errorf("order = %v, want %v", got, want)
	}
	if models[0].ID != "example/heron-small" {
		t.Errorf("the list given was changed: %v", models)
	}
}

func TestAListWithoutTheDefaultOrFreeModelsKeepsItsOrder(t *testing.T) {
	models := []chatmodel.Model{{ID: "example/wren-large"}, {ID: "example/heron-small"}}
	if got := chatmodel.SortModels(models); !slices.Equal(got, models) {
		t.Errorf("order = %v, want %v", got, models)
	}
}

func TestTheBundledListIsTheDefaultModelNamedByItsID(t *testing.T) {
	want := []chatmodel.Model{{ID: chatmodel.DefaultID, Title: chatmodel.DefaultID, IsFree: true}}

	if got := chatmodel.ListBundled(); !slices.Equal(got, want) {
		t.Errorf("bundled = %v, want %v", got, want)
	}
}
