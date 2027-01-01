package remotevault_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"connectrpc.com/connect"

	"github.com/jiva-studio/numen/libs/shared/protocol/errorparams"
	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
	"github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1/numenv1connect"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/window/remotevault"
	plugindomain "github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	vaultdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/vault"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/appstate"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultfolder"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultreader"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
	vaults "github.com/jiva-studio/numen/libs/core/kernel/usecase/vault"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

type provider struct {
	listed          []vaultdomain.RemoteVault
	listFailure     error
	connectError    error
	disconnectError error
}

func (p *provider) ListRemoteVaults(context.Context) ([]vaultdomain.RemoteVault, error) {
	return p.listed, p.listFailure
}

func (p *provider) ConnectRemoteVault(context.Context, string, domain.VaultID) error {
	return p.connectError
}

func (p *provider) DisconnectRemoteVault(context.Context, domain.VaultID) error {
	return p.disconnectError
}

// window shows the vault it holds.
type window struct{ shown *domain.Vault }

func (w window) GetCurrentVault() domain.Vault { return *w.shown }

type userFolders struct{ home, documents string }

func (u userFolders) GetHomeFolder() (string, error)      { return u.home, nil }
func (u userFolders) GetDocumentsFolder() (string, error) { return u.documents, nil }

type fixture struct {
	client   numenv1connect.RemoteVaultServiceClient
	provider *provider
	registry *appstate.VaultRegistry
	parent   string
	shown    *domain.Vault
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	registry := appstate.OpenAt(filepath.Join(t.TempDir(), "state", "vaults.json"))
	clock := testsupport.GetMachine()
	parent := t.TempDir()
	user := userFolders{home: filepath.Join(parent, "home"), documents: filepath.Join(parent, "Documents")}
	remote := &provider{}
	add := vaults.NewAdd(vaultreader.Identity{}, registry, registry, registry, clock, user)
	shown := &domain.Vault{}
	handler := remotevault.NewHandler(
		window{shown: shown},
		vaults.NewListRemoteVaults(remote),
		vaults.NewSuggestVaultPath(func() string { return "" }, user, vaultfolder.Folders{}, vaultfolder.Folders{}),
		vaults.NewOpenRemoteVault(registry, registry, vaults.RemoteVaultPlaces{Paths: vaultfolder.Folders{}, Folders: vaultfolder.Folders{}, User: user}, add, remote, clock),
		vaults.NewRemoveVaultCopy(registry, vaultreader.Identity{}, remote, vaultfolder.Folders{}, vaults.NewUnregister(registry, registry, emptyIndex{})),
	)
	mux := http.NewServeMux()
	mux.Handle(remotevault.NewRoute(handler, connect.WithInterceptors()))
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	return &fixture{
		client:   numenv1connect.NewRemoteVaultServiceClient(server.Client(), server.URL),
		provider: remote, registry: registry, parent: parent, shown: shown,
	}
}

func TestTheRemoteVaultsOfTheProviderAreListed(t *testing.T) {
	f := newFixture(t)
	f.provider.listed = []vaultdomain.RemoteVault{{RemoteID: "r-1", Name: "Notes", SizeBytes: 9, VaultID: "v-1"}, {RemoteID: "r-2", Name: "Books"}}

	got, err := f.client.ListRemoteVaults(t.Context(), connect.NewRequest(&v1.RemoteVaultServiceListRemoteVaultsRequest{}))

	if err != nil {
		t.Fatal(err)
	}
	listed := got.Msg.GetVaults()
	if len(listed) != 2 || listed[0].GetRemoteId() != "r-1" || listed[0].GetName() != "Notes" || listed[0].GetSizeBytes() != 9 ||
		listed[0].GetVaultId() != "v-1" || listed[1].GetVaultId() != "" {
		t.Errorf("the list is %v", listed)
	}
}

