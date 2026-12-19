package identity

import (
	"encoding/binary"
	"fmt"
)

const recordVersion = 0x02

// Record is what one device keeps in its key store, written and deleted whole: the device seed, the account keys wrapped for it
// and, until the backup of the identity is made, the recovery words. Words is nil once the backup is made and on a device that
// joined the identity by a restore or a link. The chain is kept next to it in a file, see State.
type Record struct {
	Device  DeviceKey
	Wrapped WrappedAccountKeys
	Words   *RecoveryWords
}

func (r Record) Bytes() []byte {
	out := []byte{recordVersion}
	out = append(out, r.Device.seed[:]...)
	out = binary.AppendUvarint(out, uint64(len(r.Wrapped.sealed)))
	out = append(out, r.Wrapped.sealed...)
	if r.Words != nil {
		out = append(out, r.Words.entropy[:]...)
	}
	return out
}

func ParseRecord(b []byte) (Record, error) {
	r := reader{b: b}
	if version := r.byte(); r.err == nil && version != recordVersion {
		return Record{}, fmt.Errorf("%w: record version %d", ErrUnsupportedVersion, version)
	}
	var seed [32]byte
	copy(seed[:], r.take(32))
	sealed := r.sized()
	words := readKeptWords(&r)
	if r.err != nil {
		return Record{}, r.err
	}
	if !r.done() {
		return Record{}, fmt.Errorf("%w: bytes after the record", ErrMalformed)
	}
	device, err := newDeviceKey(seed)
	if err != nil {
		return Record{}, err
	}
	wrapped, err := ParseWrappedAccountKeys(sealed)
	if err != nil {
		return Record{}, err
	}
	if _, err := device.UnwrapAccountKeys(wrapped); err != nil {
		return Record{}, fmt.Errorf("%w: the wrapped account keys do not open for the device: %w", ErrMalformed, err)
	}
	return Record{Device: device, Wrapped: wrapped, Words: words}, nil
}

func readKeptWords(r *reader) *RecoveryWords {
	if r.err != nil || len(r.b) != entropySize {
		return nil
	}
	var words RecoveryWords
	copy(words.entropy[:], r.take(entropySize))
	return &words
}
