package sound

import (
	"bytes"
	"errors"
	"fmt"
	"io"

	"github.com/mewkiz/flac"

	"github.com/jiva-studio/numen/libs/shared/netaddr/checkedint"
)

type flacDecoder struct {
	stream *flac.Stream
	scale  float32
	block  []float32
}

func openFLAC(raw []byte) (*Stream, error) {
	stream, err := flac.New(bytes.NewReader(raw))
	if err != nil {
		return nil, fmt.Errorf("%w: FLAC: %w", ErrDamaged, err)
	}
	info := stream.Info
	rate := int(info.SampleRate)
	return newStream(&flacDecoder{stream: stream, scale: float32(int64(1) << (info.BitsPerSample - 1)), block: nil},
		rate, getMillis(checkedint.ClampUint64ToInt(info.NSamples), rate))
}

func (d *flacDecoder) decode() ([]float32, error) {
	frame, err := d.stream.ParseNext()
	if errors.Is(err, io.EOF) {
		return nil, io.EOF
	}
	if err != nil {
		return nil, fmt.Errorf("%w: FLAC: %w", ErrDamaged, err)
	}
	d.block = d.block[:0]
	for i := range frame.Subframes[0].Samples {
		var sum float32
		for _, channel := range frame.Subframes {
			sum += float32(channel.Samples[i]) / d.scale
		}
		d.block = append(d.block, sum/float32(len(frame.Subframes)))
	}
	return d.block, nil
}
