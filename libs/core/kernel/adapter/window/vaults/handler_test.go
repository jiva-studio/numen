package vaults

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"connectrpc.com/connect"

	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
	"github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1/numenv1connect"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/window"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/appstate"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultconfig"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultreader"
	vaults "github.com/jiva-studio/numen/libs/core/kernel/usecase/vault"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/vault/picker"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/windowsession"
	"github.com/jiva-studio/numen/libs/shared/note/domain"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/machine"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
)

// vaultRows is the index as a vault is written to and taken out of it.
type vaultRows struct {
	mu     sync.Mutex
	saved  []domain.Vault
	forgot []domain.VaultID
}

func (r *vaultRows) Save(_ context.Context, v domain.Vault) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.saved = append(r.saved, v)
	return nil
}

func (r *vaultRows) Register(context.Context, domain.VaultID) error { return nil }

func (r *vaultRows) Unregister(_ context.Context, vaultID domain.VaultID) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.forgot = append(r.forgot, vaultID)
	return nil
}

func (r *vaultRows) getForgottenIDs() []domain.VaultID {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]domain.VaultID(nil), r.forgot...)
}

// bin collects what a test deletes, and models a machine with no trash
// location when refuse is set.
type bin struct {
	mu    sync.Mutex
	fails error
	moved []string
}

func (b *bin) MoveToTrash(path string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.fails != nil {
		return b.fails
	}
	b.moved = append(b.moved, path)
	return nil
}

func (b *bin) refuse(why error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.fails = why
}

func (b *bin) getTrashedPaths() []string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return append([]string(nil), b.moved...)
}

// folders answers the folder picker in a test. The real dialog is
// machine-specific and needs a window.
type folders struct {
	mu       sync.Mutex
	pick     string
	isChosen bool
	fails    error
	title    string
	from     string
	proposed string
}

func (f *folders) ChooseFolder(_ context.Context, title, startingAt string) (string, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.title, f.from = title, startingAt
	return f.pick, f.isChosen, f.fails
}

func (f *folders) getRequestedPaths() (string, string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.title, f.from
}

// onTheList is two vaults this installation holds, a window showing the first,
// and a client asking about them the way the window does.
type onTheList struct {
	client   numenv1connect.VaultsServiceClient
	dialogs  numenv1connect.FileDialogServiceClient
	registry *appstate.VaultRegistry
	rows     *vaultRows
	bin      *bin
	dialog   *folders
	first    domain.Vault
	second   domain.Vault

	mu       sync.Mutex
	current  domain.Vault
	expected []domain.Vault
	failure  error
}

func (f *onTheList) GetCurrentVault() domain.Vault {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.current
}

func (f *onTheList) ReplaceVault(v domain.Vault) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.current.ID == v.ID {
		f.current = v
	}
}

func (f *onTheList) Execute(_ context.Context, v domain.Vault, _ *windowsession.PluginOpen) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.expected = append(f.expected, v)
	return f.failure
}

func (f *onTheList) standOnNothing() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.current = domain.Vault{}
}

type fixedHome string

func (h fixedHome) GetHomeFolder() (string, error) { return string(h), nil }

func onAList(t *testing.T) *onTheList {
	t.Helper()

	registry := appstate.OpenAt(filepath.Join(t.TempDir(), "state", "vaults.json"))
	identity := vaultreader.Identity{}
	adding := vaults.NewAdd(identity, registry, registry, registry, testsupport.NewClock(), fixedHome(filepath.Join(t.TempDir(), "home")))

	rows := &vaultRows{}
	forget := vaults.NewUnregister(registry, registry, rows)
	f := &onTheList{
		registry: registry,
		rows:     rows,
		bin:      &bin{},
		dialog:   &folders{},
		first:    addVault(t, adding, "one"),
		second:   addVault(t, adding, "two"),
	}
	f.current = f.first
	rename := vaults.NewRename(registry, registry, rows)
	erase := vaults.NewErase(identity, f.bin, forget)
	chooseFolder := picker.NewChooseFolder(f.dialog)
	readers := vaultreader.Readers{}
	remove := vaults.NewRemove(registry, forget, erase)
	handler := NewHandler(
		f,
		vaults.NewListVaults(registry, readers), vaults.NewAddVault(adding, readers),
		vaults.NewRenameVault(registry, rename, readers), windowsession.NewOpenVault(registry, f), remove,
	)
	mux := http.NewServeMux()
	mux.Handle(numenv1connect.NewVaultsServiceHandler(handler))
	mux.Handle(numenv1connect.NewFileDialogServiceHandler(&Dialog{chooseFolder: chooseFolder, saveText: picker.NewSaveText(f.dialog, filesystem.TextFiles{})}))
	server := httptest.NewUnstartedServer(mux)
	server.EnableHTTP2 = true
	server.StartTLS()
	t.Cleanup(server.CloseClientConnections)
	t.Cleanup(server.Close)

	f.client = numenv1connect.NewVaultsServiceClient(server.Client(), server.URL)
	f.dialogs = numenv1connect.NewFileDialogServiceClient(server.Client(), server.URL)
	return f
}

