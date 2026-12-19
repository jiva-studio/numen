package accounttest

import (
	"bytes"
	"context"
	"errors"
	"maps"
	"slices"

	"connectrpc.com/connect"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/account"
	"github.com/jiva-studio/numen/libs/shared/identity"
	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
)

var errNoRevoke = errors.New("no revoke is pending")

// SetRevokeAnswerers names the enabled plugins with the permission identity:revoke, which a pending revoke waits for: the plugin
// of the fake among them owes its answer, and the others answer through AnswerRevoke. Without any a revoke is ready at once.
func (f *Fake) SetRevokeAnswerers(pluginIDs ...string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.revokeAnswerers = slices.Clone(pluginIDs)
}

// AnswerRevoke answers the pending revoke as another plugin does: with the boundaries of the logs it keeps, or with a decline.
func (f *Fake) AnswerRevoke(pluginID string, boundaries []identity.LogPosition, isDeclined bool) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.link == nil || f.link.revoke == nil {
		return errNoRevoke
	}
	return f.answerRevokeLocked(pluginID, fakeAnswer{boundaries: slices.Clone(boundaries), isDeclined: isDeclined})
}

// ReadRevokeProgress returns how far the pending revoke went at the server, as the plugin told the host: held before signed out,
// and 0 for none or no revoke.
func (f *Fake) ReadRevokeProgress() account.RevokeProgress {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.link == nil || f.link.revoke == nil {
		return 0
	}
	switch pending := f.link.revoke; {
	case pending.isHeld:
		return account.RevokeHeld
	case pending.isSignedOut:
		return account.RevokeSignedOut
	}
	return 0
}

// IsRevokePending reports whether a revoke waits for the plugin to publish it.
func (f *Fake) IsRevokePending() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.link != nil && f.link.revoke != nil && f.link.pending != nil
}

// GetRevokeFailure returns the reason the plugin gave for a failed revoke of the device, empty for none.
func (f *Fake) GetRevokeFailure(device []byte) string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.revokeFailures[string(device)]
}

// GetStaleChainLength returns the length the plugin reported with PutChainStale, until a call of AdoptChain.
func (f *Fake) GetStaleChainLength() uint32 {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.staleLength
}

// SetStaleChainLength makes the host hold the length of a longer chain of the server, as another plugin reporting it does.
func (f *Fake) SetStaleChainLength(length uint32) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.staleLength = length
}

func (f *Fake) answerRevokeLocked(pluginID string, answer fakeAnswer) error {
	pending := f.link.revoke
	answers := maps.Clone(pending.answers)
	answers[pluginID] = answer
	if err := pending.sign(mergeBoundaries(answers)); err != nil {
		return err
	}
	pending.answers = answers
	pending.isHeld = pending.isHeld && answer.isDeclined
	f.putRevokeLocked()
	return nil
}

func (r *fakeRevoke) isAnsweredBy(required []string) bool {
	for _, pluginID := range required {
		if _, isAnswered := r.answers[pluginID]; !isAnswered {
			return false
		}
	}
	return true
}

func (r *fakeRevoke) isBounded() bool {
	for _, answer := range r.answers {
		if !answer.isDeclined {
			return true
		}
	}
	return false
}

func (r *fakeRevoke) getProgressCode() v1.RevokeProgress {
	switch {
	case r.isHeld:
		return v1.RevokeProgress_REVOKE_PROGRESS_HELD
	case r.isSignedOut:
		return v1.RevokeProgress_REVOKE_PROGRESS_SIGNED_OUT
	}
	return v1.RevokeProgress_REVOKE_PROGRESS_UNSPECIFIED
}

func mergeBoundaries(answers map[string]fakeAnswer) []identity.LogPosition {
	byLog := make(map[string]identity.LogPosition)
	for _, answer := range answers {
		for _, boundary := range answer.boundaries {
			if known, isKnown := byLog[string(boundary.Log)]; !isKnown || boundary.Version > known.Version {
				byLog[string(boundary.Log)] = boundary
			}
		}
	}
	merged := slices.Collect(maps.Values(byLog))
	slices.SortFunc(merged, func(a, b identity.LogPosition) int { return bytes.Compare(a.Log, b.Log) })
	return merged
}

func (s *service) PutRevokeProgress(
	_ context.Context, req *connect.Request[v1.PutRevokeProgressRequest],
) (*connect.Response[v1.PutRevokeProgressResponse], error) {
	f := s.fake
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.link == nil || f.link.revoke == nil || !bytes.Equal(f.link.revoke.device, req.Msg.GetDeviceSignKey()) {
		return connect.NewResponse(&v1.PutRevokeProgressResponse{Error: v1.ErrorCode_ERROR_CODE_NO_PENDING_REVOKE}), nil
	}
	pending := f.link.revoke
	switch req.Msg.GetProgress() {
	case v1.RevokeProgress_REVOKE_PROGRESS_SIGNED_OUT:
		pending.isSignedOut = true
	case v1.RevokeProgress_REVOKE_PROGRESS_HELD:
		pending.isHeld = true
	case v1.RevokeProgress_REVOKE_PROGRESS_BOUNDARY_STALE:
		pending.answers, pending.isHeld = map[string]fakeAnswer{}, false
	case v1.RevokeProgress_REVOKE_PROGRESS_FAILED:
		if f.revokeFailures == nil {
			f.revokeFailures = make(map[string]string)
		}
		f.revokeFailures[string(pending.device)] = req.Msg.GetDetail()
		f.link.pending, f.link.revoke = nil, nil
	default:
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("unknown revoke progress"))
	}
	f.link.bump()
	return connect.NewResponse(&v1.PutRevokeProgressResponse{}), nil
}

func (s *service) PutChainStale(_ context.Context, req *connect.Request[v1.PutChainStaleRequest]) (*connect.Response[v1.PutChainStaleResponse], error) {
	f := s.fake
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.record == nil {
		return connect.NewResponse(&v1.PutChainStaleResponse{Error: v1.ErrorCode_ERROR_CODE_NO_IDENTITY}), nil
	}
	if length := req.Msg.GetChainLength(); int(length) > f.record.Chain.Len() && length > f.staleLength {
		f.staleLength = length
	}
	return connect.NewResponse(&v1.PutChainStaleResponse{}), nil
}
