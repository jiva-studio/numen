package devicelink

import (
	"bytes"
	"context"
	"maps"

	identitydomain "github.com/jiva-studio/numen/libs/core/kernel/domain/identity"
	identitylib "github.com/jiva-studio/numen/libs/shared/identity"
)

// PutRevokeBoundaries keeps the answer of a plugin to the pending revoke and signs the revoke again with the boundaries of every answer.
type PutRevokeBoundaries struct {
	revokes    revokeHold
	revocation revocation
}

// NewPutRevokeBoundaries returns the use case that takes the answer of a plugin to the pending revoke.
func NewPutRevokeBoundaries(d Deps) *PutRevokeBoundaries {
	return &PutRevokeBoundaries{revokes: d.revokes, revocation: d.getRevocation()}
}

// Execute keeps the answer of the plugin pluginID to the pending revoke of the device, in place of an earlier answer of the same
// plugin: the heads of the logs it keeps that hold an entry of the device, or a decline. The revoke is signed again with the
// boundaries of every answer, one per log, and the chain to publish is returned, which replaces the pending one. An answer with
// boundaries ends a hold. It returns ErrNoPendingRevoke when no revoke of the device waits for the server.
func (u *PutRevokeBoundaries) Execute(
	ctx context.Context, pluginID string, device []byte, boundaries []identitylib.LogPosition, isDeclined bool,
) ([]byte, error) {
	store, release := u.revokes.hold()
	defer release()
	pending := store.revoke
	if pending == nil || !bytes.Equal(pending.device, device) {
		return nil, identitydomain.ErrNoPendingRevoke
	}
	state, err := u.revocation.record.ReadState(ctx)
	if err != nil {
		return nil, err
	}
	keys, err := state.OpenAccountKeys()
	if err != nil {
		return nil, err
	}
	answers := make(map[string]revokeAnswer, len(pending.answers)+1)
	maps.Copy(answers, pending.answers)
	answers[pluginID] = revokeAnswer{boundaries: boundaries, isDeclined: isDeclined}
	chain, err := u.revocation.revokeWith(state, keys, device, mergeBoundaries(answers))
	if err != nil {
		return nil, err
	}
	pending.chain, pending.answers = chain, answers
	if !isDeclined {
		pending.endHold()
	}
	store.notifyLocked()
	return chain.Bytes(), nil
}
