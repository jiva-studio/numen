package service

import (
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/connection"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/contracts/llm"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/fakecompute"
)

func newBackgroundCall() connection.Call {
	call := newComputeCall()
	call.Priority = connection.PriorityBackground
	return call
}

func TestABackgroundEmbeddingWithoutASessionSignsInNowhereAndCreatesNoIdentity(t *testing.T) {
	w := newWorld(t, "session-1")
	w.identity.RemoveIdentity()

	_, err := w.provider.Embed(t.Context(), newBackgroundCall(), &llm.EmbedRequest{Texts: []string{"passage: Neap tide"}})

	if _, isTryNext := connection.IsTryNext(err); !isTryNext {
		t.Errorf("the embedding answered %v, want the next connection tried as unavailable", err)
	}
	if w.signIn.CountSignIns() != 0 || w.identity.CreateCount() != 0 || len(w.stand.ListEmbedRequests()) != 0 {
		t.Errorf("the embedding signed in %d times, created %d identities and sent %d requests, want none",
			w.signIn.CountSignIns(), w.identity.CreateCount(), len(w.stand.ListEmbedRequests()))
	}
}

func TestABackgroundEmbeddingOfADeviceWithAnIdentitySignsInNowhere(t *testing.T) {
	w := newWorld(t, "session-1")

	_, err := w.provider.Embed(t.Context(), newBackgroundCall(), &llm.EmbedRequest{Texts: []string{"passage: Neap tide"}})

	if err == nil || w.signIn.CountSignIns() != 0 || len(w.stand.ListEmbedRequests()) != 0 {
		t.Errorf("err = %v after %d sign-ins and %d requests, want a refusal without either", err, w.signIn.CountSignIns(), len(w.stand.ListEmbedRequests()))
	}
}

func TestABackgroundEmbeddingUsesTheSessionASearchOpened(t *testing.T) {
	w := newWorld(t, "session-1")
	if _, err := w.provider.Embed(t.Context(), newComputeCall(), &llm.EmbedRequest{Texts: []string{"query: Neap tide"}}); err != nil {
		t.Fatal(err)
	}

	_, err := w.provider.Embed(t.Context(), newBackgroundCall(), &llm.EmbedRequest{Texts: []string{"passage: Neap tide"}})

	if err != nil || w.signIn.CountSignIns() != 1 || len(w.stand.ListEmbedRequests()) != 2 {
		t.Errorf("err = %v after %d sign-ins and %d requests, want an answer on the one session", err, w.signIn.CountSignIns(), len(w.stand.ListEmbedRequests()))
	}
}

func TestABackgroundChatWithoutASessionSignsInNowhere(t *testing.T) {
	w := newWorld(t, "session-1")
	w.stand.SetReplies(fakecompute.Reply{Text: "The heron nests by the reeds.", ToolCalls: nil})

	_, err := w.provider.Chat(t.Context(), newBackgroundCall(), newChatRequest("Where does the heron nest?"), func(*llm.ChatFrame) error { return nil })

	if err == nil || w.signIn.CountSignIns() != 0 || w.identity.CreateCount() != 0 {
		t.Errorf("err = %v after %d sign-ins and %d identities created, want a refusal without either", err, w.signIn.CountSignIns(), w.identity.CreateCount())
	}
}
