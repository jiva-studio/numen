package identity

import (
	"context"
	"errors"
	"time"

	"connectrpc.com/connect"

	identitydomain "github.com/jiva-studio/numen/libs/core/kernel/domain/identity"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/devicelink"
	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
)

// LinkUseCases are the use cases of a link a window starts, looks at, answers and ends.
type LinkUseCases struct {
	Start  *devicelink.StartLink
	Get    *devicelink.GetLink
	Decide *devicelink.DecideLink
	Cancel *devicelink.CancelLink
}

// AccountUseCases are the use cases of the devices of the account and of joining one.
type AccountUseCases struct {
	ConfirmJoin *devicelink.ConfirmJoin
	List        *devicelink.ListDevices
	Revoke      *devicelink.RevokeDevice
}

func (h *Handler) StartLink(
	ctx context.Context,
	r *connect.Request[v1.StartLinkRequest],
) (*connect.Response[v1.StartLinkResponse], error) {
	link, err := h.identity.Link.Start.Execute(ctx, readLinkRole(r.Msg.GetRole()), readLinkMode(r.Msg.GetMode()), r.Msg.GetScannedText())
	if err != nil {
		code, detail, served := getLinkRefusal(err)
		if !served {
			return nil, connect.NewError(connect.CodeInternal, err)
		}
		return connect.NewResponse(&v1.StartLinkResponse{Error: code, Detail: detail}), nil
	}
	return connect.NewResponse(&v1.StartLinkResponse{Link: writeLink(link)}), nil
}

func (h *Handler) GetLink(
	ctx context.Context,
	_ *connect.Request[v1.GetLinkRequest],
) (*connect.Response[v1.GetLinkResponse], error) {
	link, err := h.identity.Link.Get.Execute(ctx)
	if err != nil {
		code, detail, served := getLinkRefusal(err)
		if !served {
			return nil, connect.NewError(connect.CodeInternal, err)
		}
		return connect.NewResponse(&v1.GetLinkResponse{Error: code, Detail: detail}), nil
	}
	return connect.NewResponse(&v1.GetLinkResponse{Link: writeLink(link)}), nil
}

// DecideLink answers the new device.
func (h *Handler) DecideLink(
	ctx context.Context,
	r *connect.Request[v1.DecideLinkRequest],
) (*connect.Response[v1.DecideLinkResponse], error) {
	code, detail, err := serveLinkCall(h.identity.Link.Decide.Execute(ctx, r.Msg.GetApprove()))
	return connect.NewResponse(&v1.DecideLinkResponse{Error: code, Detail: detail}), err
}

// ConfirmJoin answers the account the new device is offered.
func (h *Handler) ConfirmJoin(
	ctx context.Context,
	r *connect.Request[v1.ConfirmJoinRequest],
) (*connect.Response[v1.ConfirmJoinResponse], error) {
	code, detail, err := serveLinkCall(h.identity.Account.ConfirmJoin.Execute(ctx, r.Msg.GetApprove()))
	return connect.NewResponse(&v1.ConfirmJoinResponse{Error: code, Detail: detail}), err
}

// CancelLink ends the link in progress.
func (h *Handler) CancelLink(
	ctx context.Context,
	_ *connect.Request[v1.CancelLinkRequest],
) (*connect.Response[v1.CancelLinkResponse], error) {
	code, detail, err := serveLinkCall(h.identity.Link.Cancel.Execute(ctx))
	return connect.NewResponse(&v1.CancelLinkResponse{Error: code, Detail: detail}), err
}

// RevokeDevice removes a device from the account.
func (h *Handler) RevokeDevice(
	ctx context.Context,
	r *connect.Request[v1.RevokeDeviceRequest],
) (*connect.Response[v1.RevokeDeviceResponse], error) {
	code, detail, err := serveLinkCall(h.identity.Account.Revoke.Execute(ctx, r.Msg.GetFingerprint()))
	return connect.NewResponse(&v1.RevokeDeviceResponse{Error: code, Detail: detail}), err
}

