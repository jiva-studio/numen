package sound

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"math"

	"github.com/tphakala/go-m4a/aacm4a"
)

func isM4A(raw []byte) bool {
	return len(raw) >= 8 && string(raw[4:8]) == "ftyp"
}

// m4aDecoder leaves out what the encoder added: the samples before the recording starts and those after its length.
type m4aDecoder struct {
	source *int16Decoder
	skip   int
	keep   int
}

func openM4A(raw []byte) (*Stream, error) {
	source, info, err := aacm4a.NewDecoder(bytes.NewReader(raw))
	if err != nil {
		return nil, fmt.Errorf("%w: M4A: %w", ErrDamaged, err)
	}
	format := source.Info()
	keep := math.MaxInt
	if info.Duration > 0 {
		keep = int(math.Round(info.Duration.Seconds() * float64(format.SampleRate)))
	}
	return newStream(&m4aDecoder{source: newInt16Decoder(bufio.NewReader(source), "M4A", max(format.Channels, 1)), skip: int(info.EncoderDelay), keep: keep},
		format.SampleRate, int(info.Duration.Milliseconds()))
}

func (d *m4aDecoder) decode() ([]float32, error) {
	for d.keep > 0 {
		block, err := d.source.decode()
		if err != nil {
			return nil, err
		}
		skipped := min(d.skip, len(block))
		d.skip -= skipped
		block = block[skipped:]
		block = block[:min(len(block), d.keep)]
		d.keep -= len(block)
		if len(block) > 0 {
			return block, nil
		}
	}
	return nil, io.EOF
}
