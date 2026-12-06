package sound

import (
	"bytes"
	"encoding/binary"
	"math"
	"runtime"
	"testing"

	"github.com/mewkiz/flac"
	"github.com/mewkiz/flac/frame"
	"github.com/mewkiz/flac/meta"

	"github.com/jiva-studio/numen/libs/shared/netaddr/checkedint"
)

func encodeFlac(t *testing.T, rate uint32, left, right []int32) []byte {
	t.Helper()
	var buf bytes.Buffer
	info := &meta.StreamInfo{
		BlockSizeMin:  checkedint.ClampUint16(len(left)),
		BlockSizeMax:  checkedint.ClampUint16(len(left)),
		SampleRate:    rate,
		NChannels:     2,
		BitsPerSample: 16,
		NSamples:      uint64(len(left)),
	}
	enc, err := flac.NewEncoder(&buf, info)
	if err != nil {
		t.Fatalf("flac.NewEncoder: %v", err)
	}
	f := &frame.Frame{
		Header: frame.Header{
			BlockSize:     checkedint.ClampUint16(len(left)),
			SampleRate:    rate,
			Channels:      frame.ChannelsLR,
			BitsPerSample: 16,
		},
		Subframes: []*frame.Subframe{
			{
				SubHeader: frame.SubHeader{Pred: frame.PredVerbatim},
				Samples:   left,
				NSamples:  len(left),
			},
			{
				SubHeader: frame.SubHeader{Pred: frame.PredVerbatim},
				Samples:   right,
				NSamples:  len(right),
			},
		},
	}
	if err := enc.WriteFrame(f); err != nil {
		t.Fatalf("WriteFrame: %v", err)
	}
	if err := enc.Close(); err != nil {
		t.Fatalf("enc.Close: %v", err)
	}
	return buf.Bytes()
}

func TestFlacDurationAndRead(t *testing.T) {
	// 16 samples at 16 kHz = 1 ms; use 160 samples = 10 ms.
	left := make([]int32, 160)
	right := make([]int32, 160)
	left[0], right[0] = 16384, 0
	left[1], right[1] = -16384, 0
	raw := encodeFlac(t, 16000, left, right)

	ms, err := GetDuration(raw)
	if err != nil {
		t.Fatalf("GetDuration(flac): %v", err)
	}
	if ms != 10 {
		t.Errorf("GetDuration(flac) = %d, want 10", ms)
	}

	samples, rate, err := Read(raw)
	if err != nil {
		t.Fatalf("Read(flac): %v", err)
	}
	if rate != 16000 {
		t.Errorf("rate = %d, want 16000", rate)
	}
	if len(samples) != len(left) {
		t.Fatalf("len(samples) = %d, want %d", len(samples), len(left))
	}
	if math.Abs(float64(samples[0])-0.25) > 1e-6 || math.Abs(float64(samples[1])+0.25) > 1e-6 {
		t.Errorf("samples[0:2] = %v, want [0.25, -0.25]", samples[:2])
	}
}

func declareFlacSamples(raw []byte, count uint64) []byte {
	out := bytes.Clone(raw)
	// STREAMINFO packs the 36-bit sample count after rate, channels and bits,
	// 18 bytes into the file.
	packed := binary.BigEndian.Uint64(out[18:])
	binary.BigEndian.PutUint64(out[18:], packed&^(1<<36-1)|count)
	return out
}

func TestDecodeFlacIgnoresAnInflatedSampleCount(t *testing.T) {
	const declared = 1 << 30
	left := make([]int32, 160)
	left[0] = 16384
	raw := declareFlacSamples(encodeFlac(t, 16000, left, make([]int32, 160)), declared)

	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	samples, _, err := decodeFlac(raw)
	runtime.ReadMemStats(&after)

	if err != nil {
		t.Fatalf("decodeFlac: %v", err)
	}
	if len(samples) != len(left) {
		t.Errorf("%d samples came out, %d expected", len(samples), len(left))
	}
	if allocated := after.TotalAlloc - before.TotalAlloc; allocated > 1<<20 {
		t.Errorf("decoding %d bytes that declare %d samples allocated %d bytes", len(raw), declared, allocated)
	}
}

func TestFlacAndMP3DurationAndErrors(t *testing.T) {
	// Invalid FLAC header for GetDuration and Read.
	if _, err := GetDuration([]byte("fLaCbad")); err == nil {
		t.Error("GetDuration(bad flac) succeeded, want error")
	}
	if _, _, err := Read([]byte("fLaCbad")); err == nil {
		t.Error("Read(bad flac) succeeded, want error")
	}

	// Truncated FLAC frame hits ParseNext error path.
	valid := encodeFlac(t, 16000, make([]int32, 160), make([]int32, 160))
	truncated := append([]byte(nil), valid[:len(valid)-5]...)
	if _, _, err := Read(truncated); err == nil {
		t.Error("Read(truncated flac) succeeded, want error")
	}

	// Valid MP3 duration and invalid MP3 duration.
	mp3Raw := encodeMP3(8, 1)
	ms, err := GetDuration(mp3Raw)
	if err != nil {
		t.Fatalf("GetDuration(mp3): %v", err)
	}
	if ms <= 0 {
		t.Errorf("GetDuration(mp3) = %d, want > 0", ms)
	}
	if _, err := GetDuration([]byte("ID3invalid")); err == nil {
		t.Error("GetDuration(bad mp3) succeeded, want error")
	}

	// Unknown container for Read.
	if _, _, err := Read([]byte("not an audio container")); err == nil {
		t.Error("Read(unknown) succeeded, want error")
	}
}
