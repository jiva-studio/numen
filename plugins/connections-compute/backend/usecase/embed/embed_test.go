package embed_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/jiva-studio/numen/plugins/connections-compute/backend/domain/embedding"
	"github.com/jiva-studio/numen/plugins/connections-compute/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/connections-compute/backend/usecase/embed"
)

// sessions hands out the tokens in order: Refresh moves to the next one.
type sessions struct {
	tokens   []string
	at       int
	refreshs []string
}

func (s *sessions) GetAccess(context.Context) (session.Access, error) {
	return session.Access{Token: s.tokens[s.at], Addresses: session.Addresses{Server: "https://compute.example.org", SignInServer: "https://account.example.org"}}, nil
}

func (s *sessions) Refresh(_ context.Context, failed string) error {
	s.refreshs = append(s.refreshs, failed)
	s.at++
	return nil
}

// server answers a vector of the model for each text, and refuses every token but accepted.
type server struct {
	accepted string
	model    string
	batches  []embedding.Batch
	tokens   []string
}

func (s *server) EmbedTexts(_ context.Context, _, token string, batch embedding.Batch) (embedding.Vectors, error) {
	s.batches = append(s.batches, batch)
	s.tokens = append(s.tokens, token)
	if token != s.accepted {
		return embedding.Vectors{}, session.ErrUnauthenticated
	}
	vectors := make([][]float32, len(batch.Texts))
	for i := range vectors {
		vectors[i] = make([]float32, embedding.GetComputeModel().Dimensions)
	}
	return embedding.Vectors{Model: s.model, Vectors: vectors}, nil
}

func getNoon() time.Time { return time.Date(2026, time.December, 18, 12, 0, 0, 0, time.UTC) }

type fixedClock struct{ now time.Time }

func (c fixedClock) Now() time.Time { return c.now }

func newEmbed(tokens []string, remote *server) (*embed.Embed, *sessions) {
	held := &sessions{tokens: tokens}
	return embed.New(embed.Deps{Sessions: held, Server: remote, Clock: fixedClock{now: getNoon()}}), held
}

func TestEmbedTextsSendsTheTextsAsTheyAreWithTheModelOfTheServer(t *testing.T) {
	remote := &server{accepted: "session-1", model: embedding.GetComputeModel().Name}
	embeddings, _ := newEmbed([]string{"session-1"}, remote)
	texts := []string{"passage: Spring tide", "passage: Neap tide"}

	vectors, err := embeddings.EmbedTexts(t.Context(), texts)

	if err != nil || len(vectors) != 2 {
		t.Fatalf("got %d vectors, %v", len(vectors), err)
	}
	if len(remote.batches) != 1 || remote.batches[0].Model != embedding.GetComputeModel().Name || !slices.Equal(remote.batches[0].Texts, texts) {
		t.Errorf("the server got %+v, want one call with the texts as they are", remote.batches)
	}
}

func TestEmbedTextsOfNoTextCallsNoServer(t *testing.T) {
	remote := &server{accepted: "session-1", model: embedding.GetComputeModel().Name}
	embeddings, _ := newEmbed([]string{"session-1"}, remote)

	vectors, err := embeddings.EmbedTexts(t.Context(), nil)

	if err != nil || len(vectors) != 0 || len(remote.batches) != 0 {
		t.Errorf("got %d vectors, %v after %d calls, want none", len(vectors), err, len(remote.batches))
	}
}

func TestARefusedTokenIsRefreshedAndTheTextsSentAgain(t *testing.T) {
	remote := &server{accepted: "session-2", model: embedding.GetComputeModel().Name}
	embeddings, held := newEmbed([]string{"session-1", "session-2"}, remote)

	vectors, err := embeddings.EmbedTexts(t.Context(), []string{"Neap tide"})

	if err != nil || len(vectors) != 1 {
		t.Fatalf("got %d vectors, %v", len(vectors), err)
	}
	if !slices.Equal(held.refreshs, []string{"session-1"}) || !slices.Equal(remote.tokens, []string{"session-1", "session-2"}) {
		t.Errorf("refreshed %v and sent %v, want one refresh of session-1 and then session-2", held.refreshs, remote.tokens)
	}
}

func TestATokenRefusedTwiceIsErrUnauthenticated(t *testing.T) {
	remote := &server{accepted: "session-9", model: embedding.GetComputeModel().Name}
	embeddings, _ := newEmbed([]string{"session-1", "session-2"}, remote)

	_, err := embeddings.EmbedTexts(t.Context(), []string{"Neap tide"})

	if !errors.Is(err, session.ErrUnauthenticated) || len(remote.batches) != 2 {
		t.Errorf("err = %v after %d calls, want ErrUnauthenticated after two", err, len(remote.batches))
	}
}

func TestVectorsOfAnotherModelAreErrModelChanged(t *testing.T) {
	remote := &server{accepted: "session-1", model: "another-model"}
	embeddings, _ := newEmbed([]string{"session-1"}, remote)

	if _, err := embeddings.EmbedTexts(t.Context(), []string{"Neap tide"}); !errors.Is(err, embedding.ErrModelChanged) {
		t.Errorf("err = %v, want ErrModelChanged", err)
	}
}

func TestGetWaitUntilCountsFromTheClockAndNeverBelowZero(t *testing.T) {
	embeddings, _ := newEmbed([]string{"session-1"}, &server{})

	if got := embeddings.GetWaitUntil(getNoon().Add(36 * time.Hour)); got != 36*time.Hour {
		t.Errorf("wait = %v, want 36h", got)
	}
	if got := embeddings.GetWaitUntil(getNoon().Add(-time.Minute)); got != 0 {
		t.Errorf("wait for a time passed = %v, want 0", got)
	}
}
