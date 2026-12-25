package archive_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/clock/clocktest"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/hosttest"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/domain/conversation"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/domain/retention"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/internal/adapter/records"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/ports"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/usecase/archive"
)

func getDayPolicy(t *testing.T) retention.Policy {
	t.Helper()
	policy, err := retention.ReadPolicy("days", 1)
	if err != nil {
		t.Fatal(err)
	}
	return policy
}

func finishQuestion(t *testing.T, a *archive.Archive, id string) {
	t.Helper()
	if err := a.FinishTurn(t.Context(), archive.Output{ChatID: id, RunID: runID, Sequence: 1, Text: "First paragraph.", Status: conversation.Completed}); err != nil {
		t.Fatal(err)
	}
}

func createRetentionVault(t *testing.T, id string) (*archive.Vaults, *hosttest.Vault, *clocktest.Fake) {
	t.Helper()
	_, store, clock := createArchive()
	vaults := archive.NewVaults(func(string) ports.Records { return records.New(store) }, clock)
	t.Cleanup(func() {
		if err := vaults.Close(); err != nil {
			t.Error(err)
		}
	})
	return vaults, hosttest.New(id), clock
}

func keepPolicy(context.Context, retention.Policy) error {
	return nil
}

func TestRetentionPreviewPreservesChats(t *testing.T) {
	vaults, registry, clock := createRetentionVault(t, "writing")
	a := vaults.GetArchive(t.Context(), "writing")
	begin(t, a, createQuestion())
	finishQuestion(t, a, chatID)
	clock.Advance(24 * time.Hour)
	plan, err := archive.GetDevicePreview(t.Context(), vaults, registry, getDayPolicy(t))
	if err != nil || plan.GetCount() != 1 {
		t.Fatalf("preview: %+v, %v", plan, err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := archive.ApplyDevice(ctx, vaults, registry, plan, keepPolicy); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancel: %v", err)
	}
	if got := getPage(t, a, archive.Selection{ChatID: chatID}); len(got.Messages) != 2 {
		t.Fatalf("canceled preview: %+v", got)
	}
	if err := archive.ApplyDevice(t.Context(), vaults, registry, plan, keepPolicy); err != nil {
		t.Fatal(err)
	}
	if _, err := a.GetMessages(t.Context(), archive.Selection{ChatID: chatID, MessageID: answerID}); !errors.Is(err, conversation.ErrMissing) {
		t.Fatalf("old link: %v", err)
	}
}

func TestNewQuestionInvalidatesAnOldPreview(t *testing.T) {
	vaults, registry, clock := createRetentionVault(t, "writing")
	a := vaults.GetArchive(t.Context(), "writing")
	begin(t, a, createQuestion())
	finishQuestion(t, a, chatID)
	clock.Advance(24 * time.Hour)
	plan, err := archive.GetDevicePreview(t.Context(), vaults, registry, getDayPolicy(t))
	if err != nil || plan.GetCount() != 1 {
		t.Fatalf("preview: %+v, %v", plan, err)
	}
	begin(t, a, createContinuation())
	if err := archive.ApplyDevice(t.Context(), vaults, registry, plan, keepPolicy); !errors.Is(err, conversation.ErrConflict) {
		t.Fatalf("stale confirmation: %v", err)
	}
	if got := getPage(t, a, archive.Selection{ChatID: chatID}); len(got.Messages) != 4 {
		t.Fatalf("continued chat: %+v", got)
	}
}

func TestRetentionChecksTheVaultAndTheDeadlineAgain(t *testing.T) {
	vaults, registry, clock := createRetentionVault(t, "writing")
	a := vaults.GetArchive(t.Context(), "writing")
	begin(t, a, createQuestion())
	finishQuestion(t, a, chatID)
	plan, err := archive.GetDevicePreview(t.Context(), vaults, registry, getDayPolicy(t))
	if err != nil || plan.GetCount() != 0 {
		t.Fatalf("preview: %+v, %v", plan, err)
	}
	other, otherRegistry, _ := createRetentionVault(t, "elsewhere")
	if err := archive.ApplyDevice(t.Context(), other, otherRegistry, plan, keepPolicy); !errors.Is(err, conversation.ErrConflict) {
		t.Fatalf("wrong vault: %v", err)
	}
	clock.Advance(24 * time.Hour)
	if err := archive.ApplyDevice(t.Context(), vaults, registry, plan, keepPolicy); !errors.Is(err, conversation.ErrConflict) {
		t.Fatalf("newly expired chat: %v", err)
	}
}

func TestActiveReplyIsProtectedUntilFinished(t *testing.T) {
	_, store, clock := createArchive()
	a := archive.NewWithRetention("writing", records.New(store), clock, getDayPolicy(t))
	begin(t, a, createQuestion())
	clock.Advance(24 * time.Hour)
	if err := archive.CheckExpiry(t.Context(), a); err != nil {
		t.Fatal(err)
	}
	if err := a.FinishTurn(t.Context(), archive.Output{ChatID: chatID, RunID: runID, Sequence: 1, Status: conversation.Stopped}); err != nil {
		t.Fatal(err)
	}
	list, err := a.ListChats(t.Context(), archive.Query{})
	if err != nil || len(list.Chats) != 0 {
		t.Fatalf("after settlement: %+v, %v", list, err)
	}
}

func TestReadAfterRestartExpiresOnlyOldMessages(t *testing.T) {
	a, store, clock := createArchive()
	begin(t, a, createQuestion())
	finishQuestion(t, a, chatID)
	clock.Advance(23 * time.Hour)
	if err := a.Rename(t.Context(), chatID, "A new name"); err != nil {
		t.Fatal(err)
	}
	other := createQuestion()
	other.ChatID = otherID
	begin(t, a, other)
	finishQuestion(t, a, otherID)
	clock.Advance(time.Hour)
	restarted := archive.NewWithRetention("writing", records.New(store), clock, getDayPolicy(t))
	list, err := restarted.ListChats(t.Context(), archive.Query{})
	if err != nil || len(list.Chats) != 1 || list.Chats[0].ChatID != otherID {
		t.Fatalf("reopened history: %+v, %v", list, err)
	}
	if _, err := restarted.GetMessages(t.Context(), archive.Selection{ChatID: chatID}); !errors.Is(err, conversation.ErrMissing) {
		t.Fatalf("deleted history: %v", err)
	}
}

func TestAbandonedQuestionsExpireAfterRestart(t *testing.T) {
	a, store, clock := createArchive()
	begin(t, a, createQuestion())
	clock.Advance(24 * time.Hour)
	restarted := archive.NewWithRetention("writing", records.New(store), clock, getDayPolicy(t))
	if _, err := restarted.GetMessages(t.Context(), archive.Selection{ChatID: chatID}); !errors.Is(err, conversation.ErrMissing) {
		t.Fatalf("abandoned question: %v", err)
	}
}

func TestFailedExpiryCannotReturnOldMessagesAndRecoversAfterRestart(t *testing.T) {
	a, store, clock := createArchive()
	begin(t, a, createQuestion())
	finishQuestion(t, a, chatID)
	clock.Advance(24 * time.Hour)
	policy := getDayPolicy(t)
	failed := archive.NewWithRetention("writing", records.New(&failingCatalog{Store: store, writes: 0}), clock, policy)
	if page, err := failed.GetMessages(t.Context(), archive.Selection{ChatID: chatID}); err == nil || len(page.Messages) != 0 {
		t.Fatalf("interrupted expiry: %+v, %v", page, err)
	}
	restarted := archive.NewWithRetention("writing", records.New(store), clock, policy)
	if _, err := restarted.GetMessages(t.Context(), archive.Selection{ChatID: chatID}); !errors.Is(err, conversation.ErrMissing) {
		t.Fatalf("after recovery: %v", err)
	}
	if _, err := restarted.BeginTurn(t.Context(), createQuestion()); !errors.Is(err, conversation.ErrMissing) {
		t.Fatalf("old request: %v", err)
	}
}

type expiryClock struct {
	*clocktest.Fake
}

func (c expiryClock) StartTimer(delay time.Duration) <-chan time.Time {
	tick := c.Fake.StartTimer(delay)
	c.Advance(delay)
	return tick
}

func TestWatchChecksExpiryWhileTheVaultIsActive(t *testing.T) {
	a, store, clock := createArchive()
	begin(t, a, createQuestion())
	finishQuestion(t, a, chatID)
	list, err := a.ListChats(t.Context(), archive.Query{})
	if err != nil {
		t.Fatal(err)
	}
	clock.Advance(24*time.Hour - time.Minute)
	watched := archive.NewWithRetention("writing", records.New(store), expiryClock{clock}, getDayPolicy(t))
	revision, err := watched.Watch(t.Context(), list.Revision)
	if err != nil || revision != list.Revision+1 {
		t.Fatalf("expiry revision: %d, %v", revision, err)
	}
}

func TestExpiryDuringReadInvalidatesOnlyTheExpiredChat(t *testing.T) {
	a, store, clock := createArchive()
	begin(t, a, createQuestion())
	finishQuestion(t, a, chatID)
	clock.Advance(24 * time.Hour)
	other := createContinuation()
	other.ChatID, other.ParentID = otherID, ""
	begin(t, a, other)
	var invalidated []string
	storage := records.NewWithInvalidation(store, func(_ context.Context, id string) error {
		invalidated = append(invalidated, id)
		return nil
	})
	restarted := archive.NewWithRetention("writing", storage, clock, getDayPolicy(t))
	if _, err := restarted.GetMessages(t.Context(), archive.Selection{ChatID: chatID}); !errors.Is(err, conversation.ErrMissing) {
		t.Fatalf("expired chat: %v", err)
	}
	if page := getPage(t, restarted, archive.Selection{ChatID: otherID}); len(page.Messages) != 2 {
		t.Fatalf("other chat: %+v", page)
	}
	if len(invalidated) != 1 || invalidated[0] != chatID {
		t.Fatalf("invalidated: %v", invalidated)
	}
}
