package plugins

import (
	"context"
	"slices"
	"testing"
	"time"
)

const rerankingPlugin = "engines-reranking"

func TestLocalRerankerListsItsModels(t *testing.T) {
	c := startCore(t, nil, map[string]map[string]any{rerankingPlugin: nil})
	reranker := c.waitForLocalReranker(t)

	var models struct {
		Options []struct {
			Value string `json:"value"`
		} `json:"options"`
	}
	question := map[string]any{"connectionId": reranker, "field": "model", "operations": []string{"llm.rerank"}}
	if err := c.call(t.Context(), "numen.v1.ProviderConnectionService/ListRowOptions", question, &models); err != nil {
		t.Fatal(err)
	}

	var ids []string
	for _, one := range models.Options {
		ids = append(ids, one.Value)
	}
	if want := []string{"onnx-community/bge-reranker-v2-m3-ONNX", "onnx-community/gte-multilingual-reranker-base"}; !slices.Equal(ids, want) {
		t.Errorf("the models are %q, want %q", ids, want)
	}
}

func (c *core) waitForLocalReranker(t *testing.T) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), startLimit)
	defer cancel()
	poll := time.NewTicker(pollInterval)
	defer poll.Stop()
	for {
		var list struct {
			Connections []struct {
				ID         string `json:"id"`
				TypeID     string `json:"typeId"`
				IsDetected bool   `json:"isDetected"`
			} `json:"connections"`
		}
		err := c.call(ctx, "numen.v1.ProviderConnectionService/ListProviderConnections", struct{}{}, &list)
		for _, one := range list.Connections {
			if one.IsDetected && one.TypeID == "md.numen.engines.reranking/local-reranker" {
				return one.ID
			}
		}
		select {
		case <-ctx.Done():
			t.Fatalf("the core did not detect the local reranker in %s: %v", startLimit, err)
		case <-poll.C:
		}
	}
}

func TestQueryNamesTheLocalRerankerWithoutItsModelFiles(t *testing.T) {
	c, a := startAgent(t, vaultToolsPlugin, map[string]string{"Beds.md": "Rows of beans.\n"}, rerankingPlugin)
	c.waitForLocalReranker(t)

	var answer struct {
		IsRunning bool `json:"isRunning"`
		Errors    []struct {
			Message string `json:"message"`
		} `json:"errors"`
	}
	a.callTool(t, "library_query", arguments{"query": `words("beans").rerank()`}, &answer)

	want := "no reranking service answered: Local reranker: unavailable"
	if answer.IsRunning || len(answer.Errors) != 1 || answer.Errors[0].Message != want {
		t.Errorf("library_query returned %+v, want the error %q", answer, want)
	}
}
