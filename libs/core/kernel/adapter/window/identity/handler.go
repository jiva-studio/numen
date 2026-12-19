// Package identity serves a window's IdentityService: reading the identity of this device, making
// recovery words, saving recovery kits, creating the identity from words or sheets and deleting it. No
// key reaches the window, and no sheet of a new kit does.
package identity

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"connectrpc.com/connect"

	identitydomain "github.com/jiva-studio/numen/libs/core/kernel/domain/identity"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/machine"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/identity"
	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
)

const keyStoreDetail = "The key store of this computer is not available."

var (
	errNoProof  = errors.New("a proof given holds no words and no sheets")
	errNoSheets = errors.New("give the sheets")
)

// UseCases are the use cases IdentityService is answered through.
type UseCases struct {
	Identity IdentityUseCases
	Kit      KitUseCases
	Link     LinkUseCases
	Account  AccountUseCases
	Backup   BackupUseCases
}

// IdentityUseCases are the use cases that read, create and delete the identity.
type IdentityUseCases struct {
	Get           *identity.GetIdentity
	GenerateWords *identity.GenerateRecoveryWords
	Create        *identity.CreateIdentity
	Delete        *identity.DeleteIdentity
	StartRestore  *identity.StartRestore
}

// BackupUseCases are the use cases that create the identity without a person asking, make its backup and restore an
// identity in place of one whose backup is not made.
type BackupUseCases struct {
	GetOrCreate  *identity.GetOrCreateIdentity
	GetWords     *identity.GetRecoveryWords
	ConfirmWords *identity.ConfirmRecoveryWords
	Restore      *identity.StartRestore
	RestoreKit   *identity.StartRestoreFromKit
}

// KitUseCases are the use cases that save a recovery kit and restore from one.
type KitUseCases struct {
	Save    *identity.SaveRecoveryKit
	Restore *identity.StartRestoreFromKit
}

// Handler serves IdentityService over the identity use cases.
type Handler struct {
	identity UseCases
}

// NewHandler returns the handler over the identity use cases of this installation.
func NewHandler(useCases UseCases) *Handler {
	return &Handler{identity: useCases}
}

// GetIdentity returns the identity of this device, or none.
func (h *Handler) GetIdentity(
	ctx context.Context,
	_ *connect.Request[v1.GetIdentityRequest],
) (*connect.Response[v1.GetIdentityResponse], error) {
	found, err := h.identity.Identity.Get.Execute(ctx)
	if errors.Is(err, identitydomain.ErrNoIdentity) {
		return connect.NewResponse(&v1.GetIdentityResponse{}), nil
	}
	if errors.Is(err, identitydomain.ErrChainOutdated) {
		return connect.NewResponse(&v1.GetIdentityResponse{Error: v1.ErrorCode_ERROR_CODE_CHAIN_OUTDATED, Detail: getDetail(err)}), nil
	}
	if errors.Is(err, identitydomain.ErrKeyStore) {
		return connect.NewResponse(&v1.GetIdentityResponse{Error: v1.ErrorCode_ERROR_CODE_KEY_STORE_FAILED, Detail: keyStoreDetail}), nil
	}
	if err != nil {
		return nil, newInternalError(err)
	}
	return connect.NewResponse(&v1.GetIdentityResponse{Identity: writeIdentity(found)}), nil
}

// GenerateRecoveryWords returns 12 new recovery words and keeps nothing.
func (h *Handler) GenerateRecoveryWords(
	ctx context.Context,
	_ *connect.Request[v1.GenerateRecoveryWordsRequest],
) (*connect.Response[v1.GenerateRecoveryWordsResponse], error) {
	words, err := h.identity.Identity.GenerateWords.Execute(ctx)
	if err != nil {
		return nil, newInternalError(err)
	}
	return connect.NewResponse(&v1.GenerateRecoveryWordsResponse{Words: words}), nil
}

