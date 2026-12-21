package service

import (
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/connection"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/contracts/llm"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/health"
)

func embedTide(t *testing.T, w world) error {
	t.Helper()
	_, err := llm.Embed(t.Context(), w.caller, &llm.EmbedRequest{Texts: []string{"passage: Low tide at noon"}}, connection.PriorityInteractive)
	return err
}

func listHealthTexts(w world) []string {
	items := w.health.List()
	texts := make([]string, len(items))
	for i, item := range items {
		texts[i] = item.Text
	}
	return texts
}

func TestAReachedSearchLimitIsAHealthItemUntilTheNextAnsweredEmbedding(t *testing.T) {
	w := newWorld(t, "session-1")
	w.stand.SetTokenLimit(0)

	if err := embedTide(t, w); err == nil {
		t.Fatal("an embedding over the limit was answered")
	}

	items := w.health.List()
	if len(items) != 1 || items[0].Key != "search-limit" || items[0].Severity != health.Error || items[0].Text != "Numen Compute search limit reached until 31 December 2026, 19:00" {
		t.Fatalf("items = %+v, want the search limit until the reset of the server", items)
	}

	w.stand.SetTokenLimit(100)
	if _, err := w.provider.Embed(t.Context(), newComputeCall(), &llm.EmbedRequest{Texts: nil}); err != nil {
		t.Fatal(err)
	}
	if texts := listHealthTexts(w); len(texts) != 1 {
		t.Fatalf("items after an embedding with no texts = %q, want the search limit still", texts)
	}

	if err := embedTide(t, w); err != nil {
		t.Fatal(err)
	}

	if texts := listHealthTexts(w); len(texts) != 0 {
		t.Errorf("items after an answered embedding = %q, want none", texts)
	}
}

func TestAReachedChatLimitStaysAfterAnAnsweredEmbedding(t *testing.T) {
	w := newWorld(t, "session-1")
	w.stand.SetTokenLimit(0)

	if _, err := chatWith(t, w, map[string]string{}, newChatRequest("Hello")); err == nil {
		t.Fatal("a chat over the limit was answered")
	}
	w.stand.SetTokenLimit(100)
	if err := embedTide(t, w); err != nil {
		t.Fatal(err)
	}

	if texts := listHealthTexts(w); len(texts) != 1 || texts[0] != "Numen Compute chat limit reached until 31 December 2026, 19:00" {
		t.Fatalf("items = %q, want the chat limit only", texts)
	}

	if _, err := chatWith(t, w, map[string]string{}, newChatRequest("Hello again")); err != nil {
		t.Fatal(err)
	}

	if texts := listHealthTexts(w); len(texts) != 0 {
		t.Errorf("items after an answered chat = %q, want none", texts)
	}
}

func TestAReachedTranscriptionLimitIsAHealthItemUntilTheNextAnsweredTranscription(t *testing.T) {
	w := newTranscription(t, "session-1")
	w.stand.SetTokenLimit(0)

	w.transcribe(t, lecture)
	w.waitUntilNoRun(t, lecture)

	items := w.health.List()
	if len(items) != 1 || items[0].Key != "transcription-limit" || items[0].Severity != health.Error || items[0].Text != "Numen Compute transcription limit reached until 31 December 2026, 19:00" {
		t.Fatalf("items = %+v, want the transcription limit until the reset of the server", items)
	}

	w.stand.SetTokenLimit(100)
	w.transcribe(t, lecture)
	w.waitUntilNoRun(t, lecture)

	if texts := listHealthTexts(w.world); len(texts) != 0 {
		t.Errorf("items after an answered transcription = %q, want none", texts)
	}
}
