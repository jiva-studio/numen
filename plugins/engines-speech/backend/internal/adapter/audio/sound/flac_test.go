package sound_test

import (
	"bytes"
	"errors"
	"testing"

	"github.com/mewkiz/flac"
	"github.com/mewkiz/flac/frame"
	"github.com/mewkiz/flac/meta"

	"github.com/jiva-studio/numen/plugins/engines-speech/backend/internal/adapter/audio/sound"
)

func encodeStereoFLAC(t *testing.T) []byte {
	t.Helper()
	var data bytes.Buffer
	encoder, err := flac.NewEncoder(&data, &meta.StreamInfo{
		BlockSizeMin:  16,
		BlockSizeMax:  16,
		SampleRate:    16000,
		NChannels:     2,
		BitsPerSample: 16,
		NSamples:      32,
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, right := range []int32{0, 16384} {
		block := &frame.Frame{Header: frame.Header{
			HasFixedBlockSize: true,
			BlockSize:         16,
			SampleRate:        16000,
			Channels:          frame.ChannelsLR,
			BitsPerSample:     16,
		}}
		for _, value := range []int32{16384, right} {
			samples := make([]int32, 16)
			for i := range samples {
				samples[i] = value
			}
			block.Subframes = append(block.Subframes, &frame.Subframe{
				SubHeader: frame.SubHeader{Pred: frame.PredConstant},
				Samples:   samples,
				NSamples:  len(samples),
			})
		}
		if err := encoder.WriteFrame(block); err != nil {
			t.Fatal(err)
		}
	}
	if err := encoder.Close(); err != nil {
		t.Fatal(err)
	}
	return data.Bytes()
}

func TestFLACMixesEachChannelAndReplacesThePreviousBlock(t *testing.T) {
	stream, err := sound.Open(encodeStereoFLAC(t))
	if err != nil {
		t.Fatal(err)
	}
	if stream.GetRate() != 16000 || stream.GetDuration() != 2 {
		t.Errorf("rate %d, duration %d", stream.GetRate(), stream.GetDuration())
	}
	got := readAll(t, stream)
	if len(got) != 32 {
		t.Fatalf("got %d samples, want 32", len(got))
	}
	for i, sample := range got {
		want := float32(0.25)
		if i >= 16 {
			want = 0.5
		}
		if sample != want {
			t.Fatalf("sample %d: %v, want %v", i, sample, want)
		}
	}
}

func TestFLACReportsDamageAfterTheLastReadableBlock(t *testing.T) {
	raw := encodeStereoFLAC(t)
	raw[len(raw)-1] ^= 1
	stream, err := sound.Open(raw)
	if err != nil {
		t.Fatal(err)
	}
	count, err := stream.Read(make([]float32, 32))
	if count != 16 || !errors.Is(err, sound.ErrDamaged) {
		t.Errorf("read across the damaged block: %d samples, %v", count, err)
	}
}

func TestFLACPreservesTheFrameError(t *testing.T) {
	raw := encodeStereoFLAC(t)
	raw[42] = 0
	stream, err := sound.Open(raw)
	if err != nil {
		t.Fatal(err)
	}
	count, err := stream.Read(make([]float32, 32))
	if count != 0 || !errors.Is(err, sound.ErrDamaged) || !errors.Is(err, frame.ErrInvalidSync) {
		t.Errorf("damaged frame: %d samples, %v", count, err)
	}
}
