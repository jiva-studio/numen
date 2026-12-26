package archive_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/clock/clocktest"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/hosttest"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/domain/conversation"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/domain/retention"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/internal/adapter/records"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/ports"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/usecase/archive"
)

func rejectPersistence(context.Context, retention.Policy) error {
	return errors.New("unexpected policy write")
}

func TestDevicePreviewIncludesClosedVaultsAndRejectsAnOvertakenConfirmation(t *testing.T) {
	_, _, clock := createArchive()
	opened, closed := hosttest.New("writing"), hosttest.New("notes")
	opened.LinkBeside(closed)
	vaults := archive.NewVaults(func(id string) ports.Records {
		return records.New(opened.Store().With(domain.VaultID(id)))
	}, clock)
	for _, id := range []string{"writing", "notes"} {
		a := vaults.GetArchive(t.Context(), id)
		begin(t, a, createQuestion())
		finishQuestion(t, a, chatID)
	}
	clock.Advance(24 * time.Hour)
	preview, err := archive.GetDevicePreview(t.Context(), vaults, opened, getDayPolicy(t))
	if err != nil || preview.GetCount() != 2 {
		t.Fatalf("device preview: %+v, %v", preview, err)
	}
	if err := vaults.GetArchive(t.Context(), "notes").Rename(t.Context(), chatID, "New title"); err != nil {
		t.Fatal(err)
	}
	if err := archive.ApplyDevice(t.Context(), vaults, opened, preview, rejectPersistence); !errors.Is(err, conversation.ErrConflict) {
		t.Fatalf("changed revision: %v", err)
	}
	for _, id := range []string{"writing", "notes"} {
		if page := getPage(t, vaults.GetArchive(t.Context(), id), archive.Selection{ChatID: chatID}); len(page.Messages) != 2 {
			t.Fatalf("preview deleted %s: %+v", id, page)
		}
	}
}

func TestDeviceConfirmationPersistsBeforeRemovingExpiredChats(t *testing.T) {
	_, _, clock := createArchive()
	opened, closed := hosttest.New("writing"), hosttest.New("notes")
	opened.LinkBeside(closed)
	vaults := archive.NewVaults(func(id string) ports.Records {
		return records.New(opened.Store().With(domain.VaultID(id)))
	}, clock)
	t.Cleanup(func() {
		if err := vaults.Close(); err != nil {
			t.Error(err)
		}
	})
	if err := archive.SetRetention(t.Context(), vaults, opened, retention.Policy{}); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"writing", "notes"} {
		a := vaults.GetArchive(t.Context(), id)
		begin(t, a, createQuestion())
		finishQuestion(t, a, chatID)
	}
	clock.Advance(24 * time.Hour)
	preview, err := archive.GetDevicePreview(t.Context(), vaults, opened, getDayPolicy(t))
	if err != nil || preview.GetCount() != 2 {
		t.Fatalf("preview: %+v, %v", preview, err)
	}
	failure := errors.New("settings unavailable")
	persist := func(_ context.Context, policy retention.Policy) error {
		unit, count := policy.GetSetting()
		if unit != "days" || count != 1 {
			t.Fatalf("unexpected policy: %s %d", unit, count)
		}
		return failure
	}
	if err := archive.ApplyDevice(t.Context(), vaults, opened, preview, persist); !errors.Is(err, failure) {
		t.Fatalf("failed setting: %v", err)
	}
	failure = nil
	if err := archive.ApplyDevice(t.Context(), vaults, opened, preview, persist); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"writing", "notes"} {
		list, err := vaults.GetArchive(t.Context(), id).ListChats(t.Context(), archive.Query{})
		if err != nil || len(list.Chats) != 0 {
			t.Fatalf("remaining chats in %s: %+v, %v", id, list, err)
		}
	}
}

func TestDeviceConfirmationRejectsStalePreviewBeforePersisting(t *testing.T) {
	_, store, clock := createArchive()
	opened := hosttest.New("writing")
	vaults := archive.NewVaults(func(string) ports.Records { return records.New(store) }, clock)
	a := vaults.GetArchive(t.Context(), "writing")
	begin(t, a, createQuestion())
	finishQuestion(t, a, chatID)
	clock.Advance(24 * time.Hour)
	preview, err := archive.GetDevicePreview(t.Context(), vaults, opened, getDayPolicy(t))
	if err != nil {
		t.Fatal(err)
	}
	if err := a.Rename(t.Context(), chatID, "Updated"); err != nil {
		t.Fatal(err)
	}
	err = archive.ApplyDevice(t.Context(), vaults, opened, preview, func(context.Context, retention.Policy) error {
		t.Fatal("persisted a stale preview")
		return nil
	})
	if !errors.Is(err, conversation.ErrConflict) {
		t.Fatalf("stale confirmation: %v", err)
	}
	if page := getPage(t, a, archive.Selection{ChatID: chatID}); len(page.Messages) != 2 {
		t.Fatalf("stale confirmation deleted history: %+v", page)
	}
}