func (f *onTheList) opening(why error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.failure = why
}

func (f *onTheList) getShownVaults() []domain.Vault {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]domain.Vault(nil), f.expected...)
}

func addVault(t *testing.T, add vaults.Add, name string) domain.Vault {
	t.Helper()

	v, err := add.Execute(folderNamed(t, name), name)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func folderNamed(t *testing.T, name string) string {
	t.Helper()

	pos := filepath.Join(t.TempDir(), name)
	if err := os.MkdirAll(pos, 0o755); err != nil {
		t.Fatal(err)
	}
	return pos
}

func (f *onTheList) getList(t *testing.T) *v1.ListVaultsResponse {
	t.Helper()

	out, err := f.client.ListVaults(t.Context(), connect.NewRequest(&v1.ListVaultsRequest{}))
	if err != nil {
		t.Fatal(err)
	}
	return out.Msg
}

func onList(t *testing.T, list *v1.ListVaultsResponse, id string) *v1.Vault {
	t.Helper()

	for _, one := range list.GetVaults() {
		if one.GetId() == id {
			return one
		}
	}
	t.Fatalf("the list holds %v, and %s is not on it", list.GetVaults(), id)
	return nil
}

func TestTheListMarksAFolderThatIsMissing(t *testing.T) {
	f := onAList(t)
	if err := os.RemoveAll(f.second.Path); err != nil {
		t.Fatal(err)
	}

	list := f.getList(t)
	if here := onList(t, list, string(f.first.ID)); here.GetIsMissing() {
		t.Errorf("%s is marked missing, and its folder is at %s",
			here.GetName(), here.GetPath())
	}
	removed := onList(t, list, string(f.second.ID))
	if !removed.GetIsMissing() {
		t.Errorf("%s is not marked missing, and there is nothing at %s",
			removed.GetName(), removed.GetPath())
	}
	if removed.GetName() != f.second.Name || removed.GetPath() != f.second.Path {
		t.Errorf("the vault that is gone is answered as %v", removed)
	}
}

func TestAFolderInsideAVaultOnTheListIsRefused(t *testing.T) {
	f := onAList(t)
	inner := filepath.Join(f.first.Path, "projects", "inner")
	if err := os.MkdirAll(inner, 0o755); err != nil {
		t.Fatal(err)
	}

	out, err := f.client.AddVault(t.Context(), connect.NewRequest(&v1.AddVaultRequest{Path: inner}))
	if err != nil {
		t.Fatal(err)
	}
	if got := out.Msg.GetError(); got != v1.ErrorCode_ERROR_CODE_VAULT_OVERLAPS {
		t.Errorf("a folder inside a vault was answered %v", got)
	}
	if out.Msg.GetVault() != nil {
		t.Errorf("it joined the list as %v", out.Msg.GetVault())
	}
}

// TestACopyOfAVaultOnTheListIsRefused. Two folders carrying one identity cannot
// both be indexed, and the check distinguishes them from a folder that moved.
func TestACopyOfAVaultOnTheListIsRefused(t *testing.T) {
	f := onAList(t)
	copied := folderNamed(t, "copy")
	service := filepath.Join(copied, vaultconfig.DefaultServiceDir)
	if err := os.MkdirAll(service, 0o755); err != nil {
		t.Fatal(err)
	}
	carried, err := os.ReadFile(filepath.Join(f.second.Path, vaultconfig.DefaultServiceDir, "config.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(service, "config.json"), carried, 0o644); err != nil {
		t.Fatal(err)
	}

	out, err := f.client.AddVault(t.Context(), connect.NewRequest(&v1.AddVaultRequest{Path: copied}))
	if err != nil {
		t.Fatal(err)
	}
	if got := out.Msg.GetError(); got != v1.ErrorCode_ERROR_CODE_VAULT_COPY {
		t.Errorf("a copy of a vault was answered %v", got)
	}
}

// TestAFolderJoinsTheListUnderANameAnotherVaultHas, numbered. Add does not
// refuse a taken name.
func TestAFolderJoinsTheListBelowANameAnotherVaultHas(t *testing.T) {
	f := onAList(t)

	out, err := f.client.AddVault(t.Context(), connect.NewRequest(&v1.AddVaultRequest{
		Path: folderNamed(t, "three"),
		Name: "one",
	}))
	if err != nil {
		t.Fatal(err)
	}
	if out.Msg.GetError() != v1.ErrorCode_ERROR_CODE_UNSPECIFIED {
		t.Fatalf("the folder failed: %v", out.Msg.GetError())
	}
	if got := out.Msg.GetVault().GetName(); got != "one 2" {
		t.Errorf("the vault that joined the list is called %q", got)
	}
	if len(f.getList(t).GetVaults()) != 3 {
		t.Errorf("the list holds %v", f.getList(t).GetVaults())
	}
}

func TestANameAnotherVaultHasIsNotGivenToASecond(t *testing.T) {
	f := onAList(t)

	out, err := f.client.RenameVault(t.Context(), connect.NewRequest(&v1.RenameVaultRequest{
		Id:   string(f.second.ID),
		Name: "one",
	}))
	if err != nil {
		t.Fatal(err)
	}
	if got := out.Msg.GetError(); got != v1.ErrorCode_ERROR_CODE_ALREADY_EXISTS {
		t.Errorf("a name another vault has was answered %v", got)
	}
	if onList(t, f.getList(t), string(f.second.ID)).GetName() != f.second.Name {
		t.Error("the vault was renamed all the same")
	}
}

func TestAVaultIsCalledWhatThePersonCallsIt(t *testing.T) {
	f := onAList(t)

	out, err := f.client.RenameVault(t.Context(), connect.NewRequest(&v1.RenameVaultRequest{
		Id:   string(f.second.ID),
		Name: "journal",
	}))
	if err != nil {
		t.Fatal(err)
	}
	if out.Msg.GetError() != v1.ErrorCode_ERROR_CODE_UNSPECIFIED {
		t.Fatalf("the vault was not renamed: %v", out.Msg.GetError())
	}
	if got := out.Msg.GetVault().GetName(); got != "journal" {
		t.Errorf("the vault is called %q", got)
	}
	if got := onList(t, f.getList(t), string(f.second.ID)).GetName(); got != "journal" {
		t.Errorf("the list calls it %q", got)
	}
}

func TestTheWindowReadsTheNewNameOfTheVaultItShows(t *testing.T) {
	f := onAList(t)

	if _, err := f.client.RenameVault(t.Context(), connect.NewRequest(&v1.RenameVaultRequest{
		Id:   string(f.first.ID),
		Name: "journal",
	})); err != nil {
		t.Fatal(err)
	}

	want := f.first
	want.Name = "journal"
	if got := f.GetCurrentVault(); got != want {
		t.Errorf("the window shows %+v, want %+v", got, want)
	}
}

// TestTheVaultTheWindowIsShowingStaysOnTheList. The use cases do not know which
// vault is current; the handler does.
func TestTheVaultTheWindowIsShowingStaysOnTheList(t *testing.T) {
	f := onAList(t)

	forgot, err := f.client.RemoveVault(t.Context(),
		connect.NewRequest(&v1.RemoveVaultRequest{Id: string(f.first.ID)}))
	if err != nil {
		t.Fatal(err)
	}
	if got := forgot.Msg.GetError(); got != v1.ErrorCode_ERROR_CODE_VAULT_CURRENT {
		t.Errorf("removing the vault being current was answered %v", got)
	}

	erased, err := f.client.RemoveVault(t.Context(),
		connect.NewRequest(&v1.RemoveVaultRequest{Id: string(f.first.ID), IsFolderTrashed: true}))
	if err != nil {
		t.Fatal(err)
	}
	if got := erased.Msg.GetError(); got != v1.ErrorCode_ERROR_CODE_VAULT_CURRENT {
		t.Errorf("trashing the vault being current was answered %v", got)
	}

	onList(t, f.getList(t), string(f.first.ID))
	if got := f.rows.getForgottenIDs(); len(got) != 0 {
		t.Errorf("forgot %v", got)
	}
	if got := f.bin.getTrashedPaths(); len(got) != 0 {
		t.Errorf("trashed %v", got)
	}
	if _, err := os.Stat(f.first.Path); err != nil {
		t.Errorf("the folder is gone: %v", err)
	}
}

func TestTheLastVaultAnInstallationHasStaysOnTheList(t *testing.T) {
	f := onAList(t)
	// A window standing on nothing is not what keeps this vault: the list is.
	f.standOnNothing()

	removed, err := f.client.RemoveVault(t.Context(),
		connect.NewRequest(&v1.RemoveVaultRequest{Id: string(f.second.ID)}))
	if err != nil {
		t.Fatal(err)
	}
	if removed.Msg.GetError() != v1.ErrorCode_ERROR_CODE_UNSPECIFIED {
		t.Fatalf("the second vault was not removed: %v", removed.Msg.GetError())
	}

	only, err := f.client.RemoveVault(t.Context(),
		connect.NewRequest(&v1.RemoveVaultRequest{Id: string(f.first.ID)}))
	if err != nil {
		t.Fatal(err)
	}
	if got := only.Msg.GetError(); got != v1.ErrorCode_ERROR_CODE_LAST_VAULT {
		t.Errorf("the only vault this installation has was answered %v", got)
	}
	onList(t, f.getList(t), string(f.first.ID))
}

// TestAnIdentityOnNoListIsUnknown, regardless of how it is queried.
func TestAnIdentityOnNoListIsUnknown(t *testing.T) {
	f := onAList(t)
	const nobody = "01JZZZZZZZZZZZZZZZZZZZZZZZ"

	rename, err := f.client.RenameVault(t.Context(),
		connect.NewRequest(&v1.RenameVaultRequest{Id: nobody, Name: "journal"}))
	if err != nil {
		t.Fatal(err)
	}
	forget, err := f.client.RemoveVault(t.Context(),
		connect.NewRequest(&v1.RemoveVaultRequest{Id: nobody}))
	if err != nil {
		t.Fatal(err)
	}
	erase, err := f.client.RemoveVault(t.Context(),
		connect.NewRequest(&v1.RemoveVaultRequest{Id: nobody, IsFolderTrashed: true}))
	if err != nil {
		t.Fatal(err)
	}
	open, err := f.client.OpenVault(t.Context(),
		connect.NewRequest(&v1.OpenVaultRequest{Id: nobody}))
	if err != nil {
		t.Fatal(err)
	}

	for what, got := range map[string]v1.ErrorCode{
		"rename": rename.Msg.GetError(),
		"remove": forget.Msg.GetError(),
		"trash":  erase.Msg.GetError(),
		"open":   open.Msg.GetError(),
	} {
		if got != v1.ErrorCode_ERROR_CODE_NOT_FOUND {
			t.Errorf("%s of an identity on no list was answered %v", what, got)
		}
	}
	if visibleVaults := f.getShownVaults(); len(visibleVaults) != 0 {
		t.Errorf("the window was asked to show %v", visibleVaults)
	}
}

func TestAVaultGoesToTheTrashAndOffTheList(t *testing.T) {
	f := onAList(t)

	out, err := f.client.RemoveVault(t.Context(),
		connect.NewRequest(&v1.RemoveVaultRequest{Id: string(f.second.ID), IsFolderTrashed: true}))
	if err != nil {
		t.Fatal(err)
	}
	if out.Msg.GetError() != v1.ErrorCode_ERROR_CODE_UNSPECIFIED {
		t.Fatalf("the vault was not removed: %v", out.Msg.GetError())
	}
	if got := f.bin.getTrashedPaths(); len(got) != 1 || got[0] != f.second.Path {
		t.Errorf("trashed %v, want %s", got, f.second.Path)
	}
	if got := f.rows.getForgottenIDs(); len(got) != 1 || got[0] != f.second.ID {
		t.Errorf("forgot %v, want %s", got, f.second.ID)
	}
	if _, found, err := f.registry.FindVault(string(f.second.ID)); err != nil || found {
		t.Errorf("the vault is still on the list: %v %v", found, err)
	}
}

func TestAMachineWithNowhereToInsertWhatIsDeletedErasesNothing(t *testing.T) {
	f := onAList(t)
	f.bin.refuse(machine.ErrNoTrash)

	out, err := f.client.RemoveVault(t.Context(),
		connect.NewRequest(&v1.RemoveVaultRequest{Id: string(f.second.ID), IsFolderTrashed: true}))
	if err != nil {
		t.Fatal(err)
	}
	if got := out.Msg.GetError(); got != v1.ErrorCode_ERROR_CODE_NO_TRASH {
		t.Errorf("a machine with no trash was answered %v", got)
	}
	onList(t, f.getList(t), string(f.second.ID))
	if got := f.rows.getForgottenIDs(); len(got) != 0 {
		t.Errorf("forgot %v", got)
	}
	if _, err := os.Stat(f.second.Path); err != nil {
		t.Errorf("the folder is gone: %v", err)
	}
}

func TestAnotherVaultIsInsertInTheWindow(t *testing.T) {
	f := onAList(t)

	out, err := f.client.OpenVault(t.Context(),
		connect.NewRequest(&v1.OpenVaultRequest{Id: string(f.second.ID)}))
	if err != nil {
		t.Fatal(err)
	}
	if out.Msg.GetError() != v1.ErrorCode_ERROR_CODE_UNSPECIFIED {
		t.Fatalf("the vault was not current: %v", out.Msg.GetError())
	}
	if visibleVaults := f.getShownVaults(); len(visibleVaults) != 1 || visibleVaults[0].ID != f.second.ID {
		t.Errorf("the window was asked to show %v", visibleVaults)
	}
}

// TestAPageHoldingAnUnansweredQuestionKeepsTheVaultItWasTypedIn.
func TestOpenVault_ErrorsWhilePageHasPendingQuestion(t *testing.T) {
	f := onAList(t)
	f.opening(window.ErrAnswerPending)

	out, err := f.client.OpenVault(t.Context(),
		connect.NewRequest(&v1.OpenVaultRequest{Id: string(f.second.ID)}))
	if err != nil {
		t.Fatal(err)
	}
	if got := out.Msg.GetError(); got != v1.ErrorCode_ERROR_CODE_UNSAVED {
		t.Errorf("a page holding a question was answered %v", got)
	}
}

// TestAWindowThatIsGoingIsNotACodeAboutTheVault. The window stopped the swap,
// so it is reported as a status and not as a code about the requested vault.
func TestAWindowThatIsGoingIsNotACodeAboutTheVault(t *testing.T) {
	for _, one := range []struct {
		name string
		why  error
	}{
		{"the window is closing", window.ErrClosing},
		{"the window is settling", window.ErrFlushing},
	} {
		t.Run(one.name, func(t *testing.T) {
			f := onAList(t)
			f.opening(one.why)

			_, err := f.client.OpenVault(t.Context(),
				connect.NewRequest(&v1.OpenVaultRequest{Id: string(f.second.ID)}))
			if got := connect.CodeOf(err); got != connect.CodeUnavailable {
				t.Errorf("a window that is going answered %v, want %v", got, connect.CodeUnavailable)
			}
		})
	}
}

func TestAPersonWhoClosedTheFolderDialogChoseNothing(t *testing.T) {
	f := onAList(t)

	out, err := f.dialogs.ChooseFolder(t.Context(), connect.NewRequest(&v1.ChooseFolderRequest{
		Title:       "Where are your notes?",
		StartFolder: f.first.Path,
	}))
	if err != nil {
		t.Fatalf("a dialog that was closed answered %v", err)
	}
	if out.Msg.GetIsChosen() || out.Msg.GetPath() != "" {
		t.Errorf("the answer is %v", out.Msg)
	}
	if title, from := f.dialog.getRequestedPaths(); title != "Where are your notes?" || from != f.first.Path {
		t.Errorf("the dialog was titled %q and opened at %q", title, from)
	}
}

func TestChooseFolder_ReturnsChosenPath(t *testing.T) {
	f := onAList(t)
	f.dialog.pick, f.dialog.isChosen = f.second.Path, true

	out, err := f.dialogs.ChooseFolder(t.Context(), connect.NewRequest(&v1.ChooseFolderRequest{}))
	if err != nil {
		t.Fatal(err)
	}
	if !out.Msg.GetIsChosen() || out.Msg.GetPath() != f.second.Path {
		t.Errorf("the answer is %v", out.Msg)
	}
}

// TestASecondFolderDialogIsRefusedWhileOneIsUp. Only one dialog is answered at
// a time.
func TestASecondFolderDialogIsRefusedWhileOneIsUp(t *testing.T) {
	f := onAList(t)
	f.dialog.fails = machine.ErrChoosing

	_, err := f.dialogs.ChooseFolder(t.Context(), connect.NewRequest(&v1.ChooseFolderRequest{}))
	if got := connect.CodeOf(err); got != connect.CodeUnavailable {
		t.Errorf("a second dialog answered %v, want %v", got, connect.CodeUnavailable)
	}
}

func TestAFolderDialogOfAMachineThatHasNoneIsUnimplemented(t *testing.T) {
	f := onAList(t)
	f.dialog.fails = machine.ErrNoFolderDialog

	_, err := f.dialogs.ChooseFolder(t.Context(), connect.NewRequest(&v1.ChooseFolderRequest{}))
	if got := connect.CodeOf(err); got != connect.CodeUnimplemented {
		t.Errorf("the dialog answered %v, want %v", got, connect.CodeUnimplemented)
	}
}

func TestAWindowRequestIgnoresTheManagerAndTheVaultStaysOrdinary(t *testing.T) {
	f := onAList(t)

	out, err := f.client.AddVault(t.Context(), connect.NewRequest(&v1.AddVaultRequest{
		Path: folderNamed(t, "claimed"), ManagedBy: "md.numen.sync",
	}))
	if err != nil {
		t.Fatal(err)
	}

	if out.Msg.GetError() != v1.ErrorCode_ERROR_CODE_UNSPECIFIED || out.Msg.GetVault().GetManagedBy() != "" {
		t.Errorf("the added vault is %v, want one with no manager", out.Msg)
	}
	list, err := f.client.ListVaults(t.Context(), connect.NewRequest(&v1.ListVaultsRequest{}))
	if err != nil {
		t.Fatal(err)
	}
	if got := onList(t, list.Msg, out.Msg.GetVault().GetId()).GetManagedBy(); got != "" {
		t.Errorf("the vault on the list has the manager %q, want none", got)
	}
}

func TestAnInstallationWithNoFolderDialogAnswersUnimplemented(t *testing.T) {
	f := onAList(t)
	mux := http.NewServeMux()
	mux.Handle(numenv1connect.NewVaultsServiceHandler(NewHandler(f, nil, nil, nil, nil, nil)))
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	dialogs := numenv1connect.NewFileDialogServiceClient(server.Client(), server.URL)

	_, err := dialogs.ChooseFolder(t.Context(), connect.NewRequest(&v1.ChooseFolderRequest{}))

	if connect.CodeOf(err) != connect.CodeUnimplemented {
		t.Errorf("the folder dialog answered %v, want %v", connect.CodeOf(err), connect.CodeUnimplemented)
	}
}

// ChooseSaveFile answers the save dialog with the file a test chose, and keeps what was proposed.
func (f *folders) ChooseSaveFile(_ context.Context, _, name string, _ []string) (string, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.proposed = name
	return f.pick, f.isChosen, f.fails
}
