package answer_test

import (
	"context"
	"errors"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/contracts/acp"
	"github.com/jiva-studio/numen/plugins/agents-numen/backend/conversation"
	"github.com/jiva-studio/numen/plugins/agents-numen/backend/internal/adapter/transcriptfile"
	"github.com/jiva-studio/numen/plugins/agents-numen/backend/ports"
)

func TestVaultConversationWithoutDataFolderKeepsContextUntilDeletion(t *testing.T) {
	chat := &scriptedChat{replies: []conversation.Reply{textReply("one")}}
	_, now := newAnswerer(t, chat, &fakeTools{})
	store := transcriptfile.New(func() (string, error) { return "", errors.New("no folder granted") }, func(err error) { t.Error(err) })
	a := newAnswererOver(t, chat, &fakeTools{}, staticSettings{}, store, now)
	task := &acp.TaskRequest{VaultId: "v1", Conversation: "thread", Prompt: "question"}
	runTaskToEnd(t, a, task)
	runTaskToEnd(t, a, task)
	if turn := chat.turns[1]; len(turn.Messages) != 4 || turn.SessionID != chat.turns[0].SessionID {
		t.Fatalf("missing context: %+v", turn)
	}
	if err := a.Forget("v1", ""); err != nil {
		t.Fatal(err)
	}
	runTaskToEnd(t, a, task)
	if turn := chat.turns[2]; len(turn.Messages) != 2 || turn.SessionID == chat.turns[0].SessionID {
		t.Fatalf("reused deleted context: %+v", turn)
	}
	if err := a.Forget("v1", "thread"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := run(t, a, task); !errors.Is(err, conversation.ErrForgotten) {
		t.Fatalf("deleted conversation: %v", err)
	}
}

func TestDeletingOneConversationKeepsTheOthersAcrossRestarts(t *testing.T) {
	chat := &scriptedChat{replies: []conversation.Reply{textReply("one")}}
	transcripts := newTranscripts(t)
	_, now := newAnswerer(t, chat, &fakeTools{})
	a := newAnswererOver(t, chat, &fakeTools{}, staticSettings{}, transcripts, now)
	first := &acp.TaskRequest{VaultId: "v1", Conversation: "thread", Prompt: "first"}
	other := &acp.TaskRequest{VaultId: "v1", Conversation: "other", Prompt: "second"}
	anotherVault := &acp.TaskRequest{VaultId: "v2", Conversation: "thread", Prompt: "third"}
	legacy := &acp.TaskRequest{Conversation: "thread", Prompt: "legacy"}
	for _, task := range []*acp.TaskRequest{first, other, anotherVault, legacy} {
		runTaskToEnd(t, a, task)
	}
	for _, turn := range chat.turns[1:] {
		if len(turn.Messages) != 2 || turn.SessionID == chat.turns[0].SessionID {
			t.Fatalf("shared context: %+v", turn)
		}
	}
	if err := a.Forget("v1", "thread"); err != nil {
		t.Fatal(err)
	}
	restarted := newAnswererOver(t, chat, &fakeTools{}, staticSettings{}, transcripts, now)
	if _, _, err := run(t, restarted, first); !errors.Is(err, conversation.ErrForgotten) {
		t.Fatalf("deleted conversation: %v", err)
	}
	if err := restarted.Forget("v1", "thread"); err != nil {
		t.Fatal(err)
	}
	for _, task := range []*acp.TaskRequest{other, anotherVault, legacy} {
		runTaskToEnd(t, restarted, task)
		if turn := chat.turns[len(chat.turns)-1]; len(turn.Messages) != 4 {
			t.Fatalf("missing context for %q: %+v", task.GetConversation(), turn)
		}
	}
}

func TestLateAnswerCannotRestoreTheVault(t *testing.T) {
	chat := &scriptedChat{replies: []conversation.Reply{textReply("late")}, ignoreEmitErr: true}
	a, _ := newAnswerer(t, chat, &fakeTools{})
	task := &acp.TaskRequest{VaultId: "v1", Conversation: "thread", Prompt: "question"}
	runTaskToEnd(t, a, task)
	chat.onStream = func() {
		if err := a.Forget("v1", ""); err != nil {
			t.Fatal(err)
		}
	}
	frames, _, err := run(t, a, task)
	if !errors.Is(err, context.Canceled) || len(frames) != 0 {
		t.Fatalf("late answer: %v, %v", frames, err)
	}
	chat.onStream = nil
	runTaskToEnd(t, a, task)
	if turn := chat.turns[2]; len(turn.Messages) != 2 || turn.SessionID == chat.turns[0].SessionID {
		t.Fatalf("reused deleted context: %+v", turn)
	}
}

func TestLateAnswerCannotRestoreADeletedConversation(t *testing.T) {
	chat := &scriptedChat{replies: []conversation.Reply{textReply("late")}, ignoreEmitErr: true}
	transcripts := newTranscripts(t)
	_, now := newAnswerer(t, chat, &fakeTools{})
	a := newAnswererOver(t, chat, &fakeTools{}, staticSettings{}, transcripts, now)
	task := &acp.TaskRequest{VaultId: "v1", Conversation: "thread", Prompt: "question"}
	runTaskToEnd(t, a, task)
	chat.onStream = func() {
		if err := a.Forget("v1", "thread"); err != nil {
			t.Fatal(err)
		}
	}
	if frames, _, err := run(t, a, task); !errors.Is(err, context.Canceled) || len(frames) != 0 {
		t.Fatalf("late answer: %v, %v", frames, err)
	}
	key := conversation.TranscriptKey{VaultID: "v1", ChatID: "thread"}
	if _, err := transcripts.GetGeneration(key); !errors.Is(err, conversation.ErrForgotten) {
		t.Fatalf("missing marker: %v", err)
	}
	chat.onStream = nil
	restarted := newAnswererOver(t, chat, &fakeTools{}, staticSettings{}, transcripts, now)
	if _, _, err := run(t, restarted, task); !errors.Is(err, conversation.ErrForgotten) {
		t.Fatalf("restored conversation: %v", err)
	}
}

type failingDeletion struct {
	ports.Transcripts
	failure error
}

func (s *failingDeletion) Forget(key conversation.TranscriptKey) error {
	if s.failure != nil {
		return s.failure
	}
	return s.Transcripts.Forget(key)
}

func TestFailedDeletionBlocksOnlyTheAffectedConversationUntilRetry(t *testing.T) {
	chat := &scriptedChat{replies: []conversation.Reply{textReply("one")}}
	_, now := newAnswerer(t, chat, &fakeTools{})
	store := &failingDeletion{Transcripts: newTranscripts(t), failure: errors.New("disk unavailable")}
	a := newAnswererOver(t, chat, &fakeTools{}, staticSettings{}, store, now)
	task := &acp.TaskRequest{VaultId: "v1", Conversation: "thread", Prompt: "first"}
	runTaskToEnd(t, a, task)
	if err := a.Forget("v1", "thread"); !errors.Is(err, store.failure) {
		t.Fatalf("cleanup: %v", err)
	}
	if _, _, err := run(t, a, task); !errors.Is(err, conversation.ErrForgotten) {
		t.Fatalf("pending cleanup: %v", err)
	}
	runTaskToEnd(t, a, &acp.TaskRequest{VaultId: "v1", Conversation: "other", Prompt: "second"})
	store.failure = nil
	if err := a.Forget("v1", "thread"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := run(t, a, task); !errors.Is(err, conversation.ErrForgotten) {
		t.Fatalf("after retry: %v", err)
	}
}