func (h *Handler) ListDevices(
	ctx context.Context,
	_ *connect.Request[v1.ListDevicesRequest],
) (*connect.Response[v1.ListDevicesResponse], error) {
	devices, err := h.identity.Account.List.Execute(ctx)
	if err != nil {
		code, detail, served := getLinkRefusal(err)
		if !served {
			return nil, connect.NewError(connect.CodeInternal, err)
		}
		return connect.NewResponse(&v1.ListDevicesResponse{Error: code, Detail: detail}), nil
	}
	listed := make([]*v1.DeviceInfo, 0, len(devices))
	for _, device := range devices {
		removedAt := ""
		if device.IsRevoked {
			removedAt = device.RemovedAt.UTC().Format(time.RFC3339)
		}
		listed = append(listed, &v1.DeviceInfo{
			Name:             device.Name,
			Fingerprint:      device.Fingerprint,
			AddedAt:          device.AddedAt.UTC().Format(time.RFC3339),
			IsThis:           device.IsThis,
			IsRevoked:        device.IsRevoked,
			Removal:          getRemovalCode(device.Removal),
			RemovalDetail:    device.RemovalDetail,
			RemovedBy:        device.RemovedBy,
			RemovedAt:        removedAt,
			IsAddedWithWords: device.IsAddedWithWords,
		})
	}
	return connect.NewResponse(&v1.ListDevicesResponse{Devices: listed}), nil
}

func serveLinkCall(err error) (v1.ErrorCode, string, error) {
	if err == nil {
		return v1.ErrorCode_ERROR_CODE_UNSPECIFIED, "", nil
	}
	code, detail, served := getLinkRefusal(err)
	if !served {
		return v1.ErrorCode_ERROR_CODE_UNSPECIFIED, "", connect.NewError(connect.CodeInternal, err)
	}
	return code, detail, nil
}

func getLinkRefusal(err error) (v1.ErrorCode, string, bool) {
	code, served := getErrorCode(err)
	return code, "", served
}

func getLinkErrorCode(err error) (v1.ErrorCode, bool) {
	refusals := []struct {
		target error
		code   v1.ErrorCode
	}{
		{identitydomain.ErrLinkActive, v1.ErrorCode_ERROR_CODE_LINK_ACTIVE},
		{identitydomain.ErrNoLink, v1.ErrorCode_ERROR_CODE_NO_LINK},
		{identitydomain.ErrLinkText, v1.ErrorCode_ERROR_CODE_LINK_TEXT_INVALID},
		{identitydomain.ErrLastDevice, v1.ErrorCode_ERROR_CODE_LAST_DEVICE},
		{identitydomain.ErrRevokeRaced, v1.ErrorCode_ERROR_CODE_REVOKE_RACED},
		{identitydomain.ErrOwnDevice, v1.ErrorCode_ERROR_CODE_NOT_ALLOWED_THIS_DEVICE},
		{identitydomain.ErrNoIdentity, v1.ErrorCode_ERROR_CODE_NO_IDENTITY},
		{identitydomain.ErrDeviceRevoked, v1.ErrorCode_ERROR_CODE_DEVICE_REVOKED},
		{identitydomain.ErrUnknownDevice, v1.ErrorCode_ERROR_CODE_NOT_FOUND},
	}
	for _, refusal := range refusals {
		if errors.Is(err, refusal.target) {
			return refusal.code, true
		}
	}
	return v1.ErrorCode_ERROR_CODE_UNSPECIFIED, false
}

func readLinkRole(role v1.LinkRole) identitydomain.LinkRole {
	if role == v1.LinkRole_LINK_ROLE_HOST {
		return identitydomain.LinkRoleHost
	}
	return identitydomain.LinkRoleJoiner
}

func readLinkMode(mode v1.LinkMode) identitydomain.LinkMode {
	if mode == v1.LinkMode_LINK_MODE_SCAN {
		return identitydomain.LinkModeScan
	}
	return identitydomain.LinkModeShow
}

