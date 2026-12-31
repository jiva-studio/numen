package sound

import (
	"bytes"
	"errors"
	"io"
	"slices"
	"testing"
	"testing/iotest"

	"github.com/jiva-studio/numen/plugins/engines-speech/backend/internal/testsupport"
)

func TestInt16DecoderMixesEachFrameAndIgnoresTrailingBytes(t *testing.T) {
	data := []byte{0, 0x80, 0, 0, 0, 0x40, 0, 0x40, 0, 0x7F, 0}
	decoder := newInt16Decoder(bytes.NewReader(data), "MP3", 2)
	got, err := decoder.decode()
	if err != nil || !slices.Equal(got, []float32{-0.5, 0.5}) {
		t.Fatalf("decoded samples: %v, %v", got, err)
	}
	if _, err := decoder.decode(); !errors.Is(err, io.EOF) {
		t.Errorf("read after the last sample: %v", err)
	}
}

func TestInt16DecoderEndsAtAnIncompleteFirstFrame(t *testing.T) {
	decoder := newInt16Decoder(bytes.NewReader([]byte{0, 0x40, 0}), "MP3", 2)
	if got, err := decoder.decode(); len(got) != 0 || !errors.Is(err, io.EOF) {
		t.Errorf("incomplete frame: %v, %v", got, err)
	}
}

func TestInt16DecoderPreservesTheReadFailure(t *testing.T) {
	decoder := newInt16Decoder(iotest.ErrReader(io.ErrClosedPipe), "MP3", 2)
	got, err := decoder.decode()
	if len(got) != 0 || !errors.Is(err, ErrDamaged) || !errors.Is(err, io.ErrClosedPipe) {
		t.Errorf("failed read: %v, %v", got, err)
	}
}

func TestM4ASkipsAWholeBlockAndStopsAtTheRecordingLength(t *testing.T) {
	data := make([]byte, 2*4096)
	for _, sample := range []int16{0, 8192, 16384, -16384} {
		data = testsupport.AppendSample(data, sample)
	}
	decoder := m4aDecoder{
		source: newInt16Decoder(bytes.NewReader(data), "M4A", 1),
		skip:   4097,
		keep:   2,
	}
	got, err := decoder.decode()
	if err != nil || !slices.Equal(got, []float32{0.25, 0.5}) {
		t.Fatalf("decoded samples: %v, %v", got, err)
	}
	if got, err := decoder.decode(); len(got) != 0 || !errors.Is(err, io.EOF) {
		t.Errorf("after the declared length: %v, %v", got, err)
	}
}

func TestM4APreservesTheReadFailureBeforeItsDeclaredLength(t *testing.T) {
	decoder := m4aDecoder{
		source: newInt16Decoder(iotest.ErrReader(io.ErrClosedPipe), "M4A", 1),
		keep:   1,
	}
	if _, err := decoder.decode(); !errors.Is(err, io.ErrClosedPipe) {
		t.Errorf("failed read: %v", err)
	}
}

func TestMixInt16ReadsOnlyTheRequestedFrames(t *testing.T) {
	data := []byte{0, 0x80, 0, 0, 0, 0x40, 0, 0x40, 0, 0x40, 0, 0x40}
	if got := MixInt16(data, 2, 2); !slices.Equal(got, []float32{-0.5, 0.5}) {
		t.Errorf("mixed frames: %v", got)
	}
}

func TestSignedSamplesIncludeTheSignBoundary(t *testing.T) {
	for _, sample := range []struct {
		raw  []byte
		want int64
	}{
		{[]byte{0xFF, 0x7F}, 32767},
		{[]byte{0, 0x80}, -32768},
		{[]byte{0xFF, 0xFF, 0xFF}, -1},
		{[]byte{0, 0, 0, 0x80}, -2147483648},
	} {
		if got := readSignedSample(sample.raw); got != sample.want {
			t.Errorf("%x: %d, want %d", sample.raw, got, sample.want)
		}
	}
}
