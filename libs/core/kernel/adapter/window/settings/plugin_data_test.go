package settings

import (
	"context"
	"testing"

	"connectrpc.com/connect"

	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"

	"github.com/jiva-studio/numen/libs/shared/note/domain"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport/textfake"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport/textstore"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/textversion"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/textversion/textversiontest"
)

type shownVault domain.Vault

func (v shownVault) GetCurrentVault() domain.Vault { return domain.Vault(v) }

type protectedOwner struct {
	deleted domain.VaultID
}

func (*protectedOwner) IsOwner(id string) bool { return id == transcription }

func (o *protectedOwner) Delete(_ context.Context, id domain.VaultID, _ string, removeSources func() error) error {
	if err := removeSources(); err != nil {
		return err
	}
	o.deleted = id
	return nil
}

func TestProtectedDeletionNeedsTheConfirmedVault(t *testing.T) {
	handler, _ := newFolders(t, shownVault{ID: "one"})
	owner := &protectedOwner{}
	data, ok := handler.data.(*textversion.PluginData)
	if !ok {
		t.Fatalf("unexpected plugin data service: %T", handler.data)
	}
	handler.data = data.WithCleanup(owner)
	req := connect.NewRequest(&v1.DeletePluginDataRequest{PluginId: transcription})
	if _, err := handler.DeletePluginData(t.Context(), req); connect.CodeOf(err) != connect.CodeFailedPrecondition {
		t.Fatalf("unconfirmed delete: %v", err)
	}
	req.Header().Set("Numen-Vault", "two")
	if _, err := handler.DeletePluginData(t.Context(), req); connect.CodeOf(err) != connect.CodeFailedPrecondition || owner.deleted != "" {
		t.Fatalf("wrong vault: %v, %q", err, owner.deleted)
	}
	req.Header().Set("Numen-Vault", "one")
	if _, err := handler.DeletePluginData(t.Context(), req); err != nil || owner.deleted != "one" {
		t.Fatalf("confirmed delete: %v, %q", err, owner.deleted)
	}
}

const transcription = "org.example.transcription"

func newFolders(t *testing.T, current shownVault) (*PluginFolders, *textversiontest.TextVersions) {
	t.Helper()
	stores := textstore.Open(t, current.ID)
	current.Path = stores.Vault.Path
	files := textfake.Readers{"talk.mp3": []byte("audio")}
	versions := textversiontest.NewTextVersions(
		stores.Versions, stores.Files, textfake.Plugins{transcription}, files, textfake.NewSteppingClock(),
	)
	folder, err := stores.Folders.OpenWriter(stores.Vault, transcription)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"progress.json", "models.json"} {
		if err := folder.Write(t.Context(), name, []byte("{}")); err != nil {
			t.Fatal(err)
		}
	}
	report := plugin.TextPut{
		Path: "talk.mp3", Key: "k", Kind: "transcript", InputHash: domain.HashContent(files["talk.mp3"]),
		Segments: []domain.TextSegment{{Text: "Hello.\n"}},
	}
	if _, err := versions.PutVersion(t.Context(), domain.Vault(current), transcription, report); err != nil {
		t.Fatal(err)
	}
	data := textversion.NewPluginData(versions.Versions, stores.Folders)
	return NewPluginFolders(data, current), versions
}

func TestDeletePluginDataEmptiesTheFolderOfTheShownVault(t *testing.T) {
	current := shownVault{ID: "v1"}
	handler, versions := newFolders(t, current)
	ask := func() *v1.GetPluginDataResponse {
		t.Helper()
		answer, err := handler.GetPluginData(t.Context(), connect.NewRequest(&v1.GetPluginDataRequest{PluginId: transcription}))
		if err != nil {
			t.Fatal(err)
		}
		return answer.Msg
	}
	if got := ask(); got.GetFileCount() != 2 || got.GetByteCount() == 0 {
		t.Fatalf("the folder holds %v, want two files", got)
	}

	if _, err := handler.DeletePluginData(t.Context(), connect.NewRequest(&v1.DeletePluginDataRequest{PluginId: transcription})); err != nil {
		t.Fatal(err)
	}

	if got := ask(); got.GetFileCount() != 0 {
		t.Fatalf("after the delete the folder holds %v", got)
	}
	listing, err := versions.Texts.ListVersions(t.Context(), domain.Vault(current), "talk.mp3", domain.HashContent([]byte("audio")))
	if err != nil || len(listing.Versions) != 0 {
		t.Fatalf("after the delete the recording has %+v (%v), want no version", listing, err)
	}
}

func TestDeletePluginDataWithNoVaultShownIsRefused(t *testing.T) {
	handler, versions := newFolders(t, shownVault{ID: "v1"})
	handler.vaults = shownVault{}

	_, err := handler.DeletePluginData(t.Context(), connect.NewRequest(&v1.DeletePluginDataRequest{PluginId: transcription}))

	if connect.CodeOf(err) != connect.CodeFailedPrecondition {
		t.Fatalf("answered %v, want a refusal", err)
	}
	listing, err := versions.Texts.ListVersions(t.Context(), domain.Vault{ID: "v1"}, "talk.mp3", domain.HashContent([]byte("audio")))
	if err != nil || len(listing.Versions) != 1 {
		t.Fatalf("the refused delete left %+v (%v), want the version", listing, err)
	}
}

func TestDeletePluginDataChecksTheConfirmedVault(t *testing.T) {
	handler, _ := newFolders(t, shownVault{ID: "v1"})
	for _, values := range [][]string{{"v2"}, {""}, {"v1", "v2"}} {
		req := connect.NewRequest(&v1.DeletePluginDataRequest{PluginId: transcription})
		for _, value := range values {
			req.Header().Add("Numen-Vault", value)
		}
		if _, err := handler.DeletePluginData(t.Context(), req); connect.CodeOf(err) != connect.CodeFailedPrecondition {
			t.Fatalf("vaults %v: %v", values, err)
		}
	}
	size, err := handler.GetPluginData(t.Context(), connect.NewRequest(&v1.GetPluginDataRequest{PluginId: transcription}))
	if err != nil || size.Msg.GetFileCount() != 2 {
		t.Fatalf("folder after rejected deletes: %+v, %v", size, err)
	}
	req := connect.NewRequest(&v1.DeletePluginDataRequest{PluginId: transcription})
	req.Header().Set("Numen-Vault", "v1")
	if _, err := handler.DeletePluginData(t.Context(), req); err != nil {
		t.Fatal(err)
	}
}
