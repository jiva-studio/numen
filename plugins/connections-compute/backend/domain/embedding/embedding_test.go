package embedding_test

import (
	"errors"
	"testing"

	"github.com/jiva-studio/numen/plugins/connections-compute/backend/domain/embedding"
)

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
