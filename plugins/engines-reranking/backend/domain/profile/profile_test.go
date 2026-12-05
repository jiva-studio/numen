package profile_test

import (
	"math"
	"testing"

	"github.com/jiva-studio/numen/plugins/engines-reranking/backend/domain/profile"
)

func TestValidateRefusesWhatCannotRun(t *testing.T) {
	good := profile.Profile{ID: "owner/lantern", Title: "Lantern", MaxTokens: 9, OnnxFile: "onnx/model.onnx"}
	if err := good.Validate(); err != nil {
		t.Fatalf("a profile that can run: %v", err)
	}

	for name, broken := range map[string]profile.Profile{
		"blank id":        {ID: "  ", MaxTokens: 512, OnnxFile: "onnx/model.onnx"},
		"8 tokens":        {ID: "owner/lantern", MaxTokens: 8, OnnxFile: "onnx/model.onnx"},
		"no tokens":       {ID: "owner/lantern", OnnxFile: "onnx/model.onnx"},
		"no model file":   {ID: "owner/lantern", MaxTokens: 512},
		"negative tokens": {ID: "owner/lantern", MaxTokens: -1, OnnxFile: "onnx/model.onnx"},
	} {
		if err := broken.Validate(); err == nil {
			t.Errorf("%s: Validate accepted %+v", name, broken)
		}
	}
}

func TestGetScoreIsTheSigmoidOfTheLogit(t *testing.T) {
	for logit, want := range map[float32]float64{0: 0.5, 2: 1 / (1 + math.Exp(-2)), -3: 1 / (1 + math.Exp(3)), 40: 1, -40: 0} {
		if got := profile.GetScore(logit); math.Abs(float64(got)-want) > 1e-6 {
			t.Errorf("GetScore(%v) = %v, want %v", logit, got, want)
		}
	}
}
