package embed_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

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

func (s *sessions) GetToken(context.Context) (string, error) { return s.tokens[s.at], nil }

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

func (s *server) EmbedTexts(_ context.Context, token string, batch embedding.Batch) (embedding.Vectors, error) {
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

type ids struct{ next int }

func (i *ids) NewRequestID() string {
	i.next++
	return fmt.Sprintf("request-%d", i.next)
}

func newEmbed(tokens []string, remote *server) (*embed.Embed, *sessions) {
	held := &sessions{tokens: tokens}
	return embed.New(embed.Deps{Sessions: held, Server: remote, IDs: &ids{}}), held
}

func TestIndexTextsSendsThePassagesInBatchesOfBoundedSize(t *testing.T) {
	remote := &server{accepted: "session-1", model: embedding.GetComputeModel().Name}
	embeddings, _ := newEmbed([]string{"session-1"}, remote)
	texts := make([]string, embedding.MaxBatch+3)
	for i := range texts {
		texts[i] = fmt.Sprintf("Note %d on tides", i)
	}

	vectors, err := embeddings.IndexTexts(t.Context(), texts)

	if err != nil || len(vectors) != len(texts) {
		t.Fatalf("got %d vectors, %v, want %d", len(vectors), err, len(texts))
	}
	if len(remote.batches) != 2 || len(remote.batches[0].Texts) != embedding.MaxBatch || len(remote.batches[1].Texts) != 3 {
		t.Fatalf("batches %d, want one of %d texts and one of 3", len(remote.batches), embedding.MaxBatch)
	}
	if remote.batches[0].RequestID == remote.batches[1].RequestID {
		t.Error("two batches share a request id")
	}
	for _, batch := range remote.batches {
		if batch.Purpose != embedding.PurposePassage || !strings.HasPrefix(batch.Texts[0], embedding.PassagePrefix) {
			t.Errorf("batch %+v is not of passages", batch)
		}
	}
}

func TestEmbedQueriesSendsTheQueriesWithTheirPrefix(t *testing.T) {
	remote := &server{accepted: "session-1", model: embedding.GetComputeModel().Name}
	embeddings, _ := newEmbed([]string{"session-1"}, remote)

	if _, err := embeddings.EmbedQueries(t.Context(), []string{"spring tide"}); err != nil {
		t.Fatal(err)
	}

	if batch := remote.batches[0]; batch.Purpose != embedding.PurposeQuery || !slices.Equal(batch.Texts, []string{"query: spring tide"}) {
		t.Errorf("batch = %+v, want the query with its prefix", batch)
	}
}

func TestARefusedTokenIsRefreshedAndTheBatchSentAgainUnderTheSameRequestID(t *testing.T) {
	remote := &server{accepted: "session-2", model: embedding.GetComputeModel().Name}
	embeddings, held := newEmbed([]string{"session-1", "session-2"}, remote)

	vectors, err := embeddings.IndexTexts(t.Context(), []string{"Neap tide"})

	if err != nil || len(vectors) != 1 {
		t.Fatalf("got %d vectors, %v", len(vectors), err)
	}
	if !slices.Equal(held.refreshs, []string{"session-1"}) || !slices.Equal(remote.tokens, []string{"session-1", "session-2"}) {
		t.Errorf("refreshed %v and sent %v, want one refresh of session-1 and then session-2", held.refreshs, remote.tokens)
	}
	if remote.batches[0].RequestID != remote.batches[1].RequestID {
		t.Errorf("the retry has the request id %q, not %q", remote.batches[1].RequestID, remote.batches[0].RequestID)
	}
}

func TestATokenRefusedTwiceIsErrUnauthenticated(t *testing.T) {
	remote := &server{accepted: "session-9", model: embedding.GetComputeModel().Name}
	embeddings, _ := newEmbed([]string{"session-1", "session-2"}, remote)

	_, err := embeddings.IndexTexts(t.Context(), []string{"Neap tide"})

	if !errors.Is(err, session.ErrUnauthenticated) || len(remote.batches) != 2 {
		t.Errorf("err = %v after %d calls, want ErrUnauthenticated after two", err, len(remote.batches))
	}
}

func TestVectorsOfAnotherModelAreErrModelChanged(t *testing.T) {
	remote := &server{accepted: "session-1", model: "another-model"}
	embeddings, _ := newEmbed([]string{"session-1"}, remote)

	if _, err := embeddings.IndexTexts(t.Context(), []string{"Neap tide"}); !errors.Is(err, embedding.ErrModelChanged) {
		t.Errorf("err = %v, want ErrModelChanged", err)
	}
}