func TestAProviderThatIsNotAvailableIsAnEmptyListAndNoError(t *testing.T) {
	f := newFixture(t)
	f.provider.listFailure = &plugindomain.UnavailableError{Capability: "vault.provider", Reason: plugindomain.NotInstalled}

	got, err := f.client.ListRemoteVaults(t.Context(), connect.NewRequest(&v1.RemoteVaultServiceListRemoteVaultsRequest{}))

	if err != nil {
		t.Fatalf("the call failed: %v", err)
	}
	if len(got.Msg.GetVaults()) != 0 {
		t.Errorf("the list is %v, want none", got.Msg.GetVaults())
	}
}

func TestATemporaryListingFailureIsUnavailable(t *testing.T) {
	f := newFixture(t)
	f.provider.listFailure = errors.New("connection reset")

	_, err := f.client.ListRemoteVaults(t.Context(), connect.NewRequest(&v1.RemoteVaultServiceListRemoteVaultsRequest{}))
	if connect.CodeOf(err) != connect.CodeUnavailable {
		t.Errorf("the call returned %v, want unavailable", err)
	}
}

func TestAProviderThatRefusesToListIsAFailedPreconditionWithItsKeyAndParams(t *testing.T) {
	f := newFixture(t)
	f.provider.listFailure = vaultdomain.RemoteListRefusedError{Reason: "error.restricted", Params: map[string]string{"reason": "abuse"}}

	_, err := f.client.ListRemoteVaults(t.Context(), connect.NewRequest(&v1.RemoteVaultServiceListRemoteVaultsRequest{}))

	var failure *connect.Error
	if !errors.As(err, &failure) || failure.Code() != connect.CodeFailedPrecondition || failure.Message() != "error.restricted" ||
		errorparams.GetParams(err)["reason"] != "abuse" {
		t.Errorf("the call failed with %v, want a failed precondition with the reason of the provider", err)
	}
}

func TestANewVaultIsSuggestedAFolderInTheDocumentsFolder(t *testing.T) {
	f := newFixture(t)

	got, err := f.client.SuggestVaultPath(t.Context(), connect.NewRequest(&v1.SuggestVaultPathRequest{Name: "Notes"}))

	if err != nil {
		t.Fatal(err)
	}
	documents := filepath.Join(f.parent, "Documents")
	if got.Msg.GetFolder() != documents || got.Msg.GetPath() != filepath.Join(documents, "Notes") || got.Msg.GetIsTaken() {
		t.Errorf("the suggestion is %v", got.Msg)
	}
}

func TestARemoteVaultIsOpenedAndTheVaultIdIsAnswered(t *testing.T) {
	f := newFixture(t)
	path := filepath.Join(f.parent, "Notes")

	got, err := f.client.OpenRemoteVault(t.Context(), connect.NewRequest(&v1.OpenRemoteVaultRequest{RemoteId: "r-1", Path: path}))

	if err != nil {
		t.Fatal(err)
	}
	listed, listErr := f.registry.List()
	if listErr != nil {
		t.Fatal(listErr)
	}
	if len(listed) != 1 || string(listed[0].ID) != got.Msg.GetVaultId() {
		t.Errorf("the list holds %+v, the answer is %q", listed, got.Msg.GetVaultId())
	}
}

func TestAPathThatCannotBeAVaultIsAnInvalidArgumentAndMakesNothing(t *testing.T) {
	f := newFixture(t)

	got, err := f.client.OpenRemoteVault(t.Context(), connect.NewRequest(&v1.OpenRemoteVaultRequest{RemoteId: "r-1", Path: "Notes"}))

	if err != nil {
		t.Fatalf("the call failed: %v", err)
	}
	if got.Msg.GetError() != v1.ErrorCode_ERROR_CODE_INVALID || got.Msg.GetVaultId() != "" {
		t.Errorf("the answer is %v, want ERROR_CODE_INVALID with empty vault id", got.Msg)
	}
	if _, statErr := os.Stat("Notes"); !os.IsNotExist(statErr) {
		t.Errorf("a folder was made: %v", statErr)
	}
}