func TestStartupAndForegroundRespectTheConfirmedDevicePolicy(t *testing.T) {
	a, store, clock := createArchive()
	begin(t, a, createQuestion())
	finishQuestion(t, a, chatID)
	clock.Advance(24 * time.Hour)
	registry := hosttest.New("writing")
	vaults := archive.NewVaults(func(string) ports.Records { return records.New(store) }, clock)
	t.Cleanup(func() {
		if err := vaults.Close(); err != nil {
			t.Error(err)
		}
	})
	if err := archive.SetRetention(t.Context(), vaults, registry, getDayPolicy(t)); err != nil {
		t.Fatal(err)
	}
	if _, err := a.GetMessages(t.Context(), archive.Selection{ChatID: chatID}); !errors.Is(err, conversation.ErrMissing) {
		t.Fatalf("startup cleanup: %v", err)
	}
	if err := archive.SetRetention(t.Context(), vaults, registry, retention.Policy{}); !errors.Is(err, conversation.ErrConflict) {
		t.Fatalf("policy changed without confirmation: %v", err)
	}
	next := createQuestion()
	next.ChatID = otherID
	begin(t, vaults.GetArchive(t.Context(), "writing"), next)
	finishQuestion(t, vaults.GetArchive(t.Context(), "writing"), otherID)
	clock.Advance(24 * time.Hour)
	if err := archive.RefreshRetention(t.Context(), vaults, registry); err != nil {
		t.Fatal(err)
	}
	if _, err := vaults.GetArchive(t.Context(), "writing").GetMessages(t.Context(), archive.Selection{ChatID: otherID}); !errors.Is(err, conversation.ErrMissing) {
		t.Fatalf("foreground cleanup: %v", err)
	}
}

func TestFreshPreviewIgnoresRemovedVaults(t *testing.T) {
	_, _, clock := createArchive()
	opened, closed := hosttest.New("writing"), hosttest.New("notes")
	opened.LinkBeside(closed)
	vaults := archive.NewVaults(func(id string) ports.Records {
		return records.New(opened.Store().With(domain.VaultID(id)))
	}, clock)
	t.Cleanup(func() {
		if err := vaults.Close(); err != nil {
			t.Error(err)
		}
	})
	preview, err := archive.GetDevicePreview(t.Context(), vaults, opened, getDayPolicy(t))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := opened.RemoveVault(t.Context(), "notes"); err != nil {
		t.Fatal(err)
	}
	if err := archive.ApplyDevice(t.Context(), vaults, opened, preview, rejectPersistence); !errors.Is(err, conversation.ErrConflict) {
		t.Fatalf("outdated preview: %v", err)
	}
	fresh, err := archive.GetDevicePreview(t.Context(), vaults, opened, getDayPolicy(t))
	if err != nil {
		t.Fatal(err)
	}
	if err := archive.ApplyDevice(t.Context(), vaults, opened, fresh, keepPolicy); err != nil {
		t.Fatalf("fresh preview: %v", err)
	}
}

func TestDeviceConfirmationRejectsAVaultThatAppearsAfterThePreview(t *testing.T) {
	_, _, clock := createArchive()
	opened, closed := hosttest.New("writing"), hosttest.New("notes")
	vaults := archive.NewVaults(func(id string) ports.Records {
		return records.New(opened.Store().With(domain.VaultID(id)))
	}, clock)
	preview, err := archive.GetDevicePreview(t.Context(), vaults, opened, getDayPolicy(t))
	if err != nil {
		t.Fatal(err)
	}
	opened.LinkBeside(closed)
	if err := archive.ApplyDevice(t.Context(), vaults, opened, preview, rejectPersistence); !errors.Is(err, conversation.ErrConflict) {
		t.Fatalf("new vault: %v", err)
	}
}

func createVaultsBeside(t *testing.T, clock *clocktest.Fake) (*archive.Vaults, *hosttest.Vault, *hosttest.Vault) {
	t.Helper()
	opened, closed := hosttest.New("writing"), hosttest.New("notes")
	opened.LinkBeside(closed)
	vaults := archive.NewVaults(func(id string) ports.Records {
		return records.New(opened.Store().With(domain.VaultID(id)))
	}, clock)
	t.Cleanup(func() {
		if err := vaults.Close(); err != nil {
			t.Error(err)
		}
	})
	return vaults, opened, closed
}

func TestAPeriodIsAppliedWithoutAnUnavailableVault(t *testing.T) {
	_, _, clock := createArchive()
	vaults, opened, closed := createVaultsBeside(t, clock)
	for _, id := range []string{"writing", "notes"} {
		a := vaults.GetArchive(t.Context(), id)
		begin(t, a, createQuestion())
		finishQuestion(t, a, chatID)
	}
	absent := vaults.GetArchive(t.Context(), "notes")
	closed.SetMissing(true)
	clock.Advance(24 * time.Hour)
	preview, err := archive.GetDevicePreview(t.Context(), vaults, opened, getDayPolicy(t))
	if err != nil || preview.GetCount() != 1 {
		t.Fatalf("preview: %+v, %v", preview, err)
	}
	if err := archive.ApplyDevice(t.Context(), vaults, opened, preview, keepPolicy); err != nil {
		t.Fatalf("confirm: %v", err)
	}
	if err := archive.RefreshRetention(t.Context(), vaults, opened); err != nil {
		t.Fatalf("refresh: %v", err)
	}
	closed.SetMissing(false)
	if _, err := absent.GetMessages(t.Context(), archive.Selection{ChatID: chatID}); !errors.Is(err, conversation.ErrMissing) {
		t.Fatalf("returned vault: %v", err)
	}
}