func writeLink(link identitydomain.Link) *v1.LinkInfo {
	return &v1.LinkInfo{
		Phase:              writeLinkPhase(link.Phase),
		Mode:               writeLinkMode(link.Mode),
		Role:               writeLinkRole(link.Role),
		QrText:             link.QRText,
		PeerName:           link.PeerName,
		PeerFingerprint:    link.PeerFingerprint,
		AccountFingerprint: link.AccountFingerprint,
		Reason:             writeLinkReason(link.Reason),
		DeviceName:         link.DeviceName,
		DeviceFingerprint:  link.DeviceFingerprint,
	}
}

func writeLinkRole(role identitydomain.LinkRole) v1.LinkRole {
	if role == identitydomain.LinkRoleHost {
		return v1.LinkRole_LINK_ROLE_HOST
	}
	return v1.LinkRole_LINK_ROLE_JOINER
}

func writeLinkMode(mode identitydomain.LinkMode) v1.LinkMode {
	if mode == identitydomain.LinkModeScan {
		return v1.LinkMode_LINK_MODE_SCAN
	}
	return v1.LinkMode_LINK_MODE_SHOW
}

func writeLinkPhase(phase identitydomain.LinkPhase) v1.LinkPhase {
	phases := map[identitydomain.LinkPhase]v1.LinkPhase{
		identitydomain.LinkPhaseWaitingForChannel: v1.LinkPhase_LINK_PHASE_WAITING_FOR_CHANNEL,
		identitydomain.LinkPhaseWaitingForPeer:    v1.LinkPhase_LINK_PHASE_WAITING_FOR_PEER,
		identitydomain.LinkPhaseConfirmPeer:       v1.LinkPhase_LINK_PHASE_CONFIRM_PEER,
		identitydomain.LinkPhaseWaitingForAccept:  v1.LinkPhase_LINK_PHASE_WAITING_FOR_ACCEPT,
		identitydomain.LinkPhasePublishing:        v1.LinkPhase_LINK_PHASE_PUBLISHING,
		identitydomain.LinkPhaseConfirmAccount:    v1.LinkPhase_LINK_PHASE_CONFIRM_ACCOUNT,
		identitydomain.LinkPhaseLinked:            v1.LinkPhase_LINK_PHASE_LINKED,
		identitydomain.LinkPhaseFailed:            v1.LinkPhase_LINK_PHASE_FAILED,
	}
	return phases[phase]
}

func writeLinkReason(reason identitydomain.LinkReason) v1.LinkReason {
	reasons := map[identitydomain.LinkReason]v1.LinkReason{
		identitydomain.LinkReasonDeclined:          v1.LinkReason_LINK_REASON_DECLINED,
		identitydomain.LinkReasonDeviceHasIdentity: v1.LinkReason_LINK_REASON_DEVICE_HAS_IDENTITY,
		identitydomain.LinkReasonStaleChain:        v1.LinkReason_LINK_REASON_STALE_CHAIN,
		identitydomain.LinkReasonCanceled:          v1.LinkReason_LINK_REASON_CANCELED,
		identitydomain.LinkReasonExpired:           v1.LinkReason_LINK_REASON_EXPIRED,
		identitydomain.LinkReasonInvalid:           v1.LinkReason_LINK_REASON_INVALID,
	}
	return reasons[reason]
}

func getRemovalCode(removal identitydomain.DeviceRemoval) v1.DeviceRemoval {
	switch removal {
	case identitydomain.RemovalNone:
		return v1.DeviceRemoval_DEVICE_REMOVAL_UNSPECIFIED
	case identitydomain.RemovalPending:
		return v1.DeviceRemoval_DEVICE_REMOVAL_PENDING
	case identitydomain.RemovalSignedOut:
		return v1.DeviceRemoval_DEVICE_REMOVAL_SIGNED_OUT
	case identitydomain.RemovalHeld:
		return v1.DeviceRemoval_DEVICE_REMOVAL_HELD
	case identitydomain.RemovalFailed:
		return v1.DeviceRemoval_DEVICE_REMOVAL_FAILED
	}
	return v1.DeviceRemoval_DEVICE_REMOVAL_UNSPECIFIED
}
