package archive_test

import (
	"context"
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

func rejectPersistence(context.Context, retention.Policy) error {
	return errors.New("unexpected policy write")
}

func TestDevicePreviewIncludesClosedVaultsAndRejectsAnOvertakenConfirmation(t *testing.T) {
	_, _, clock := createArchive()
	vaults, listed := createVaultsWithFolders(t, clock), testsupport.NewVaultList("writing", "notes")
	for _, id := range []string{"writing", "notes"} {
		a := vaults.GetArchive(t.Context(), id)
		begin(t, a, createQuestion())
		finishQuestion(t, a, chatID)
	}
	clock.Advance(24 * time.Hour)
	preview, err := archive.GetDevicePreview(t.Context(), vaults, listed, getDayPolicy(t))
	if err != nil || preview.GetCount() != 2 {
		t.Fatalf("device preview: %+v, %v", preview, err)
	}
	if err := vaults.GetArchive(t.Context(), "notes").Rename(t.Context(), chatID, "New title"); err != nil {
		t.Fatal(err)
	}
	if err := archive.ApplyDevice(t.Context(), vaults, listed, preview, rejectPersistence); !errors.Is(err, conversation.ErrConflict) {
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
	vaults, listed := createVaultsWithFolders(t, clock), testsupport.NewVaultList("writing", "notes")
	if err := archive.SetRetention(t.Context(), vaults, listed, retention.Policy{}); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"writing", "notes"} {
		a := vaults.GetArchive(t.Context(), id)
		begin(t, a, createQuestion())
		finishQuestion(t, a, chatID)
	}
	clock.Advance(24 * time.Hour)
	preview, err := archive.GetDevicePreview(t.Context(), vaults, listed, getDayPolicy(t))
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
	if err := archive.ApplyDevice(t.Context(), vaults, listed, preview, persist); !errors.Is(err, failure) {
		t.Fatalf("failed setting: %v", err)
	}
	failure = nil
	if err := archive.ApplyDevice(t.Context(), vaults, listed, preview, persist); err != nil {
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
	listed := testsupport.NewVaultList("writing")
	vaults := archive.NewVaults(func(string) ports.Records { return records.New(store) }, clock)
	a := vaults.GetArchive(t.Context(), "writing")
	begin(t, a, createQuestion())
	finishQuestion(t, a, chatID)
	clock.Advance(24 * time.Hour)
	preview, err := archive.GetDevicePreview(t.Context(), vaults, listed, getDayPolicy(t))
	if err != nil {
		t.Fatal(err)
	}
	if err := a.Rename(t.Context(), chatID, "Updated"); err != nil {
		t.Fatal(err)
	}
	err = archive.ApplyDevice(t.Context(), vaults, listed, preview, func(context.Context, retention.Policy) error {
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
	registry := testsupport.NewVaultList("writing")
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
	vaults, listed := createVaultsWithFolders(t, clock), testsupport.NewVaultList("writing", "notes")
	preview, err := archive.GetDevicePreview(t.Context(), vaults, listed, getDayPolicy(t))
	if err != nil {
		t.Fatal(err)
	}
	listed = testsupport.NewVaultList("writing")
	if err := archive.ApplyDevice(t.Context(), vaults, listed, preview, rejectPersistence); !errors.Is(err, conversation.ErrConflict) {
		t.Fatalf("outdated preview: %v", err)
	}
	fresh, err := archive.GetDevicePreview(t.Context(), vaults, listed, getDayPolicy(t))
	if err != nil {
		t.Fatal(err)
	}
	if err := archive.ApplyDevice(t.Context(), vaults, listed, fresh, keepPolicy); err != nil {
		t.Fatalf("fresh preview: %v", err)
	}
}

func TestDeviceConfirmationRejectsAVaultThatAppearsAfterThePreview(t *testing.T) {
	_, _, clock := createArchive()
	vaults, listed := createVaultsWithFolders(t, clock), testsupport.NewVaultList("writing")
	preview, err := archive.GetDevicePreview(t.Context(), vaults, listed, getDayPolicy(t))
	if err != nil {
		t.Fatal(err)
	}
	listed = testsupport.NewVaultList("writing", "notes")
	if err := archive.ApplyDevice(t.Context(), vaults, listed, preview, rejectPersistence); !errors.Is(err, conversation.ErrConflict) {
		t.Fatalf("new vault: %v", err)
	}
}

func createVaultsWithFolders(t *testing.T, clock *clocktest.Fake) *archive.Vaults {
	t.Helper()
	folders := map[string]*testsupport.Folder{"writing": testsupport.NewFolder(), "notes": testsupport.NewFolder()}
	vaults := archive.NewVaults(func(id string) ports.Records { return records.New(folders[id]) }, clock)
	t.Cleanup(func() {
		if err := vaults.Close(); err != nil {
			t.Error(err)
		}
	})
	return vaults
}

func TestAPeriodIsAppliedWithoutAnUnavailableVault(t *testing.T) {
	_, _, clock := createArchive()
	vaults, listed := createVaultsWithFolders(t, clock), testsupport.NewVaultList("writing", "notes")
	for _, id := range []string{"writing", "notes"} {
		a := vaults.GetArchive(t.Context(), id)
		begin(t, a, createQuestion())
		finishQuestion(t, a, chatID)
	}
	absent := vaults.GetArchive(t.Context(), "notes")
	listed[1].IsMissing = true
	clock.Advance(24 * time.Hour)
	preview, err := archive.GetDevicePreview(t.Context(), vaults, listed, getDayPolicy(t))
	if err != nil || preview.GetCount() != 1 {
		t.Fatalf("preview: %+v, %v", preview, err)
	}
	if err := archive.ApplyDevice(t.Context(), vaults, listed, preview, keepPolicy); err != nil {
		t.Fatalf("confirm: %v", err)
	}
	if err := archive.RefreshRetention(t.Context(), vaults, listed); err != nil {
		t.Fatalf("refresh: %v", err)
	}
	if _, err := absent.GetMessages(t.Context(), archive.Selection{ChatID: chatID}); !errors.Is(err, conversation.ErrMissing) {
		t.Fatalf("returned vault: %v", err)
	}
}
