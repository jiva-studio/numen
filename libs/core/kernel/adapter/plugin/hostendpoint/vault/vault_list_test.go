package vault

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"connectrpc.com/connect"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	vaultdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/vault"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
)

type vaultListSource struct {
	shownAccess
	list List
}

func (s vaultListSource) GetPluginVaultList() List { return s.list }

type vaultListSwitch struct {
	Switch
	vaults []domain.Vault
	err    error
}

func (s *vaultListSwitch) GetVaults() ([]domain.Vault, error) { return s.vaults, s.err }

type recordedList struct {
	List
	err error
	id  domain.VaultID
}

func (l *recordedList) AddVault(_ context.Context, path, name, managedBy string) (domain.Vault, error) {
	return domain.Vault{ID: "new", Name: name, Path: path, ManagedBy: managedBy}, l.err
}

func (l *recordedList) RenameVault(_ context.Context, id domain.VaultID, name string) (domain.Vault, error) {
	return domain.Vault{ID: id, Name: name}, l.err
}

func (l *recordedList) RemoveVault(_ context.Context, id domain.VaultID) error {
	l.id = id
	return l.err
}

func (l *recordedList) OpenVault(_ context.Context, id domain.VaultID) error {
	l.id = id
	return l.err
}

func (*recordedList) IsMissing(v domain.Vault) bool { return v.ID == "missing" }

func TestVaultListMapsDomainErrorsAndPreservesTheDetail(t *testing.T) {
	t.Parallel()
	for cause, want := range map[error]v1.ErrorCode{
		vaultdomain.ErrUnreadable:  v1.ErrorCode_ERROR_CODE_UNREADABLE,
		vaultdomain.ErrInvalidPath: v1.ErrorCode_ERROR_CODE_INVALID,
		vaultdomain.ErrCopy:        v1.ErrorCode_ERROR_CODE_VAULT_COPY,
		domain.ErrOverlaps:         v1.ErrorCode_ERROR_CODE_VAULT_OVERLAPS,
		vaultdomain.ErrNameTaken:   v1.ErrorCode_ERROR_CODE_ALREADY_EXISTS,
		vaultdomain.ErrLastVault:   v1.ErrorCode_ERROR_CODE_LAST_VAULT,
		vaultdomain.ErrShowing:     v1.ErrorCode_ERROR_CODE_VAULT_CURRENT,
		vaultdomain.ErrUnknown:     v1.ErrorCode_ERROR_CODE_NOT_FOUND,
		vaultdomain.ErrNoName:      v1.ErrorCode_ERROR_CODE_NOT_FOUND,
		plugin.ErrUnsavedChanges:   v1.ErrorCode_ERROR_CODE_UNSAVED,
	} {
		err := fmt.Errorf("vault: %w", cause)
		code, detail, callErr := getVaultsResult(err)
		if code != want || detail != err.Error() || callErr != nil {
			t.Errorf("%v = %v, %q, %v, want %v", err, code, detail, callErr, want)
		}
	}
	for cause, want := range map[error]connect.Code{
		domain.ErrUnavailable:          connect.CodeUnavailable,
		vaultdomain.ErrManagedExisting: connect.CodeInvalidArgument,
		errors.New("unexpected"):       connect.CodeInternal,
	} {
		code, detail, err := getVaultsResult(cause)
		if code != 0 || detail != "" || connect.CodeOf(err) != want || !errors.Is(err, cause) {
			t.Errorf("%v = %v, %q, %v, want %v", cause, code, detail, err, want)
		}
	}
}

func TestVaultListReportsMissingFoldersAndRejectsForeignManagers(t *testing.T) {
	t.Parallel()
	list := &recordedList{}
	sw := &vaultListSwitch{vaults: []domain.Vault{
		{ID: "missing", Name: "Cloud", Path: "/cloud", ManagedBy: "other"},
		{ID: "mine", Name: "Local", Path: "/local", ManagedBy: "mirror"},
	}}
	source := vaultListSource{shownAccess: shownAccess{access: &Access{Switch: sw}}, list: list}
	handler := vaultsCalls{&calls{auth: holder{id: "mirror"}, source: source}}
	ctx := t.Context()
	got, err := handler.ListVaults(ctx, connect.NewRequest(&v1.ListVaultsRequest{}))
	if err != nil || len(got.Msg.GetVaults()) != 2 || !got.Msg.GetVaults()[0].GetIsMissing() || got.Msg.GetVaults()[1].GetIsMissing() || got.Msg.GetVaults()[0].GetManagedBy() != "other" {
		t.Fatalf("list = %v, %v", got, err)
	}
	if _, err := handler.AddVault(ctx, connect.NewRequest(&v1.AddVaultRequest{ManagedBy: "other"})); connect.CodeOf(err) != connect.CodeInvalidArgument {
		t.Errorf("add for another manager = %v", err)
	}
	if _, err := handler.RemoveVault(ctx, connect.NewRequest(&v1.RemoveVaultRequest{Id: "missing"})); connect.CodeOf(err) != connect.CodePermissionDenied || list.id != "" {
		t.Errorf("foreign removal = %v, id %q", err, list.id)
	}
	if _, err := handler.RemoveVault(ctx, connect.NewRequest(&v1.RemoveVaultRequest{Id: "mine", IsFolderTrashed: true})); connect.CodeOf(err) != connect.CodeInvalidArgument || list.id != "" {
		t.Errorf("trash request = %v, id %q", err, list.id)
	}
	removed, err := handler.RemoveVault(ctx, connect.NewRequest(&v1.RemoveVaultRequest{Id: "mine"}))
	if err != nil || removed.Msg.GetPath() != "/local" || list.id != "mine" {
		t.Errorf("removed = %v, %v, id %q", removed, err, list.id)
	}
}

