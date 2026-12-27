package openaiapi

import (
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/connection"
	"github.com/jiva-studio/numen/plugins/connections-llm/backend/domain/servicetype"
)

func TestOpenRouterHasNoModelsForAnUnknownOperation(t *testing.T) {
	models, err := newGateway(t).ListModels(t.Context(), connection.Call{Type: servicetype.OpenRouter}, answerLimit, []string{"other"})
	if err != nil || models == nil || len(models) != 0 {
		t.Errorf("models = (%#v, %v), want an empty list that is not nil", models, err)
	}
}

func TestTheOutputOfAModelDecidesWhatItIsListedFor(t *testing.T) {
	if !canGenerateText(nil) || !canGenerateText([]string{}) || !canGenerateText([]string{"text"}) || canGenerateText([]string{"image"}) {
		t.Error("a model has to be listed for text when it names text or nothing")
	}
	if !canRerank([]string{"rerank"}) || canRerank([]string{"text"}) || canRerank(nil) {
		t.Error("a model has to be listed for reranking when it names rerank")
	}
}
