package model

import (
	"testing"
)

func TestProfileValidationRejectsTheOldPooling(t *testing.T) {
	p := Profile{ID: "owner/h", Dimensions: 8, MaxTokens: 8, Pooling: "head", OnnxFile: "m.onnx"}
	if err := p.Validate(); err == nil {
		t.Error("Validate accepted the pooling head")
	}
}

func TestModelIdentityRejectsTheOldPooling(t *testing.T) {
	if err := CheckIdentity(ModelInfo{Dimensions: 1024, MaxTokens: 512, Pooling: "head"}, "repo"); err == nil {
		t.Error("CheckIdentity accepted the pooling head")
	}
}