// CreateIdentity keeps an identity on this device for the recovery words.
func (h *Handler) CreateIdentity(
	ctx context.Context,
	r *connect.Request[v1.CreateIdentityRequest],
) (*connect.Response[v1.CreateIdentityResponse], error) {
	created, err := h.identity.Identity.Create.Execute(ctx, r.Msg.GetWords())
	if err != nil {
		code, served := getErrorCode(err)
		if !served {
			return nil, newInternalError(err)
		}
		return connect.NewResponse(&v1.CreateIdentityResponse{
			Error:  code,
			Detail: getDetail(err),
		}), nil
	}
	return connect.NewResponse(&v1.CreateIdentityResponse{Identity: writeIdentity(created)}), nil
}

// StartRestore starts to restore the account of the recovery words on this device.
func (h *Handler) StartRestore(
	ctx context.Context,
	r *connect.Request[v1.StartRestoreRequest],
) (*connect.Response[v1.StartRestoreResponse], error) {
	start := h.identity.Identity.StartRestore
	if r.Msg.GetReplaceUnsavedIdentity() {
		start = h.identity.Backup.Restore
	}
	if err := start.Execute(ctx, r.Msg.GetWords(), r.Msg.GetChainMark(), r.Msg.GetConfirmUnmarked()); err != nil {
		code, served := getErrorCode(err)
		if !served {
			return nil, newInternalError(err)
		}
		return connect.NewResponse(&v1.StartRestoreResponse{Error: code, Detail: getDetail(err)}), nil
	}
	return connect.NewResponse(&v1.StartRestoreResponse{}), nil
}

func (h *Handler) DeleteIdentity(
	ctx context.Context,
	_ *connect.Request[v1.DeleteIdentityRequest],
) (*connect.Response[v1.DeleteIdentityResponse], error) {
	if err := h.identity.Identity.Delete.Execute(ctx); err != nil {
		return nil, newInternalError(err)
	}
	return connect.NewResponse(&v1.DeleteIdentityResponse{}), nil
}

func newInternalError(err error) error {
	return connect.NewError(connect.CodeInternal, err)
}

func writeIdentity(found identitydomain.Identity) *v1.IdentityInfo {
	return &v1.IdentityInfo{
		AccountFingerprint: found.AccountFingerprint,
		DeviceFingerprint:  found.DeviceFingerprint,
		DeviceName:         found.DeviceName,
		DeviceAddedAt:      found.DeviceAddedAt.UTC().Format(time.RFC3339),
		IsRevoked:          found.IsRevoked,
		KeyEpoch:           found.KeyEpoch,
		IsBackedUp:         found.IsBackedUp,
	}
}

// SaveRecoveryKit makes a kit of three sheets for the account of this device once the caller has
// proved the account, with the words or the sheets given or, without a proof, with the words this device keeps,
// and saves it in the file the person chooses. It keeps nothing and answers no
// sheet. A machine that shows no save dialog answers Unavailable.
func (h *Handler) SaveRecoveryKit(
	ctx context.Context,
	r *connect.Request[v1.SaveRecoveryKitRequest],
) (*connect.Response[v1.SaveRecoveryKitResponse], error) {
	words := r.Msg.GetWords().GetWords()
	sheets := readSheets(r.Msg.GetSheets().GetSheets())
	if r.Msg.GetProof() != nil && len(words) == 0 && len(sheets) == 0 {
		return nil, connect.NewError(connect.CodeInvalidArgument, errNoProof)
	}
	isSaved, err := h.identity.Kit.Save.Execute(ctx, words, sheets)
	if errors.Is(err, machine.ErrNoFolderDialog) || errors.Is(err, machine.ErrChoosing) {
		return nil, connect.NewError(connect.CodeUnavailable, err)
	}
	if err != nil {
		code, served := getErrorCode(err)
		if !served {
			return nil, newInternalError(err)
		}
		return connect.NewResponse(&v1.SaveRecoveryKitResponse{Error: code, Detail: getDetail(err)}), nil
	}
	return connect.NewResponse(&v1.SaveRecoveryKitResponse{IsSaved: isSaved}), nil
}