func TestAMissingRemoteVaultIsAnInvalidArgument(t *testing.T) {
	f := newFixture(t)

	got, err := f.client.OpenRemoteVault(t.Context(), connect.NewRequest(&v1.OpenRemoteVaultRequest{Path: filepath.Join(f.parent, "Notes")}))

	if err != nil {
		t.Fatalf("the call failed: %v", err)
	}
	if got.Msg.GetError() != v1.ErrorCode_ERROR_CODE_INVALID || got.Msg.GetVaultId() != "" {
		t.Errorf("the answer is %v, want ERROR_CODE_INVALID with empty vault id", got.Msg)
	}
}

func TestOpenRemoteVault_ProviderFailure_ReturnsItsCodeKeyAndParams(t *testing.T) {
	f := newFixture(t)
	f.provider.connectError = errorparams.NewError(connect.CodeFailedPrecondition, "error.folderMissing", map[string]string{"name": "Garden"})
	path := filepath.Join(f.parent, "Notes")

	got, err := f.client.OpenRemoteVault(t.Context(), connect.NewRequest(&v1.OpenRemoteVaultRequest{RemoteId: "r-1", Path: path}))

	if err != nil {
		t.Fatalf("the call failed: %v", err)
	}
	if got.Msg.GetError() != v1.ErrorCode_ERROR_CODE_UNAVAILABLE || got.Msg.GetDetail() != "error.folderMissing" ||
		got.Msg.GetParams()["name"] != "Garden" || got.Msg.GetVaultId() != "" {
		t.Errorf("the answer is %v, want ERROR_CODE_UNAVAILABLE with the key and the params of the provider", got.Msg)
	}
	if _, statErr := os.Stat(path); !os.IsNotExist(statErr) {
		t.Errorf("the folder of the failed call is still there: %v", statErr)
	}
}

func TestAProviderThatIsNotAvailableIsAFailedPreconditionOnOpening(t *testing.T) {
	f := newFixture(t)
	f.provider.connectError = &plugindomain.UnavailableError{Capability: "vault.provider", Reason: plugindomain.NotInstalled}

	got, err := f.client.OpenRemoteVault(t.Context(), connect.NewRequest(&v1.OpenRemoteVaultRequest{RemoteId: "r-1", Path: filepath.Join(f.parent, "Notes")}))

	if err != nil {
		t.Fatalf("the call failed: %v", err)
	}
	if got.Msg.GetError() != v1.ErrorCode_ERROR_CODE_UNAVAILABLE || got.Msg.GetVaultId() != "" {
		t.Errorf("the answer is %v, want ERROR_CODE_UNAVAILABLE with empty vault id", got.Msg)
	}
}

func TestOpenRemoteVault_ProviderCanceled_PreservesTransportStatus(t *testing.T) {
	f := newFixture(t)
	f.provider.connectError = connect.NewError(connect.CodeCanceled, context.Canceled)

	_, err := f.client.OpenRemoteVault(t.Context(), connect.NewRequest(&v1.OpenRemoteVaultRequest{RemoteId: "r-1", Path: filepath.Join(f.parent, "Notes")}))

	if connect.CodeOf(err) != connect.CodeCanceled {
		t.Errorf("error = %v, want CodeCanceled", err)
	}
}

func TestANewVaultIsSuggestedAFolderInTheChosenFolder(t *testing.T) {
	f := newFixture(t)
	chosen := filepath.Join(f.parent, "Music")
	if err := os.MkdirAll(filepath.Join(chosen, "Notes"), 0o755); err != nil {
		t.Fatal(err)
	}

	got, err := f.client.SuggestVaultPath(t.Context(), connect.NewRequest(&v1.SuggestVaultPathRequest{Name: "Notes", Folder: chosen}))

	if err != nil {
		t.Fatal(err)
	}
	if got.Msg.GetFolder() != chosen || got.Msg.GetPath() != filepath.Join(chosen, "Notes 2") || !got.Msg.GetIsTaken() {
		t.Errorf("the suggestion is %v", got.Msg)
	}
}

// emptyIndex is an index that holds no rows of any vault.
type emptyIndex struct{}

