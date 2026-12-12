// Package sound decodes WAV, FLAC, MP3 and M4A recordings into samples.
package sound

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"slices"

	"github.com/hajimehoshi/go-mp3"
	"github.com/mewkiz/flac"
	"github.com/tphakala/go-m4a"
	"github.com/tphakala/go-m4a/aacm4a"

	"github.com/jiva-studio/numen/libs/shared/netaddr/checkedint"
	"github.com/jiva-studio/numen/plugins/engines-transcription/backend/internal/adapter/engine/signal"
)

// The first bytes of each container this reads.
const (
	riff = "RIFF"
	wave = "WAVE"
	fLaC = "fLaC"
	id3  = "ID3"
	ftyp = "ftyp"
)

// GetDuration is how long a recording is, in milliseconds, out of its header
// alone.
func GetDuration(raw []byte) (ms int, err error) {
	switch {
	case isWav(raw):
		found, err := parseWav(raw)
		if err != nil {
			return 0, err
		}
		return signal.GetMillis(len(found.samples)/(found.channels*found.bits/8), found.rate), nil

	case bytes.HasPrefix(raw, []byte(fLaC)):
		stream, err := flac.New(bytes.NewReader(raw))
		if err != nil {
			return 0, fmt.Errorf("the flac recording: %w", err)
		}
		defer func() { err = errors.Join(err, stream.Close()) }()
		return signal.GetMillis(checkedint.ClampUint64ToInt(stream.Info.NSamples), int(stream.Info.SampleRate)), nil

	case isMP3(raw):
		decoder, err := mp3.NewDecoder(bytes.NewReader(raw))
		if err != nil {
			return 0, fmt.Errorf("the mp3 recording: %w", err)
		}
		// Every mp3 comes out as two channels of sixteen bits, whatever it was
		// recorded as.
		return signal.GetMillis(int(decoder.Length()/4), decoder.SampleRate()), nil

	case isM4A(raw):
		return getM4ADuration(raw)
	}
	return 0, errNoContainer
}

var errNoContainer = errors.New("the recording is in no container this reads: wav, mp3, flac and m4a are")

// Read is a whole recording as one channel of floating point, at whatever
// rate it was recorded at.
func Read(raw []byte) ([]float32, int, error) {
	switch {
	case isWav(raw):
		found, err := parseWav(raw)
		if err != nil {
			return nil, 0, err
		}
		sound, err := found.readSound()
		if err != nil {
			return nil, 0, err
		}
		return mixToMono(sound, found.channels), found.rate, nil

	case bytes.HasPrefix(raw, []byte(fLaC)):
		return decodeFlac(raw)

	case isMP3(raw):
		return decodeMP3(raw)

	case isM4A(raw):
		return decodeM4A(raw)
	}
	return nil, 0, errNoContainer
}

func isWav(raw []byte) bool {
	return len(raw) >= 12 && bytes.HasPrefix(raw, []byte(riff)) && string(raw[8:12]) == wave
}

func isMP3(raw []byte) bool {
	if bytes.HasPrefix(raw, []byte(id3)) {
		return true
	}
	return len(raw) >= 2 && raw[0] == 0xFF && raw[1]&0xE0 == 0xE0
}

func isM4A(raw []byte) bool {
	return len(raw) >= 8 && string(raw[4:8]) == ftyp
}

// riffWave is the header fields of a wav file and the bytes of its samples.
type riffWave struct {
	format   int
	channels int
	rate     int
	bits     int
	samples  []byte
}

// The two sample encodings of a wav file, and the format tag that defers the
// encoding to the extended header further on.
const (
	wavInteger  = 1
	wavFloating = 3
	wavExtended = 0xFFFE
)

func parseWav(raw []byte) (riffWave, error) {
	var out riffWave
	var observed bool
	for pos := 12; pos+8 <= len(raw); {
		kind := string(raw[pos : pos+4])
		size := int(binary.LittleEndian.Uint32(raw[pos+4 : pos+8]))
		pos += 8
		// gomutants:disable-next-line CONDITIONALS_BOUNDARY reason="clamping size to len(raw)-pos is a no-op when pos+size equals len(raw)"
		if size < 0 || pos+size > len(raw) {
			size = len(raw) - pos
		}
		body := raw[pos : pos+size : pos+size]
		pos += size
		if size%2 == 1 {
			pos++
		}

		switch kind {
		case "fmt ":
			if err := readWaveFormat(&out, body); err != nil {
				return riffWave{}, err
			}
			observed = true
		case "data":
			out.samples = body
		}
	}
	if !observed {
		return riffWave{}, fmt.Errorf("the wav recording has no header")
	}
	// A sample narrower than a byte is a compressed container with a wav
	// header, which this reads none of.
	if out.channels <= 0 || out.rate <= 0 || out.bits < 8 {
		return riffWave{}, fmt.Errorf("the wav recording is %d channels of %d bits at %d hertz",
			out.channels, out.bits, out.rate)
	}
	return out, nil
}

