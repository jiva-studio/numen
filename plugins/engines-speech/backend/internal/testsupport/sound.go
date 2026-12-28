package testsupport

import (
	"encoding/binary"
	"math"
)

// EncodeWAV returns a WAV file of one channel of 16 bits with a tone of the length.
func EncodeWAV(rate, millis uint32) string {
	count := rate * millis / 1000
	size := 2 * count
	out := []byte("RIFF")
	out = binary.LittleEndian.AppendUint32(out, 36+size)
	out = append(out, "WAVEfmt "...)
	out = binary.LittleEndian.AppendUint32(out, 16)
	out = binary.LittleEndian.AppendUint16(out, 1)
	out = binary.LittleEndian.AppendUint16(out, 1)
	out = binary.LittleEndian.AppendUint32(out, rate)
	out = binary.LittleEndian.AppendUint32(out, 2*rate)
	out = binary.LittleEndian.AppendUint16(out, 2)
	out = binary.LittleEndian.AppendUint16(out, 16)
	out = append(out, "data"...)
	out = binary.LittleEndian.AppendUint32(out, size)
	for i := range count {
		out = AppendSample(out, int16(8000*math.Sin(2*math.Pi*440*float64(i)/float64(rate))))
	}
	return string(out)
}

// AppendSample appends a sample of 16 bits, the low byte first.
func AppendSample(to []byte, sample int16) []byte {
	bits := int(sample)
	if bits < 0 {
		bits += 1 << 16
	}
	return append(to, byte(bits&0xFF), byte(bits>>8&0xFF))
}
