package service_test

import (
	"testing"

	"github.com/jiva-studio/numen/plugins/numen-sync/backend/api"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/service"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/stacktest"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/synctest"
)

func TestSharing_AFolderReachesAReaderByALinkThroughTheMethodsOfTheView(t *testing.T) {
	clock := stacktest.NewClock(stacktest.GetStart())
	server := stacktest.NewServer(t, clock)
	owner := synctest.NewFirstComputer(t, server, clock, "Test", stacktest.NewWords(t))
	owner.Connect(t, "Test")
	owner.WriteNote("Test", "Food/Soup.md", "carrots")
	if err := owner.Sync(t.Context(), "Test"); err != nil {
		t.Fatal(err)
	}
	reader := synctest.NewReaderComputer(t, server, clock, "Reader")
	ownerSide, readerSide := service.NewBackend(owner.SyncDeps()), service.NewBackend(reader.SyncDeps())
	ownerSide.Invites, readerSide.Invites = owner.NewInvites(t), reader.NewInvites(t)
	ctx := t.Context()

	started, err := ownerSide.Invites.StartShareInvitation(ctx, api.StartShareInvitationRequest{VaultID: "Test", Folder: "Food"})
	if err != nil || started.Link == "" || started.ExpiresAt == "" {
		t.Fatalf("started = %+v, %v, want a link with its expiry", started, err)
	}
	preview, err := readerSide.Invites.GetShareInvitationPreview(ctx, api.PreviewShareInvitationRequest{Link: started.Link})
	if err != nil || preview.Folder != "Food" || !preview.IsReadOnly || preview.OwnerFingerprint == "" {
		t.Fatalf("preview = %+v, %v, want the folder, the owner and read-only", preview, err)
	}
	sent, err := readerSide.Invites.AcceptShareInvitation(ctx, api.AcceptShareInvitationRequest{Link: started.Link, DeviceName: "Anna laptop"})
	if err != nil {
		t.Fatal(err)
	}
	var status api.GetShareInvitationStatusResponse
	stacktest.AwaitCondition(t, "the code on the reader", func() bool {
		status, err = readerSide.Invites.GetShareInvitationStatus(ctx, api.GetShareInvitationStatusRequest{RequestID: sent.RequestID})
		return err == nil && status.Phase == api.ShareRequestWaiting
	})
	var requests api.ListShareRequestsResponse
	stacktest.AwaitCondition(t, "the request on the owner", func() bool {
		requests, err = ownerSide.Invites.ListShareRequests(ctx, api.ListShareRequestsRequest{})
		return err == nil && len(requests.Requests) == 1
	})
	if requests.Requests[0].Code != status.Code || requests.Requests[0].DeviceName != "Anna laptop" || requests.Requests[0].Folder != "Food" {
		t.Fatalf("request = %+v, status = %+v, want one code on both sides", requests.Requests[0], status)
	}

	if _, err := ownerSide.Invites.ApproveShareRequest(ctx, api.ApproveShareRequestRequest{RequestID: requests.Requests[0].RequestID, Fingerprint: requests.Requests[0].Fingerprint}); err != nil {
		t.Fatal(err)
	}

	stacktest.AwaitCondition(t, "the folder on the reader", func() bool {
		status, err = readerSide.Invites.GetShareInvitationStatus(ctx, api.GetShareInvitationStatusRequest{RequestID: sent.RequestID})
		return err == nil && status.Phase == api.ShareRequestReceived
	})
	received, err := readerSide.ReceivedShares.ListReceived(ctx, api.ListReceivedRequest{})
	if err != nil || len(received.Shares) != 1 || received.Shares[0].Name != "Food" || received.Shares[0].State != api.ReceivedReady {
		t.Fatalf("received = %+v, %v, want Food ready", received, err)
	}
	shared, err := ownerSide.Shares.GetShare(ctx, api.GetShareRequest{VaultID: "Test", Folder: "Food"})
	if err != nil || shared.State != api.ShareActive || len(shared.Readers) != 1 || shared.Readers[0].Label != "Anna laptop" ||
		shared.Readers[0].State != api.ReaderActive {
		t.Fatalf("share = %+v, %v, want one active reader named by its device", shared, err)
	}
	listed, err := ownerSide.Shares.ListShares(ctx, api.ListSharesRequest{})
	if err != nil || len(listed.Shares) != 1 || listed.Shares[0].Folder != "Food" || len(listed.Shares[0].Readers) != 1 ||
		listed.Shares[0].Readers[0].Label != "Anna laptop" {
		t.Fatalf("listed = %+v, %v, want Food with the reader Anna laptop", listed, err)
	}
	if _, err := ownerSide.Shares.RemoveReader(ctx, api.RemoveReaderRequest{VaultID: "Test", Folder: "Food", Fingerprint: shared.Readers[0].Fingerprint}); err != nil {
		t.Fatal(err)
	}
	if _, err := ownerSide.Shares.StopShare(ctx, api.StopShareRequest{VaultID: "Test", Folder: "Food"}); err != nil {
		t.Fatal(err)
	}
}

func TestSharing_RefusesWhatTheOwnerMayNotDo(t *testing.T) {
	w := newWorld(t)
	w.c.Connect(t, "Test")
	backend := service.NewBackend(w.c.SyncDeps())
	backend.Invites = w.c.NewInvites(t)

	_, badErr := backend.Invites.GetShareInvitationPreview(t.Context(), api.PreviewShareInvitationRequest{Link: "numen-share:AAAA"})
	_, unknownErr := backend.Invites.ApproveShareRequest(t.Context(), api.ApproveShareRequestRequest{RequestID: "00"})

	for name, err := range map[string]error{"a link that is none": badErr, "a request that is none": unknownErr} {
		if err == nil {
			t.Errorf("%s: the method did not refuse", name)
		}
	}
}

func TestSharing_TheWholeVaultIsSharedByALinkNamedAfterTheVault(t *testing.T) {
	w := newWorld(t)
	w.c.Connect(t, "Test")
	backend := service.NewBackend(w.c.SyncDeps())
	backend.Invites = w.c.NewInvites(t)

	started, err := backend.Invites.StartShareInvitation(t.Context(), api.StartShareInvitationRequest{VaultID: "Test", Folder: ""})
	if err != nil || started.Link == "" {
		t.Fatalf("started = %+v, %v, want a link for the whole vault", started, err)
	}
	preview, err := backend.Invites.GetShareInvitationPreview(t.Context(), api.PreviewShareInvitationRequest{Link: started.Link})
	if err != nil || preview.Folder != "Test" {
		t.Errorf("preview = %+v, %v, want the vault name Test", preview, err)
	}
}
