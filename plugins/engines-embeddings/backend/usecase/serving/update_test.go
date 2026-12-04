package serving

import "testing"

func TestTheModelIsReadWhileConfigureChangesIt(t *testing.T) {
	srv := newEmbeddingServer()
	isDone := make(chan struct{})
	go func() {
		defer close(isDone)
		for range 200 {
			srv.Update(map[string]string{"model": "bge-m3"})
		}
	}()

	for range 200 {
		if _, err := srv.GetModelInfo(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	<-isDone
}

// A dimension or a token limit the model answer cannot hold is not taken from the environment.
func TestAnOverrideAboveWhatTheAnswerContainsIsIgnored(t *testing.T) {
	want := getModelInfoOf(t, newEmbeddingServer())
	t.Setenv("NUMEN_EMBEDDING_DIMENSIONS", "4294967296")
	t.Setenv("NUMEN_EMBEDDING_MAX_TOKENS", "4294967296")

	got := getModelInfoOf(t, newEmbeddingServer())

	if got.Dimensions != want.Dimensions || got.MaxTokens != want.MaxTokens {
		t.Fatalf("dimensions %d and tokens %d, want %d and %d", got.Dimensions, got.MaxTokens, want.Dimensions, want.MaxTokens)
	}
}
