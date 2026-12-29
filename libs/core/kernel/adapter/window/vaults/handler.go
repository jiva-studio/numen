// Package vaults answers the vaults service of the editor window: the list of vaults the
// installation holds and the change of the vault the window shows.
package vaults

import (
	"context"
	"errors"
	"net/http"

	"connectrpc.com/connect"

	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
	"github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1/numenv1connect"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/machine"
	vaultdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/vault"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/window"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapterlib/wire/rpcerror"
	vaults "github.com/jiva-studio/numen/libs/core/kernel/usecase/vault"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/vault/picker"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/windowsession"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

// Window is the window the list is answered for: the vault it shows now, of which it keeps a copy.
type Window interface {
	GetCurrentVault() domain.Vault
	// ReplaceVault replaces the copy of the vault v. A window that shows another vault stays as it is.
	ReplaceVault(v domain.Vault)
}

// Remover takes a vault off the list, and trashes its folder when asked.
type Remover interface {
	Execute(ctx context.Context, id string, showing domain.VaultID, trash bool) error
}

// FolderChooser opens the native folder dialog.
type FolderChooser interface {
	Execute(ctx context.Context, title, startingAt string) (picker.PickedFolder, error)
}

// TextSaver opens the native save dialog and writes a text to the file the person chose.
type TextSaver interface {
	Execute(ctx context.Context, file picker.TextFile) (picker.SavedFile, error)
}

// Dialog answers the requests for the machine's native folder and save dialogs.
type Dialog struct {
	chooseFolder FolderChooser
	saveText     TextSaver
}

// Handler answers about the vaults this installation holds.
type Handler struct {
	window Window
	list   *vaults.ListVaults
	add    *vaults.AddVault
	rename *vaults.RenameVault
	open   *windowsession.OpenVault
	remove Remover
}

func NewHandler(
	current Window, list *vaults.ListVaults, add *vaults.AddVault, rename *vaults.RenameVault,
	open *windowsession.OpenVault, remove Remover,
) *Handler {
	return &Handler{window: current, list: list, add: add, rename: rename, open: open, remove: remove}
}

// NewRoute is where the vaults service answers: its path and the handler of its calls. Each call
// goes through counted.
func NewRoute(handler *Handler, counted connect.HandlerOption) (string, http.Handler) {
	return numenv1connect.NewVaultsServiceHandler(handler, counted)
}

// NewDialogRoute is where the file dialog service answers: its path and the handler of its calls. Each call
// goes through counted. A build with no native folder dialog does not mount it, and a client gets Unimplemented.
func NewDialogRoute(choose FolderChooser, save TextSaver, counted connect.HandlerOption) (string, http.Handler) {
	return numenv1connect.NewFileDialogServiceHandler(&Dialog{chooseFolder: choose, saveText: save}, counted)
}

// ListVaults returns every vault of the installation. The active vault is
// queried from the window.
func (s *Handler) ListVaults(
	_ context.Context,
	_ *connect.Request[v1.ListVaultsRequest],
) (*connect.Response[v1.ListVaultsResponse], error) {
	target, err := s.list.Execute()
	if err != nil {
		return nil, rpcerror.NewInternalError(err)
	}
	out := &v1.ListVaultsResponse{Vaults: make([]*v1.Vault, 0, len(target))}
	for _, v := range target {
		out.Vaults = append(out.Vaults, convertVaultToWire(v))
	}
	return connect.NewResponse(out), nil
}

// ChooseFolder opens this machine's native folder dialog.
func (s *Dialog) ChooseFolder(
	ctx context.Context,
	r *connect.Request[v1.ChooseFolderRequest],
) (*connect.Response[v1.ChooseFolderResponse], error) {
	selected, err := s.chooseFolder.Execute(ctx, r.Msg.GetTitle(), r.Msg.GetStartFolder())
	if err != nil {
		return nil, newDialogError(err)
	}
	// A closed dialog is a valid response with IsChosen false.
	return connect.NewResponse(&v1.ChooseFolderResponse{Path: selected.Path, IsChosen: selected.IsChosen}), nil
}

// SaveTextFile opens this machine's native save dialog and writes the text to the file the person chose.
func (s *Dialog) SaveTextFile(
	ctx context.Context,
	r *connect.Request[v1.SaveTextFileRequest],
) (*connect.Response[v1.SaveTextFileResponse], error) {
	saved, err := s.saveText.Execute(ctx, picker.TextFile{
		Title: r.Msg.GetTitle(), Name: r.Msg.GetFileName(), Extension: r.Msg.GetExtension(), Content: r.Msg.GetContent(),
	})
	if err != nil {
		return nil, newDialogError(err)
	}
	return connect.NewResponse(&v1.SaveTextFileResponse{Path: saved.Path, IsSaved: saved.IsSaved}), nil
}

func newDialogError(err error) error {
	switch {
	case errors.Is(err, machine.ErrNoFolderDialog):
		return connect.NewError(connect.CodeUnimplemented, err)
	case errors.Is(err, machine.ErrChoosing):
		return connect.NewError(connect.CodeUnavailable, err)
	default:
		return rpcerror.NewInternalError(err)
	}
}

// AddVault turns a folder into a vault on the list. A name another vault has
// gets a number appended, and is not an error here.
func (s *Handler) AddVault(
	_ context.Context,
	r *connect.Request[v1.AddVaultRequest],
) (*connect.Response[v1.AddVaultResponse], error) {
	added, err := s.add.Execute(r.Msg.GetPath(), r.Msg.GetName())
	if err != nil {
		reason, ok := getErrorCode(err)
		if !ok {
			return nil, rpcerror.NewInternalError(err)
		}
		return connect.NewResponse(&v1.AddVaultResponse{Error: reason}), nil
	}
	return connect.NewResponse(&v1.AddVaultResponse{Vault: convertVaultToWire(added)}), nil
}

// RenameVault sets the display name of a vault. The folder name on the
// filesystem is unchanged.
func (s *Handler) RenameVault(
	ctx context.Context,
	r *connect.Request[v1.RenameVaultRequest],
) (*connect.Response[v1.RenameVaultResponse], error) {
	renamed, err := s.rename.Execute(ctx, r.Msg.GetId(), r.Msg.GetName())
	if err != nil {
		reason, ok := getErrorCode(err)
		if !ok {
			return nil, rpcerror.NewInternalError(err)
		}
		return connect.NewResponse(&v1.RenameVaultResponse{Error: reason}), nil
	}
	s.window.ReplaceVault(renamed.Vault)
	return connect.NewResponse(&v1.RenameVaultResponse{Vault: convertVaultToWire(renamed)}), nil
}

// RemoveVault removes a vault from the list and the index, and moves its folder
// to the trash when the request sets the trash flag.
func (s *Handler) RemoveVault(
	ctx context.Context,
	r *connect.Request[v1.RemoveVaultRequest],
) (*connect.Response[v1.RemoveVaultResponse], error) {
	err := s.remove.Execute(ctx, r.Msg.GetId(), s.window.GetCurrentVault().ID, r.Msg.GetIsFolderTrashed())
	if err != nil {
		reason, ok := getErrorCode(err)
		if !ok {
			return nil, rpcerror.NewInternalError(err)
		}
		return connect.NewResponse(&v1.RemoveVaultResponse{Error: reason}), nil
	}
	return connect.NewResponse(&v1.RemoveVaultResponse{}), nil
}

// OpenVault shows another vault in this window.
func (s *Handler) OpenVault(
	ctx context.Context,
	r *connect.Request[v1.OpenVaultRequest],
) (*connect.Response[v1.OpenVaultResponse], error) {
	err := s.open.Execute(ctx, r.Msg.GetId())
	if err == nil {
		return connect.NewResponse(&v1.OpenVaultResponse{}), nil
	}
	// A closing window or a shutdown in progress stops the operation; the requested
	// vault is unchanged.
	if errors.Is(err, window.ErrClosing) || errors.Is(err, window.ErrFlushing) {
		return nil, connect.NewError(connect.CodeUnavailable, err)
	}
	reason, ok := getErrorCode(err)
	if !ok {
		return nil, rpcerror.NewInternalError(err)
	}
	return connect.NewResponse(&v1.OpenVaultResponse{Error: reason}), nil
}

func convertVaultToWire(v vaults.ListedVault) *v1.Vault {
	return &v1.Vault{
		Id: string(v.ID), Name: v.Name, Path: v.Path,
		IsMissing: v.IsMissing, ManagedBy: v.ManagedBy,
	}
}

func getErrorCode(err error) (v1.ErrorCode, bool) {
	switch {
	case errors.Is(err, vaultdomain.ErrUnreadable):
		return v1.ErrorCode_ERROR_CODE_UNREADABLE, true
	case errors.Is(err, vaultdomain.ErrInvalidPath):
		return v1.ErrorCode_ERROR_CODE_INVALID, true
	case errors.Is(err, vaultdomain.ErrCopy):
		return v1.ErrorCode_ERROR_CODE_VAULT_COPY, true
	case errors.Is(err, domain.ErrOverlaps):
		return v1.ErrorCode_ERROR_CODE_VAULT_OVERLAPS, true
	case errors.Is(err, vaultdomain.ErrNameTaken):
		return v1.ErrorCode_ERROR_CODE_ALREADY_EXISTS, true
	case errors.Is(err, vaultdomain.ErrLastVault):
		return v1.ErrorCode_ERROR_CODE_LAST_VAULT, true
	case errors.Is(err, vaultdomain.ErrShowing):
		return v1.ErrorCode_ERROR_CODE_VAULT_CURRENT, true
	case errors.Is(err, vaultdomain.ErrUnknown), errors.Is(err, vaultdomain.ErrNoName):
		return v1.ErrorCode_ERROR_CODE_NOT_FOUND, true
	case errors.Is(err, machine.ErrNoTrash):
		return v1.ErrorCode_ERROR_CODE_NO_TRASH, true
	case errors.Is(err, window.ErrAnswerPending):
		return v1.ErrorCode_ERROR_CODE_UNSAVED, true
	default:
		return v1.ErrorCode_ERROR_CODE_UNSPECIFIED, false
	}
}
