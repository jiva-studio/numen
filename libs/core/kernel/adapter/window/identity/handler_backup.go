package identity

import (
	"context"

	"connectrpc.com/connect"

	identitydomain "github.com/jiva-studio/numen/libs/core/kernel/domain/identity"
	"github.com/jiva-studio/numen/libs/shared/netaddr/checkedint"
	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
)

// GetRecoveryWords returns the words this device keeps until the backup, after the check of the system.
func (h *Handler) GetRecoveryWords(
	ctx context.Context,
	_ *connect.Request[v1.GetRecoveryWordsRequest],
) (*connect.Response[v1.GetRecoveryWordsResponse], error) {
	words, err := h.identity.Backup.GetWords(ctx)
	if err != nil {
		code, served := getErrorCode(err)
		if !served {
			return nil, newInternalError(err)
		}
		return connect.NewResponse(&v1.GetRecoveryWordsResponse{Error: code, Detail: getDetail(err)}), nil
	}
	return connect.NewResponse(&v1.GetRecoveryWordsResponse{Words: words}), nil
}

// ConfirmRecoveryWords makes the backup when the three words are right.
func (h *Handler) ConfirmRecoveryWords(
	ctx context.Context,
	r *connect.Request[v1.ConfirmRecoveryWordsRequest],
) (*connect.Response[v1.ConfirmRecoveryWordsResponse], error) {
	answers := make([]identitydomain.WordAnswer, len(r.Msg.GetAnswers()))
	for i, answer := range r.Msg.GetAnswers() {
		answers[i] = identitydomain.WordAnswer{Position: checkedint.ClampUint64ToInt(uint64(answer.GetPosition())), Word: answer.GetWord()}
	}
	if err := h.identity.Backup.ConfirmWords(ctx, answers); err != nil {
		code, served := getErrorCode(err)
		if !served {
			return nil, newInternalError(err)
		}
		return connect.NewResponse(&v1.ConfirmRecoveryWordsResponse{Error: code, Detail: getDetail(err)}), nil
	}
	return connect.NewResponse(&v1.ConfirmRecoveryWordsResponse{}), nil
}
