package service

import (
	"errors"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/clock/clocktest"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/server"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/api"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/internal/adapter/policyfile"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/internal/adapter/records"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/internal/testsupport"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/ports"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/usecase/archive"
)

func createRetentionService(t *testing.T, dir string) *histories {
	t.Helper()
	registry := testsupport.NewVaultList("writing")
	vaults := archive.NewVaults(func(string) ports.Records { return records.New(testsupport.NewFolder()) }, &clocktest.Fake{})
	t.Cleanup(func() {
		if err := vaults.Close(); err != nil {
			t.Error(err)
		}
	})
	store := policyfile.New(dir)
	policy, err := store.Read()
	if err != nil {
		t.Fatal(err)
	}
	h := &histories{vaults: vaults, retention: deviceRetention{
		registry: registry, store: store, confirmation: new(archive.DeviceConfirmation),
	}}
	h.restoreRetention(policy)
	return h
}

func TestRetentionRequiresTheLatestPreviewAndRestoresTheConfirmedSetting(t *testing.T) {
	dir := t.TempDir()
	h := createRetentionService(t, dir)
	ctx := t.Context()
	previous, err := h.getRetentionPreview(ctx, api.RetentionSetting{Unit: "days", Count: 1})
	if err != nil {
		t.Fatal(err)
	}
	want := api.RetentionSetting{Unit: "months", Count: 6}
	preview, err := h.getRetentionPreview(ctx, want)
	if err != nil || preview.Token == "" || preview.AffectedCount != 0 {
		t.Fatalf("preview: %+v, %v", preview, err)
	}
	_, err = h.confirmRetention(ctx, api.ConfirmRetentionRequest{Token: previous.Token})
	if failure, ok := errors.AsType[*server.APIError](err); !ok || failure.Code != server.CodeFailedPrecondition || failure.Message != "error.chatChanged" {
		t.Fatalf("the previous preview: %v, want failed_precondition and error.chatChanged", err)
	}
	if got, err := h.getRetention(ctx, struct{}{}); err != nil || got.Unit != "forever" {
		t.Fatalf("unconfirmed setting: %+v, %v", got, err)
	}
	request := api.ConfirmRetentionRequest{Token: preview.Token}
	if got, err := h.confirmRetention(ctx, request); err != nil || got != want {
		t.Fatalf("confirmed setting: %+v, %v", got, err)
	}
	if _, err := h.confirmRetention(ctx, request); err == nil {
		t.Fatal("accepted a used token")
	}
	restarted := createRetentionService(t, dir)
	if got, err := restarted.getRetention(ctx, struct{}{}); err != nil || got != want {
		t.Fatalf("restored setting: %+v, %v", got, err)
	}
	if _, err := restarted.refreshRetention(ctx, struct{}{}); err != nil {
		t.Fatal(err)
	}
}
