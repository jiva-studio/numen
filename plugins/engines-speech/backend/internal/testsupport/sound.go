package testsupport

import (
	"encoding/binary"
	"math"
)

// EncodeWAV returns a WAV file of one channel of 16 bits with a tone of the length.
func EncodeWAV(rate, millis int) string {
	count := rate * millis / 1000
	body := make([]byte, 0, 2*count)
	for i := range count {
		value := int16(8000 * math.Sin(2*math.Pi*440*float64(i)/float64(rate)))
		body = binary.LittleEndian.AppendUint16(body, uint16(value)) //nolint:gosec // the bits of the sample
	}
	out := []byte("RIFF")
	out = binary.LittleEndian.AppendUint32(out, uint32(36+len(body))) //nolint:gosec // a short sound
	out = append(out, "WAVEfmt "...)
	out = binary.LittleEndian.AppendUint32(out, 16)
	out = binary.LittleEndian.AppendUint16(out, 1)
	out = binary.LittleEndian.AppendUint16(out, 1)
	out = binary.LittleEndian.AppendUint32(out, uint32(rate))   //nolint:gosec // a sampling rate
	out = binary.LittleEndian.AppendUint32(out, uint32(2*rate)) //nolint:gosec // a sampling rate
	out = binary.LittleEndian.AppendUint16(out, 2)
	out = binary.LittleEndian.AppendUint16(out, 16)
	out = append(out, "data"...)
	out = binary.LittleEndian.AppendUint32(out, uint32(len(body))) //nolint:gosec // a short sound
	return string(append(out, body...))
}
