package sound

import (
	"encoding/binary"
	"fmt"
	"io"
	"math"
)

// The sample encodings of a WAV file, and the tag that puts the encoding into the extended header.
const (
	wavInteger  = 1
	wavFloating = 3
	wavExtended = 0xFFFE
)

// blockMoments is how many moments of a recording are decoded at a time.
const blockMoments = 4096

func isWAV(raw []byte) bool {
	return len(raw) >= 12 && string(raw[:4]) == "RIFF" && string(raw[8:12]) == "WAVE"
}

type wavFormat struct {
	encoding int
	channels int
	rate     int
	bits     int
}

type wavDecoder struct {
	format  wavFormat
	samples []byte
	block   []float32
}

func openWAV(raw []byte) (*Stream, error) {
	format, samples, err := parseWAV(raw)
	if err != nil {
		return nil, err
	}
	moment := format.channels * format.bits / 8
	return newStream(&wavDecoder{format: format, samples: samples, block: make([]float32, blockMoments)},
		format.rate, getMillis(len(samples)/moment, format.rate))
}

func parseWAV(raw []byte) (wavFormat, []byte, error) {
	var format wavFormat
	var samples []byte
	for pos := 12; pos+8 <= len(raw); {
		kind := string(raw[pos : pos+4])
		size := int(binary.LittleEndian.Uint32(raw[pos+4:]))
		pos += 8
		if size > len(raw)-pos {
			// A recorder that was stopped, or that streams, leaves a size the file does not have.
			size = len(raw) - pos
		}
		body := raw[pos : pos+size]
		pos += size + size%2
		switch kind {
		case "fmt ":
			if size < 16 {
				return format, nil, fmt.Errorf("%w: the WAV header is %d bytes", ErrDamaged, size)
			}
			format = readWAVFormat(body)
		case "data":
			samples = body
		}
	}
	if !format.isReadable() {
		return format, nil, fmt.Errorf("%w: WAV with the encoding %d, %d channels, %d bits and %d hertz",
			ErrDamaged, format.encoding, format.channels, format.bits, format.rate)
	}
	return format, samples, nil
}

func readWAVFormat(body []byte) wavFormat {
	format := wavFormat{
		encoding: int(binary.LittleEndian.Uint16(body)), channels: int(binary.LittleEndian.Uint16(body[2:])),
		rate: int(binary.LittleEndian.Uint32(body[4:])), bits: int(binary.LittleEndian.Uint16(body[14:])),
	}
	if format.encoding == wavExtended && len(body) >= 26 {
		format.encoding = int(binary.LittleEndian.Uint16(body[24:]))
	}
	return format
}

func (f wavFormat) isReadable() bool {
	if f.channels <= 0 || f.rate <= 0 {
		return false
	}
	switch f.encoding {
	case wavInteger:
		return f.bits == 8 || f.bits == 16 || f.bits == 24 || f.bits == 32
	case wavFloating:
		return f.bits == 32 || f.bits == 64
	}
	return false
}

func (d *wavDecoder) decode() ([]float32, error) {
	width := d.format.bits / 8
	moment := d.format.channels * width
	count := min(len(d.samples)/moment, blockMoments)
	if count == 0 {
		return nil, io.EOF
	}
	block := d.block[:count]
	for i := range block {
		var sum float32
		for channel := range d.format.channels {
			sum += d.format.readSample(d.samples[i*moment+channel*width:])
		}
		block[i] = sum / float32(d.format.channels)
	}
	d.samples = d.samples[count*moment:]
	return block, nil
}

func (f wavFormat) readSample(raw []byte) float32 {
	switch {
	case f.encoding == wavFloating && f.bits == 32:
		return math.Float32frombits(binary.LittleEndian.Uint32(raw))
	case f.encoding == wavFloating:
		return float32(math.Float64frombits(binary.LittleEndian.Uint64(raw)))
	case f.bits == 8:
		// Samples of 8 bits have no sign: silence is the middle of their range.
		return (float32(raw[0]) - 128) / 128
	case f.bits == 16:
		return readInt16(raw)
	case f.bits == 24:
		return float32(int(raw[0])|int(raw[1])<<8|int(int8(raw[2]))<<16) / (1 << 23) //nolint:gosec // the sign is in the high byte
	}
	return float32(int32(binary.LittleEndian.Uint32(raw))) / (1 << 31) //nolint:gosec // the sample has a sign
}
