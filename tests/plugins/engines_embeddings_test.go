package plugins

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"
)

const (
	embeddingsPlugin     = "engines-embeddings"
	llmConnectionsPlugin = "connections-llm"
	embeddingModel       = "garden-embedding"
)

func TestNoteIsFoundByMeaningThroughAConnection(t *testing.T) {
	c := startCore(t, map[string]string{
		"Beds.md":  "Sow the beans in the raised beds once the soil is warm enough for them.\n",
		"Coast.md": "The tide comes in twice a day and covers the path along the lower rocks.\n",
	}, map[string]map[string]any{embeddingsPlugin: nil, llmConnectionsPlugin: nil})
	c.connectEmbeddings(t, startEmbeddingServer(t))
	c.waitForVectors(t, "2")

	var found struct {
		Results []struct {
			Path string `json:"path"`
		} `json:"results"`
	}
	question := map[string]any{"query": "When does the ocean rise?", "mode": "SEARCH_MODE_MEANING"}
	if err := c.call(t.Context(), "numen.v1.SearchService/SearchText", question, &found); err != nil {
		t.Fatal(err)
	}

	if len(found.Results) == 0 || found.Results[0].Path != "Coast.md" {
		t.Errorf("the search by meaning returned %+v, want Coast.md first", found.Results)
	}
}

// startEmbeddingServer starts a model that fails the test when it receives one of the known texts.
func startEmbeddingServer(t *testing.T, known ...string) string {
	t.Helper()
	seaVector := []float32{-0.5, -0.5, -0.5, -0.5, 0.5, 0.5, 0.5, 0.5}
	otherVector := []float32{0.5, 0.5, 0.5, 0.5, -0.5, -0.5, -0.5, -0.5}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request struct {
			Model string   `json:"model"`
			Input []string `json:"input"`
		}
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil || r.URL.Path != "/v1/embeddings" || request.Model != embeddingModel {
			t.Errorf("the server received %s for the model %q: %v", r.URL.Path, request.Model, err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		type embedding struct {
			Index     int       `json:"index"`
			Embedding []float32 `json:"embedding"`
		}
		data := make([]embedding, len(request.Input))
		for i, text := range request.Input {
			if slices.ContainsFunc(known, func(one string) bool { return strings.Contains(text, one) }) {
				t.Errorf("the server received %q, which has a vector", text)
			}
			data[i] = embedding{Index: i, Embedding: otherVector}
			if strings.Contains(text, "tide") || strings.Contains(text, "ocean") {
				data[i].Embedding = seaVector
			}
		}
		if err := json.NewEncoder(w).Encode(map[string]any{"data": data}); err != nil {
			t.Error(err)
		}
	}))
	t.Cleanup(server.Close)
	return server.URL + "/v1"
}

func (c *core) connectEmbeddings(t *testing.T, address string) {
	t.Helper()
	var created struct {
		Connection struct {
			ID string `json:"id"`
		} `json:"connection"`
		Error  string `json:"error"`
		Detail string `json:"detail"`
	}
	err := c.call(t.Context(), "numen.v1.ProviderConnectionService/CreateProviderConnection", map[string]any{
		"typeId": "md.numen.connections.llm/openai-compatible",
		"name":   "Garden server",
		"fields": map[string]any{"baseUrl": address},
	}, &created)
	if err != nil || created.Error != "" {
		t.Fatalf("create the connection: %v %s %s", err, created.Error, created.Detail)
	}
	rows, err := json.Marshal([]map[string]string{{"connection": created.Connection.ID, "model": embeddingModel}})
	if err != nil {
		t.Fatal(err)
	}
	const owner = "md.numen.engines.embeddings"
	settings := map[string]any{"settings": []map[string]any{
		{"keyPath": []string{owner, "connections"}, "value": string(rows)},
		{"keyPath": []string{owner, "source"}, "value": `"connection"`},
	}}
	if err := c.call(t.Context(), "numen.v1.SettingsService/WriteSettings", settings, &struct{}{}); err != nil {
		t.Fatal(err)
	}
}

func (c *core) waitForVectors(t *testing.T, count string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), startLimit)
	defer cancel()
	poll := time.NewTicker(pollInterval)
	defer poll.Stop()
	type indexStats struct {
		ChunkCount  string `json:"chunkCount"`
		VectorCount string `json:"vectorCount"`
		Error       string `json:"error"`
	}
	var last indexStats
	for {
		var stats indexStats
		err := c.call(ctx, "numen.v1.SearchService/GetIndexStats", struct{}{}, &stats)
		if err == nil && stats.VectorCount == count {
			return
		}
		if err == nil {
			last = stats
		}
		select {
		case <-ctx.Done():
			t.Fatalf("the index has no %s vectors in %s: %+v %v", count, startLimit, last, err)
		case <-poll.C:
		}
	}
}