func readWaveFormat(w *riffWave, body []byte) error {
	if len(body) < 16 {
		return fmt.Errorf("the wav recording's header is %d bytes", len(body))
	}
	w.format = int(binary.LittleEndian.Uint16(body[0:2]))
	w.channels = int(binary.LittleEndian.Uint16(body[2:4]))
	w.rate = int(binary.LittleEndian.Uint32(body[4:8]))
	w.bits = int(binary.LittleEndian.Uint16(body[14:16]))
	// An extended header declares the actual sample format in its tail; the first
	// two bytes then hold only a marker for the extension.
	if w.format == wavExtended && len(body) >= 26 {
		w.format = int(binary.LittleEndian.Uint16(body[24:26]))
	}
	return nil
}

func (w riffWave) readSound() ([]float32, error) {
	width := w.bits / 8
	if width == 0 {
		return nil, fmt.Errorf("the wav recording is %d bits a sample", w.bits)
	}
	count := len(w.samples) / width
	out := make([]float32, count)
	// gomutants:disable-next-line INTEGER_DECREMENT,INTEGER_INCREMENT,BRANCH_IF reason="fast-path 16-bit decoder produces identical samples to the general readSample loop"
	if w.format == wavInteger && w.bits == 16 {
		readInt16(out, w.samples[:count*2])
		return out, nil
	}
	for i := range count {
		value, err := w.readSample(w.samples[i*width : (i+1)*width])
		if err != nil {
			return nil, err
		}
		out[i] = value
	}
	return out, nil
}

func (w riffWave) readSample(raw []byte) (float32, error) {
	switch {
	case w.format == wavFloating && w.bits == 32:
		return math.Float32frombits(binary.LittleEndian.Uint32(raw)), nil
	case w.format == wavFloating && w.bits == 64:
		return float32(math.Float64frombits(binary.LittleEndian.Uint64(raw))), nil
	case w.format == wavInteger && w.bits == 8:
		// Eight bit samples are written without a sign, silence in the
		// middle of their range.
		return (float32(raw[0]) - 128) / 128, nil
	case w.format == wavInteger && w.bits <= 32:
		return float32(readSignedSample(raw)) / float32(int64(1)<<(w.bits-1)), nil
	default:
		return 0, fmt.Errorf("the wav recording writes its samples as %d of %d bits", w.format, w.bits)
	}
}

func signExtend16(v uint16) int {
	return (int(v) ^ 0x8000) - 0x8000
}

func readInt16(out []float32, raw []byte) {
	const scale = 1.0 / 32768
	i := 0
	// gomutants:disable-next-line LOOP_CONDITION,CONDITIONALS_BOUNDARY,INTEGER_DECREMENT,INTEGER_INCREMENT reason="unrolled 4-sample loop is equivalent to the scalar tail loop"
	for ; i+4 <= len(out); i += 4 {
		b := raw[i*2 : i*2+8 : i*2+8]
		out[i] = float32(signExtend16(uint16(b[0])|uint16(b[1])<<8)) * scale
		out[i+1] = float32(signExtend16(uint16(b[2])|uint16(b[3])<<8)) * scale
		out[i+2] = float32(signExtend16(uint16(b[4])|uint16(b[5])<<8)) * scale
		out[i+3] = float32(signExtend16(uint16(b[6])|uint16(b[7])<<8)) * scale
	}
	for ; i < len(out); i++ {
		out[i] = float32(signExtend16(binary.LittleEndian.Uint16(raw[i*2:]))) * scale
	}
}

func readSignedSample(raw []byte) int64 {
	var out int64
	for _, r := range slices.Backward(raw) {
		out = out<<8 | int64(r)
	}
	if raw[len(raw)-1]&0x80 != 0 {
		out -= int64(1) << (8 * len(raw))
	}
	return out
}

// The decoder writes an mp3 as two channels of sixteen bits, four bytes to a
// moment, and fromMP3 reads it in blocks of mp3BlockMoments of them.
const (
	mp3MomentBytes = 4
	// gomutants:disable-next-line INTEGER_DECREMENT,INTEGER_INCREMENT reason="decode buffer block size does not affect decoded output"
	mp3BlockMoments = 4096
)

