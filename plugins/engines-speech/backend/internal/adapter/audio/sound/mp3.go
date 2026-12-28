package sound

import (
	"bytes"
	"errors"
	"fmt"
	"io"

	"github.com/hajimehoshi/go-mp3"
)

// The decoder writes every MP3 as two channels of 16 bits.
const (
	mp3Channels    = 2
	mp3MomentBytes = 2 * mp3Channels
)

func isMP3(raw []byte) bool {
	return bytes.HasPrefix(raw, []byte("ID3")) || len(raw) >= 2 && raw[0] == 0xFF && raw[1]&0xE0 == 0xE0
}

func openMP3(raw []byte) (*Stream, error) {
	source, err := mp3.NewDecoder(bytes.NewReader(raw))
	if err != nil {
		return nil, fmt.Errorf("%w: MP3: %w", ErrDamaged, err)
	}
	rate := source.SampleRate()
	return newStream(newInt16Decoder(source, "MP3", mp3Channels), rate, getMillis(int(max(source.Length(), 0)/mp3MomentBytes), rate))
}

// int16Decoder reads interleaved samples of 16 bits.
type int16Decoder struct {
	source   io.Reader
	format   string
	channels int
	raw      []byte
	block    []float32
}

func newInt16Decoder(source io.Reader, format string, channels int) *int16Decoder {
	return &int16Decoder{source: source, format: format, channels: channels, raw: make([]byte, blockMoments*2*channels), block: make([]float32, blockMoments)}
}

func (d *int16Decoder) decode() ([]float32, error) {
	count, err := io.ReadFull(d.source, d.raw)
	if moments := count / (2 * d.channels); moments > 0 {
		mixInt16(d.block[:moments], d.raw, d.channels)
		return d.block[:moments], nil
	}
	if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
		return nil, io.EOF
	}
	return nil, fmt.Errorf("%w: %s: %w", ErrDamaged, d.format, err)
}