func (emptyIndex) Register(context.Context, domain.VaultID) error   { return nil }
func (emptyIndex) Unregister(context.Context, domain.VaultID) error { return nil }

func (f *fixture) openTwoVaults(t *testing.T) (shown, other domain.Vault) {
	t.Helper()
	for _, name := range []string{"Notes", "Garden"} {
		got, err := f.client.OpenRemoteVault(t.Context(), connect.NewRequest(&v1.OpenRemoteVaultRequest{RemoteId: "r-" + name, Path: filepath.Join(f.parent, name)}))
		if err != nil || got.Msg.GetError() != v1.ErrorCode_ERROR_CODE_UNSPECIFIED {
			t.Fatalf("opening %s: %v, %v", name, got, err)
		}
	}
	listed, err := f.registry.List()
	if err != nil || len(listed) != 2 {
		t.Fatalf("the list holds %+v, %v", listed, err)
	}
	*f.shown = listed[0]
	return listed[0], listed[1]
}

func TestTheCopyOfARemoteVaultIsRemovedFromThisDevice(t *testing.T) {
	f := newFixture(t)
	_, other := f.openTwoVaults(t)

	got, err := f.client.RemoveVaultCopy(t.Context(), connect.NewRequest(&v1.RemoveVaultCopyRequest{VaultId: string(other.ID)}))

	if err != nil || got.Msg.GetError() != v1.ErrorCode_ERROR_CODE_UNSPECIFIED {
		t.Fatalf("the call answered %v, %v", got, err)
	}
	if _, found, err := f.registry.FindVault(string(other.ID)); err != nil || found {
		t.Errorf("the vault is still on the list: %v, %v", found, err)
	}
	if _, err := os.Stat(other.Path); !os.IsNotExist(err) {
		t.Errorf("the folder is still there: %v", err)
	}
}

func TestRemovingTheCopyOfTheShownVaultIsRefusedWithItsCode(t *testing.T) {
	f := newFixture(t)
	shown, _ := f.openTwoVaults(t)

	got, err := f.client.RemoveVaultCopy(t.Context(), connect.NewRequest(&v1.RemoveVaultCopyRequest{VaultId: string(shown.ID)}))

	if err != nil || got.Msg.GetError() != v1.ErrorCode_ERROR_CODE_VAULT_CURRENT || got.Msg.GetDetail() == "" {
		t.Errorf("the call answered %v, %v; want the vault the window shows", got, err)
	}
}

func TestARefusedDisconnectionIsAnsweredWithItsKeyAndTheVaultStaysListed(t *testing.T) {
	f := newFixture(t)
	_, other := f.openTwoVaults(t)
	f.provider.disconnectError = errorparams.NewError(connect.CodeFailedPrecondition, "error.unsentChanges", map[string]string{"name": "Garden"})

	got, err := f.client.RemoveVaultCopy(t.Context(), connect.NewRequest(&v1.RemoveVaultCopyRequest{VaultId: string(other.ID)}))

	if err != nil || got.Msg.GetError() != v1.ErrorCode_ERROR_CODE_UNAVAILABLE || got.Msg.GetDetail() != "error.unsentChanges" ||
		got.Msg.GetParams()["name"] != "Garden" {
		t.Errorf("the call answered %v, %v", got, err)
	}
	if _, found, err := f.registry.FindVault(string(other.ID)); err != nil || !found {
		t.Errorf("the vault left the list: %v, %v", found, err)
	}
}

func TestRemovingTheCopyOfAnUnknownVaultIsNotFound(t *testing.T) {
	f := newFixture(t)
	f.openTwoVaults(t)

	got, err := f.client.RemoveVaultCopy(t.Context(), connect.NewRequest(&v1.RemoveVaultCopyRequest{VaultId: "01NOVAULT"}))

	if err != nil || got.Msg.GetError() != v1.ErrorCode_ERROR_CODE_NOT_FOUND {
		t.Errorf("the call answered %v, %v", got, err)
	}
}