func decodeMP3(raw []byte) ([]float32, int, error) {
	decoder, err := mp3.NewDecoder(bytes.NewReader(raw))
	if err != nil {
		return nil, 0, fmt.Errorf("the mp3 recording: %w", err)
	}
	// gomutants:disable-next-line INTEGER_DECREMENT,INTEGER_INCREMENT reason="initial slice capacity hint does not affect decoded samples"
	out := make([]float32, 0, max(decoder.Length()/mp3MomentBytes, 0))
	// gomutants:disable-next-line ARITHMETIC_BASE reason="smaller multiple-of-4 block buffer still decodes identical samples"
	block := make([]byte, mp3BlockMoments*mp3MomentBytes)
	for {
		read, err := io.ReadFull(decoder, block)
		for i := 0; i+mp3MomentBytes <= read; i += mp3MomentBytes {
			remaining := float32(signExtend16(binary.LittleEndian.Uint16(block[i:]))) / 32768
			right := float32(signExtend16(binary.LittleEndian.Uint16(block[i+2:]))) / 32768
			out = append(out, (remaining+right)/2)
		}
		if err == io.EOF || err == io.ErrUnexpectedEOF {
			break
		}
		// gomutants:disable-next-line BRANCH_IF reason="bytes.Reader after mp3.NewDecoder only yields nil, EOF, or ErrUnexpectedEOF"
		if err != nil {
			return nil, 0, fmt.Errorf("the mp3 recording: %w", err)
		}
	}
	return out, decoder.SampleRate(), nil
}

func decodeFlac(raw []byte) (samples []float32, rate int, err error) {
	stream, err := flac.New(bytes.NewReader(raw))
	if err != nil {
		return nil, 0, fmt.Errorf("the flac recording: %w", err)
	}
	defer func() { err = errors.Join(err, stream.Close()) }()

	channels := int(stream.Info.NChannels)
	full := float32(int64(1) << (stream.Info.BitsPerSample - 1))
	// The header's sample count is up to 2^36 and unchecked against the frames,
	// so it sizes the buffer no larger than the file.
	out := make([]float32, 0, min(stream.Info.NSamples, uint64(len(raw))))
	for {
		frame, err := stream.ParseNext()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, 0, fmt.Errorf("the flac recording: %w", err)
		}
		for i := range frame.Subframes[0].Samples {
			var sum float32
			for _, channel := range frame.Subframes {
				sum += float32(channel.Samples[i]) / full
			}
			out = append(out, sum/float32(channels))
		}
	}
	return out, int(stream.Info.SampleRate), nil
}

func mixToMono(interleaved []float32, channels int) []float32 {
	if channels <= 1 {
		return interleaved
	}
	out := interleaved[:len(interleaved)/channels]
	for i := range out {
		var sum float32
		for c := range channels {
			sum += interleaved[i*channels+c]
		}
		out[i] = sum / float32(channels)
	}
	return out
}

// An AAC frame holds 1024 moments of each channel.
const aacFrameMoments = 1024

func getM4ADuration(raw []byte) (int, error) {
	reader, err := m4a.NewReader(bytes.NewReader(raw))
	if err != nil {
		return 0, fmt.Errorf("the m4a recording: %w", err)
	}
	info := reader.Info()
	if info.Codec != m4a.CodecAACLC {
		return 0, fmt.Errorf("the m4a recording is %v, and only AAC is read", info.Codec)
	}
	return int(info.Duration.Milliseconds()), nil
}

// decodeM4A reads the AAC track of an m4a. The decoder writes every moment it
// decodes, so the encoder's priming before the start of the edit list and the
// padding after its duration are cut off here.
func decodeM4A(raw []byte) ([]float32, int, error) {
	decoder, info, err := aacm4a.NewDecoder(bytes.NewReader(raw))
	if err != nil {
		return nil, 0, fmt.Errorf("the m4a recording: %w", err)
	}
	format := decoder.Info()
	channels := max(format.Channels, 1)
	skip := info.EncoderDelay
	keep := math.MaxInt
	if info.Duration > 0 {
		keep = int(math.Round(info.Duration.Seconds() * float64(format.SampleRate)))
	}
	momentBytes := 2 * channels
	// gomutants:disable-next-line INTEGER_DECREMENT,INTEGER_INCREMENT,ARITHMETIC_BASE reason="initial slice capacity hint does not affect decoded samples"
	out := make([]float32, 0, min(info.FrameCount*aacFrameMoments, len(raw)))
	// gomutants:disable-next-line ARITHMETIC_BASE reason="any whole number of moments to a block decodes identical samples"
	block := make([]byte, mp3BlockMoments*momentBytes)
	for len(out) < keep {
		read, err := io.ReadFull(decoder, block)
		for i := 0; i+momentBytes <= read && len(out) < keep; i += momentBytes {
			if skip > 0 {
				skip--
				continue
			}
			var sum float32
			for c := range channels {
				sum += float32(signExtend16(binary.LittleEndian.Uint16(block[i+2*c:]))) / 32768
			}
			out = append(out, sum/float32(channels))
		}
		if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
			break
		}
		if err != nil {
			return nil, 0, fmt.Errorf("the m4a recording: %w", err)
		}
	}
	return out, format.SampleRate, nil
}