func TestVaultOperationsReturnTheUpdatedEntryOrTheWindowError(t *testing.T) {
	t.Parallel()
	list := &recordedList{}
	source := vaultListSource{shownAccess: shownAccess{access: &Access{Switch: &vaultListSwitch{vaults: []domain.Vault{{ID: "v1"}}}}}, list: list}
	handler := vaultsCalls{&calls{auth: holder{id: "mirror"}, source: source}}
	ctx := t.Context()
	added, err := handler.AddVault(ctx, connect.NewRequest(&v1.AddVaultRequest{ManagedBy: "mirror", Path: "/notes", Name: "Notes"}))
	if err != nil || added.Msg.GetVault().GetId() != "new" || added.Msg.GetVault().GetManagedBy() != "mirror" || added.Msg.GetVault().GetPath() != "/notes" {
		t.Errorf("add = %v, %v", added, err)
	}
	renamed, err := handler.RenameVault(ctx, connect.NewRequest(&v1.RenameVaultRequest{Id: "v1", Name: "New"}))
	if err != nil || renamed.Msg.GetVault().GetName() != "New" || renamed.Msg.GetVault().GetId() != "v1" {
		t.Errorf("rename = %v, %v", renamed, err)
	}
	unknown, err := handler.OpenVault(ctx, connect.NewRequest(&v1.OpenVaultRequest{Id: "unknown"}))
	if err != nil || unknown.Msg.GetError() != v1.ErrorCode_ERROR_CODE_NOT_FOUND || list.id != "" {
		t.Errorf("unknown = %v, %v, id %q", unknown, err, list.id)
	}
	list.err = fmt.Errorf("Unsaved draft: %w", plugin.ErrUnsavedChanges)
	rejected, err := handler.OpenVault(ctx, connect.NewRequest(&v1.OpenVaultRequest{Id: "v1"}))
	if err != nil || rejected.Msg.GetError() != v1.ErrorCode_ERROR_CODE_UNSAVED || rejected.Msg.GetDetail() != list.err.Error() || list.id != "v1" {
		t.Errorf("open = %v, %v, id %q", rejected, err, list.id)
	}
	list.err = domain.ErrUnavailable
	if _, err := handler.RenameVault(ctx, connect.NewRequest(&v1.RenameVaultRequest{Id: "v1"})); connect.CodeOf(err) != connect.CodeUnavailable {
		t.Errorf("rename = %v, want unavailable", err)
	}
}

func TestVaultListRequiresAnAuthenticatedCallerAndAList(t *testing.T) {
	t.Parallel()
	handler := vaultsCalls{&calls{auth: stranger{}, source: shownAccess{}}}
	if _, err := handler.ListVaults(t.Context(), connect.NewRequest(&v1.ListVaultsRequest{})); err == nil {
		t.Error("anonymous list succeeded")
	}
	if _, err := handler.AddVault(t.Context(), connect.NewRequest(&v1.AddVaultRequest{})); err == nil || errors.Is(err, errNoVaultList) {
		t.Errorf("anonymous add = %v", err)
	}
	handler.auth = holder{id: "mirror"}
	if _, err := handler.OpenVault(t.Context(), connect.NewRequest(&v1.OpenVaultRequest{})); connect.CodeOf(err) != connect.CodeUnavailable {
		t.Errorf("open with no list = %v", err)
	}
	got, err := handler.ListVaults(t.Context(), connect.NewRequest(&v1.ListVaultsRequest{}))
	if err != nil || len(got.Msg.GetVaults()) != 0 {
		t.Errorf("list with no vault = %v, %v", got, err)
	}
}
