package archive_test

import (
	"errors"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/clock/clocktest"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/domain/conversation"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/domain/retention"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/internal/adapter/records"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/internal/testsupport"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/ports"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/usecase/archive"
)

const (
	previewToken  = "preview"
	retentionFile = "chat-retention.json"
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

func openWithDayPolicy(t *testing.T, store ports.Records, clock ports.Clock) *archive.Archive {
	t.Helper()
	if err := store.SavePolicy(t.Context(), getDayPolicy(t)); err != nil {
		t.Fatal(err)
	}
	return archive.New(vaultID, store, clock)
}

func setPeriod(t *testing.T, a *archive.Archive, unit string, count int) {
	t.Helper()
	policy, err := retention.ReadPolicy(unit, count)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := archive.GetRetentionPreview(t.Context(), a, policy, previewToken); err != nil {
		t.Fatal(err)
	}
	if err := archive.ConfirmRetention(t.Context(), a, previewToken); err != nil {
		t.Fatal(err)
	}
}

// passMinutes checks the expiry at the start of each of three minutes, as a short run of the plugin does.
func passMinutes(t *testing.T, a *archive.Archive, clock *clocktest.Fake) {
	t.Helper()
	for range 3 {
		if err := archive.CheckExpiry(t.Context(), a); err != nil {
			t.Fatal(err)
		}
		clock.Advance(time.Minute)
	}
}

// passWait finds the expired chats and deletes them after their day.
func passWait(t *testing.T, a *archive.Archive, clock *clocktest.Fake) {
	t.Helper()
	passMinutes(t, a, clock)
	clock.Advance(24 * time.Hour)
	passMinutes(t, a, clock)
}

func createExpiredChat(t *testing.T) (*archive.Archive, *testsupport.Folder, *clocktest.Fake) {
	t.Helper()
	a, store, clock := createArchive()
	begin(t, a, createQuestion())
	finishQuestion(t, a, chatID)
	clock.Advance(24 * time.Hour)
	return a, store, clock
}

func TestRetentionPreviewPreservesChats(t *testing.T) {
	a, _, _ := createExpiredChat(t)
	count, err := archive.GetRetentionPreview(t.Context(), a, getDayPolicy(t), previewToken)
	if err != nil || count != 1 {
		t.Fatalf("preview: %d, %v", count, err)
	}
	if got := getPage(t, a, archive.Selection{ChatID: chatID}); len(got.Messages) != 2 {
		t.Fatalf("after the preview: %+v", got)
	}
	if err := archive.ConfirmRetention(t.Context(), a, previewToken); err != nil {
		t.Fatal(err)
	}
	if _, err := a.GetMessages(t.Context(), archive.Selection{ChatID: chatID, MessageID: answerID}); !errors.Is(err, conversation.ErrMissing) {
		t.Fatalf("old link: %v", err)
	}
	if err := archive.ConfirmRetention(t.Context(), a, previewToken); !errors.Is(err, conversation.ErrConflict) {
		t.Fatalf("a used token: %v", err)
	}
}

func TestAPeriodThatIsNotSavedDeletesNothing(t *testing.T) {
	a, store, _ := createExpiredChat(t)
	if _, err := archive.GetRetentionPreview(t.Context(), a, getDayPolicy(t), previewToken); err != nil {
		t.Fatal(err)
	}
	failure := errors.New("disk full")
	store.SetError(retentionFile, failure)
	if err := archive.ConfirmRetention(t.Context(), a, previewToken); !errors.Is(err, failure) {
		t.Fatalf("confirm: %v", err)
	}
	store.SetError(retentionFile, nil)
	if got := getPage(t, a, archive.Selection{ChatID: chatID}); len(got.Messages) != 2 {
		t.Fatalf("chat: %+v", got)
	}
}

func TestAChangeAfterThePreviewIsRejected(t *testing.T) {
	changes := map[string]func(*testing.T, *archive.Archive, ports.Records, *clocktest.Fake){
		"a new name": func(t *testing.T, a *archive.Archive, _ ports.Records, _ *clocktest.Fake) {
			t.Helper()
			if err := a.Rename(t.Context(), chatID, "Atlas"); err != nil {
				t.Fatal(err)
			}
		},
		"a new question": func(t *testing.T, a *archive.Archive, _ ports.Records, _ *clocktest.Fake) {
			t.Helper()
			begin(t, a, createContinuation())
		},
		"a chat that expires": func(_ *testing.T, _ *archive.Archive, _ ports.Records, clock *clocktest.Fake) {
			clock.Advance(24 * time.Hour)
		},
		"a period of another device": func(t *testing.T, _ *archive.Archive, store ports.Records, _ *clocktest.Fake) {
			t.Helper()
			policy, err := retention.ReadPolicy("months", 6)
			if err != nil {
				t.Fatal(err)
			}
			if err := store.SavePolicy(t.Context(), policy); err != nil {
				t.Fatal(err)
			}
		},
	}
	for name, change := range changes {
		t.Run(name, func(t *testing.T) {
			a, folder, clock := createArchive()
			begin(t, a, createQuestion())
			finishQuestion(t, a, chatID)
			if _, err := archive.GetRetentionPreview(t.Context(), a, getDayPolicy(t), previewToken); err != nil {
				t.Fatal(err)
			}
			change(t, a, records.New(folder), clock)
			if err := archive.ConfirmRetention(t.Context(), a, previewToken); !errors.Is(err, conversation.ErrConflict) {
				t.Fatalf("confirm: %v", err)
			}
			if got := getPage(t, a, archive.Selection{ChatID: chatID}); len(got.Messages) < 2 {
				t.Fatalf("chat: %+v", got)
			}
		})
	}
}

func TestADamagedSettingDeletesNothing(t *testing.T) {
	for _, content := range []string{`{}`, `{"unit":"days"}`, `{"unit":"days","count":0}`, `{"unit":"weeks","count":1}`, `{"unit":"months","count":`} {
		t.Run(content, func(t *testing.T) {
			a, store, clock := createExpiredChat(t)
			clock.Advance(24 * 365 * time.Hour)
			if err := store.Write(t.Context(), retentionFile, []byte(content)); err != nil {
				t.Fatal(err)
			}
			if err := archive.CheckExpiry(t.Context(), a); err != nil {
				t.Fatal(err)
			}
			if got := getPage(t, a, archive.Selection{ChatID: chatID}); len(got.Messages) != 2 {
				t.Fatalf("chat: %+v", got)
			}
			if policy, err := archive.GetRetention(t.Context(), a); err != nil || policy != (retention.Policy{}) {
				t.Fatalf("setting: %+v, %v", policy, err)
			}
			setPeriod(t, a, "months", 6)
			if list, err := a.ListChats(t.Context(), archive.Query{}); err != nil || len(list.Chats) != 0 {
				t.Fatalf("after a new period: %+v, %v", list, err)
			}
		})
	}
}

func TestAnUnreadableSettingDeletesNothing(t *testing.T) {
	a, store, clock := createExpiredChat(t)
	restarted := openWithDayPolicy(t, records.New(store), clock)
	failure := errors.New("input/output error")
	store.SetError(retentionFile, failure)
	if err := archive.CheckExpiry(t.Context(), restarted); !errors.Is(err, failure) {
		t.Fatalf("expiry: %v", err)
	}
	store.SetError(retentionFile, nil)
	if err := store.Delete(t.Context(), retentionFile); err != nil {
		t.Fatal(err)
	}
	if got := getPage(t, a, archive.Selection{ChatID: chatID}); len(got.Messages) != 2 {
		t.Fatalf("chat: %+v", got)
	}
}

func TestEachVaultExpiresByItsOwnPeriod(t *testing.T) {
	_, _, clock := createArchive()
	folders := map[string]*testsupport.Folder{"writing": testsupport.NewFolder(), "notes": testsupport.NewFolder(), "garden": testsupport.NewFolder()}
	for id, folder := range folders {
		a := archive.New(id, records.New(folder), clock)
		begin(t, a, createQuestion())
		finishQuestion(t, a, chatID)
	}
	setPeriod(t, archive.New("writing", records.New(folders["writing"]), clock), "days", 1)
	setPeriod(t, archive.New("notes", records.New(folders["notes"]), clock), "months", 6)
	clock.Advance(24 * time.Hour)
	vaults := archive.NewVaults(func(id string) ports.Records { return records.New(folders[id]) }, clock)
	t.Cleanup(func() {
		if err := vaults.Close(); err != nil {
			t.Error(err)
		}
	})

	for _, pause := range []time.Duration{0, 24 * time.Hour, time.Minute, time.Minute} {
		clock.Advance(pause)
		if err := archive.RefreshRetention(t.Context(), vaults, testsupport.NewVaultList("writing", "notes", "garden")); err != nil {
			t.Fatal(err)
		}
	}

	for id, want := range map[string]int{"writing": 0, "notes": 1, "garden": 1} {
		list, err := vaults.GetArchive(t.Context(), id).ListChats(t.Context(), archive.Query{})
		if err != nil || len(list.Chats) != want {
			t.Errorf("chats of %s: %+v, %v, want %d", id, list.Chats, err, want)
		}
	}
}

func TestRefreshPassesOverAMissingAndAFailingVault(t *testing.T) {
	a, store, clock := createExpiredChat(t)
	openWithDayPolicy(t, records.New(store), clock)
	failure := errors.New("input/output error")
	failing := testsupport.NewFolder()
	failing.SetError(retentionFile, failure)
	vaults := archive.NewVaults(func(id string) ports.Records {
		switch id {
		case "absent":
			t.Error("the missing vault was opened")
		case "failing":
			return records.New(failing)
		}
		return records.New(store)
	}, clock)
	t.Cleanup(func() {
		if err := vaults.Close(); err != nil {
			t.Error(err)
		}
	})
	listed := testsupport.NewVaultList("absent", "failing", vaultID)
	listed[0].IsMissing = true
	for _, pause := range []time.Duration{0, 24 * time.Hour, time.Minute, time.Minute} {
		clock.Advance(pause)
		if err := archive.RefreshRetention(t.Context(), vaults, listed); !errors.Is(err, failure) {
			t.Fatalf("refresh: %v", err)
		}
	}
	if _, err := a.GetMessages(t.Context(), archive.Selection{ChatID: chatID}); err == nil {
		t.Fatal("the expired chat stayed")
	}
}

func TestActiveReplyIsProtectedUntilFinished(t *testing.T) {
	_, store, clock := createArchive()
	a := openWithDayPolicy(t, records.New(store), clock)
	begin(t, a, createQuestion())
	clock.Advance(24 * time.Hour)
	if err := archive.CheckExpiry(t.Context(), a); err != nil {
		t.Fatal(err)
	}
	if err := a.FinishTurn(t.Context(), archive.Output{ChatID: chatID, RunID: runID, Sequence: 1, Status: conversation.Stopped}); err != nil {
		t.Fatal(err)
	}
	passWait(t, a, clock)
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
	restarted := openWithDayPolicy(t, records.New(store), clock)
	passWait(t, restarted, clock)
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
	restarted := openWithDayPolicy(t, records.New(store), clock)
	passWait(t, restarted, clock)
	if _, err := restarted.GetMessages(t.Context(), archive.Selection{ChatID: chatID}); !errors.Is(err, conversation.ErrMissing) {
		t.Fatalf("abandoned question: %v", err)
	}
}

func TestFailedExpiryCannotReturnOldMessagesAndRecoversAfterRestart(t *testing.T) {
	a, store, clock := createArchive()
	begin(t, a, createQuestion())
	finishQuestion(t, a, chatID)
	clock.Advance(24 * time.Hour)
	// The writes are the start of the wait, its next day, the start of the deletion and its end.
	failed := openWithDayPolicy(t, records.New(&failingCatalog{Folder: store, left: 4}), clock)
	for _, pause := range []time.Duration{0, 24 * time.Hour, time.Minute} {
		clock.Advance(pause)
		if err := archive.CheckExpiry(t.Context(), failed); err != nil {
			t.Fatal(err)
		}
	}
	clock.Advance(time.Minute)
	if page, err := failed.GetMessages(t.Context(), archive.Selection{ChatID: chatID}); err == nil || len(page.Messages) != 0 {
		t.Fatalf("interrupted expiry: %+v, %v", page, err)
	}
	restarted := openWithDayPolicy(t, records.New(store), clock)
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
	watched := openWithDayPolicy(t, records.New(store), expiryClock{clock})
	revision, err := watched.Watch(t.Context(), list.Revision)
	if err != nil || revision != list.Revision+1 {
		t.Fatalf("expiry revision: %d, %v", revision, err)
	}
}
