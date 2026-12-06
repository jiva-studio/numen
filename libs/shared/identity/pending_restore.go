package identity

import (
	"encoding/binary"
	"fmt"
	"math"

	"github.com/jiva-studio/numen/libs/shared/netaddr/checkedint"
)

const pendingRestoreVersion = 0x01

// PendingRestore is what a device keeps of a restore until the sync server has answered: the secret of the recovery words, the key of this device
// and the chain mark of the recovery kit, which is zero when the person gave none. It holds no chain and no account key.
type PendingRestore struct {
	Secret RecoverySecret
	Device DeviceKey
	Mark   Mark
}

func (p PendingRestore) Bytes() []byte {
	out := []byte{pendingRestoreVersion}
	out = append(out, p.Secret.bytes[:]...)
	out = append(out, p.Device.seed[:]...)
	out = binary.AppendUvarint(out, checkedint.ClampUint64(p.Mark.Length))
	return append(out, p.Mark.Head[:]...)
}

func ParsePendingRestore(b []byte) (PendingRestore, error) {
	r := reader{b: b}
	if version := r.byte(); r.err == nil && version != pendingRestoreVersion {
		return PendingRestore{}, fmt.Errorf("%w: pending restore version %d", ErrUnsupportedVersion, version)
	}
	var secret RecoverySecret
	copy(secret.bytes[:], r.take(secretSize))
	var seed [32]byte
	copy(seed[:], r.take(len(seed)))
	length := r.uvarint()
	head := r.take(markHeadSize)
	if r.err != nil {
		return PendingRestore{}, r.err
	}
	if !r.done() {
		return PendingRestore{}, fmt.Errorf("%w: bytes after the pending restore", ErrMalformed)
	}
	if length > math.MaxInt32 {
		return PendingRestore{}, fmt.Errorf("%w: the chain mark is longer than a chain can be", ErrMalformed)
	}
	device, err := newDeviceKey(seed)
	if err != nil {
		return PendingRestore{}, err
	}
	mark := Mark{Length: int(length)}
	copy(mark.Head[:], head)
	return PendingRestore{Secret: secret, Device: device, Mark: mark}, nil
}
