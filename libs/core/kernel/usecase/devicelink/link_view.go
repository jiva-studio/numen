package devicelink

import identitydomain "github.com/jiva-studio/numen/libs/core/kernel/domain/identity"

func (l *pendingLink) setOwnIdentity(me identitydomain.Identity) {
	l.progress.DeviceName = me.DeviceName
	l.progress.DeviceFingerprint = me.DeviceFingerprint
	l.progress.AccountFingerprint = me.AccountFingerprint
}
