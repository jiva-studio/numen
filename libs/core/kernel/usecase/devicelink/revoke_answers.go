package devicelink

import (
	"bytes"
	"maps"
	"slices"

	identitydomain "github.com/jiva-studio/numen/libs/core/kernel/domain/identity"
	identitylib "github.com/jiva-studio/numen/libs/shared/identity"
)

// RevokeAnswerers lists the enabled plugins that answer a pending revoke with the boundaries of the logs of the account they keep:
// those with the permission identity:revoke.
type RevokeAnswerers interface {
	ListRevokeAnswerers() []string
}

type noAnswerers struct{}

func (noAnswerers) ListRevokeAnswerers() []string { return nil }

func (p *pendingRevoke) isAnsweredBy(required []string) bool {
	for _, pluginID := range required {
		if _, isAnswered := p.answers[pluginID]; !isAnswered {
			return false
		}
	}
	return true
}

func (p *pendingRevoke) isBounded() bool {
	for _, answer := range p.answers {
		if !answer.isDeclined {
			return true
		}
	}
	return false
}

// mergeBoundaries returns the boundaries of every answer, one per log: where two plugins name the same log, the later entry.
func mergeBoundaries(answers map[string]revokeAnswer) []identitylib.LogPosition {
	byLog := make(map[string]identitylib.LogPosition)
	for _, answer := range answers {
		for _, boundary := range answer.boundaries {
			if known, isKnown := byLog[string(boundary.Log)]; !isKnown || boundary.Version > known.Version {
				byLog[string(boundary.Log)] = boundary
			}
		}
	}
	merged := slices.Collect(maps.Values(byLog))
	slices.SortFunc(merged, func(a, b identitylib.LogPosition) int { return bytes.Compare(a.Log, b.Log) })
	return merged
}

func (p *pendingRevoke) getProgress() identitydomain.RevokeProgress {
	switch {
	case p.isHeld:
		return identitydomain.RevokeHeld
	case p.isSignedOut:
		return identitydomain.RevokeSignedOut
	}
	return 0
}

func (p *pendingRevoke) getRemoval() identitydomain.DeviceRemoval {
	switch {
	case p.isHeld:
		return identitydomain.RemovalHeld
	case p.isSignedOut:
		return identitydomain.RemovalSignedOut
	}
	return identitydomain.RemovalPending
}

// failRevokeLocked ends the pending revoke and keeps the reason for the list of devices, where the device stays.
func (s *linkStore) failRevokeLocked(reason string) {
	s.failures[string(s.revoke.device)] = reason
	s.revoke = nil
	s.bumpLocked()
}
