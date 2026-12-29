package devicelink

import (
	"bytes"
	"maps"
	"slices"

	identitydomain "github.com/jiva-studio/numen/libs/core/kernel/domain/identity"
	identitylib "github.com/jiva-studio/numen/libs/shared/identity"
)

// removalList is the removals asked for on the device whose key is owner: the revokes that wait for the server in the order they go
// out, and the reason of each revoke that ended without the server taking it by the key of its device.
type removalList struct {
	owner    []byte
	pending  []*pendingRevoke
	failures map[string]string
}

func newRemovalList() removalList { return removalList{failures: map[string]string{}} }

func restoreRemovalList(kept identitydomain.WaitingRemovals) removalList {
	list := newRemovalList()
	list.owner = kept.Device
	for _, removal := range kept.Removals {
		if removal.Progress == identitydomain.RevokeFailed {
			list.failures[string(removal.Device)] = removal.FailureReason
			continue
		}
		list.pending = append(list.pending, &pendingRevoke{device: removal.Device, progress: removal.Progress})
	}
	return list
}

func (l *removalList) clone() removalList {
	return removalList{owner: l.owner, pending: slices.Clone(l.pending), failures: maps.Clone(l.failures)}
}

func (l *removalList) find(device []byte) *pendingRevoke {
	at := slices.IndexFunc(l.pending, func(one *pendingRevoke) bool { return bytes.Equal(one.device, device) })
	if at < 0 {
		return nil
	}
	return l.pending[at]
}

func (l *removalList) getNext() *pendingRevoke {
	if len(l.pending) == 0 {
		return nil
	}
	// The first revoke stays the one the plugins work on until it ends or is held, so an answer never meets another revoke.
	if ready := slices.IndexFunc(l.pending, func(one *pendingRevoke) bool { return !one.isHeld() }); l.pending[0].isHeld() && ready > 0 {
		next := l.pending[ready]
		l.pending = slices.Insert(slices.Delete(l.pending, ready, ready+1), 0, next)
	}
	return l.pending[0]
}

func (l *removalList) add(revoke *pendingRevoke) {
	l.remove(revoke.device)
	delete(l.failures, string(revoke.device))
	l.pending = append(l.pending, revoke)
}

func (l *removalList) remove(device []byte) {
	l.pending = slices.DeleteFunc(l.pending, func(one *pendingRevoke) bool { return bytes.Equal(one.device, device) })
}

func (l *removalList) fail(device []byte, reason string) {
	l.failures[string(device)] = reason
	l.remove(device)
}

func (l *removalList) dropInactive(roster identitylib.Roster) bool {
	maps.DeleteFunc(l.failures, func(device, _ string) bool { return !roster.IsActive([]byte(device)) })
	count := len(l.pending)
	l.pending = slices.DeleteFunc(l.pending, func(one *pendingRevoke) bool { return !roster.IsActive(one.device) })
	return len(l.pending) != count
}

func (l *removalList) getRemoval(owner, device []byte) (identitydomain.DeviceRemoval, string) {
	if !bytes.Equal(l.owner, owner) {
		return identitydomain.RemovalNone, ""
	}
	if pending := l.find(device); pending != nil {
		return pending.getRemoval(), ""
	}
	if reason, isFailed := l.failures[string(device)]; isFailed {
		return identitydomain.RemovalFailed, reason
	}
	return identitydomain.RemovalNone, ""
}

func (l *removalList) encode() string {
	if len(l.pending)+len(l.failures) == 0 {
		return ""
	}
	kept := identitydomain.WaitingRemovals{Device: l.owner}
	for _, one := range l.pending {
		kept.Removals = append(kept.Removals, identitydomain.WaitingRemoval{Device: one.device, Progress: one.progress})
	}
	for _, device := range slices.Sorted(maps.Keys(l.failures)) {
		kept.Removals = append(kept.Removals, identitydomain.WaitingRemoval{
			Device: []byte(device), Progress: identitydomain.RevokeFailed, FailureReason: l.failures[device],
		})
	}
	return kept.Encode()
}