// StartRestoreFromKit starts to restore the account of the sheets on this device.
func (h *Handler) StartRestoreFromKit(
	ctx context.Context,
	r *connect.Request[v1.StartRestoreFromKitRequest],
) (*connect.Response[v1.StartRestoreFromKitResponse], error) {
	sheets := readSheets(r.Msg.GetSheets())
	if len(sheets) == 0 {
		return nil, connect.NewError(connect.CodeInvalidArgument, errNoSheets)
	}
	restore := h.identity.Kit.Restore
	if r.Msg.GetReplaceUnsavedIdentity() {
		restore = h.identity.Backup.RestoreKit
	}
	if err := restore.Execute(ctx, sheets, r.Msg.GetChainMark(), r.Msg.GetConfirmUnmarked()); err != nil {
		code, served := getErrorCode(err)
		if !served {
			return nil, newInternalError(err)
		}
		return connect.NewResponse(&v1.StartRestoreFromKitResponse{Error: code, Detail: getDetail(err)}), nil
	}
	return connect.NewResponse(&v1.StartRestoreFromKitResponse{}), nil
}

func readSheets(sheets []*v1.RecoverySheet) [][]string {
	out := make([][]string, len(sheets))
	for i, sheet := range sheets {
		out[i] = sheet.GetWords()
	}
	return out
}

func getDetail(err error) string {
	if errors.Is(err, identitydomain.ErrInvalidSheets) {
		return getSheetDetail(err)
	}
	for _, refusal := range getRefusals() {
		if errors.Is(err, refusal.sentinel) {
			return strings.TrimPrefix(err.Error(), refusal.sentinel.Error()+": ")
		}
	}
	return err.Error()
}

func getSheetDetail(err error) string {
	sheetErr, ok := errors.AsType[*identitydomain.SheetError](err)
	if !ok {
		return identitydomain.ErrInvalidSheets.Error()
	}
	if sheetErr.IsDuplicate {
		return fmt.Sprintf("sheets 1 and %d are the same sheet", sheetErr.Position)
	}
	return fmt.Sprintf("sheet %d is not valid", sheetErr.Position)
}

type refusal struct {
	sentinel error
	code     v1.ErrorCode
}

func getRefusals() []refusal {
	return []refusal{
		{identitydomain.ErrInvalidWords, v1.ErrorCode_ERROR_CODE_INVALID_WORDS},
		{identitydomain.ErrIdentityExists, v1.ErrorCode_ERROR_CODE_ALREADY_EXISTS},
		{identitydomain.ErrKeyStore, v1.ErrorCode_ERROR_CODE_KEY_STORE_FAILED},
		{identitydomain.ErrInvalidSheets, v1.ErrorCode_ERROR_CODE_INVALID_SHEETS},
		{identitydomain.ErrNotEnoughSheets, v1.ErrorCode_ERROR_CODE_NOT_ENOUGH_SHEETS},
		{identitydomain.ErrOtherAccount, v1.ErrorCode_ERROR_CODE_OTHER_ACCOUNT},
		{identitydomain.ErrNoIdentity, v1.ErrorCode_ERROR_CODE_NO_IDENTITY},
		{identitydomain.ErrInvalidChainMark, v1.ErrorCode_ERROR_CODE_INVALID},
		{identitydomain.ErrChainOutdated, v1.ErrorCode_ERROR_CODE_CHAIN_OUTDATED},
		{identitydomain.ErrNoKeptWords, v1.ErrorCode_ERROR_CODE_NOT_FOUND},
		{identitydomain.ErrWrongWord, v1.ErrorCode_ERROR_CODE_INVALID_WORDS},
		{identitydomain.ErrRestorePending, v1.ErrorCode_ERROR_CODE_CONFLICT},
		{identitydomain.ErrUserCheckFailed, v1.ErrorCode_ERROR_CODE_CANCELED},
	}
}

func getErrorCode(err error) (v1.ErrorCode, bool) {
	for _, refusal := range getRefusals() {
		if errors.Is(err, refusal.sentinel) {
			return refusal.code, true
		}
	}
	return getLinkErrorCode(err)
}
