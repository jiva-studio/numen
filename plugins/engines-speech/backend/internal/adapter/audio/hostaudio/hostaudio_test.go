package hostaudio

import (
	"context"
	"errors"
	"io"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/audio"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/audio/audiotest"
	"github.com/jiva-studio/numen/plugins/engines-speech/backend/usecase/dictate"
)

func openSession(t *testing.T, format string, chunks ...[]byte) dictate.Sound {
	t.Helper()
	host := audiotest.NewHost(t)
	host.OpenSession("one", format)
	for _, chunk := range chunks {
		host.WriteAudio("one", chunk)
	}
	host.CloseSession("one")
	stream, err := New(host.NewClient(t)).ReadAudio(t.Context(), "one")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := stream.Close(); err != nil {
			t.Error(err)
		}
	})
	return stream
}

func TestSplitStereoFramesKeepBothChannels(t *testing.T) {
	stream := openSession(t, "audio/x-raw;format=S16LE;rate=16000;channels=2",
		[]byte{0, 64, 0}, []byte{0, 0, 128, 0, 64, 1}, []byte{2})
	var samples []float32
	for range 4 {
		part, err := stream.Read(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		samples = append(samples, part...)
	}
	if !slices.Equal(samples, []float32{0.25, -0.25}) {
		t.Fatalf("stereo samples: %v", samples)
	}
	if _, err := stream.Read(t.Context()); !errors.Is(err, io.EOF) {
		t.Fatalf("after the final samples: %v", err)
	}
}

func TestEndOfSessionFlushesResampledAudioOnce(t *testing.T) {
	stream := openSession(t, "audio/x-raw;format=S16LE;rate=8000;channels=1", []byte{0, 64, 0, 64})
	first, err := stream.Read(t.Context())
	if err != nil || len(first) != 0 {
		t.Fatalf("first read: %v, %v", first, err)
	}
	last, err := stream.Read(t.Context())
	if err != nil || len(last) != 4 {
		t.Fatalf("resampled tail: %v, %v", last, err)
	}
	if _, err := stream.Read(t.Context()); !errors.Is(err, io.EOF) {
		t.Fatalf("after the tail: %v", err)
	}
}

func TestEmptySessionEndsImmediately(t *testing.T) {
	stream := openSession(t, "audio/x-raw;format=S16LE;rate=16000;channels=1")
	if _, err := stream.Read(t.Context()); !errors.Is(err, io.EOF) {
		t.Fatalf("empty session: %v", err)
	}
}

func TestReadRejectsUnsupportedChunk(t *testing.T) {
	stream := openSession(t, "audio/x-raw;format=F32LE;rate=16000;channels=1", []byte{0, 0, 0, 0})
	if _, err := stream.Read(t.Context()); !errors.Is(err, dictate.ErrUnsupportedFormat) {
		t.Fatalf("unsupported sample encoding: %v", err)
	}
}

func TestFormatLimits(t *testing.T) {
	for _, format := range []string{
		"audio/x-raw;format=S16LE;rate=1;channels=1",
		"audio/x-raw;format=S16LE;rate=192000;channels=8",
	} {
		if _, _, err := parseFormat(format); err != nil {
			t.Errorf("valid format %q: %v", format, err)
		}
	}
	for _, format := range []string{
		"audio/x-raw;format=S16LE;rate=0;channels=1",
		"audio/x-raw;format=S16LE;rate=192001;channels=1",
		"audio/x-raw;format=S16LE;rate=16000;channels=0",
		"audio/x-raw;format=S16LE;rate=16000;channels=9",
		"audio/x-raw;format=S16LE;rate=bad;channels=1",
		"audio/x-raw;format=S16LE;rate=16000;channels=bad",
		"audio/wav;format=S16LE;rate=16000;channels=1",
		"audio/x-raw;format=S16LE;rate=16000;channels=1;broken",
	} {
		rate, channels, err := parseFormat(format)
		if !errors.Is(err, dictate.ErrUnsupportedFormat) || rate != 0 || channels != 0 {
			t.Errorf("invalid format %q: %d Hz, %d channels, %v", format, rate, channels, err)
		}
	}
}

func TestMissingSessionPreservesHostError(t *testing.T) {
	host := audiotest.NewHost(t)
	stream, err := New(host.NewClient(t)).ReadAudio(t.Context(), "missing")
	if err == nil {
		_, err = stream.Read(t.Context())
		if closeErr := stream.Close(); closeErr != nil {
			t.Fatal(closeErr)
		}
	}
	if !errors.Is(err, dictate.ErrNoAudio) || !errors.Is(err, audio.ErrNoSession) {
		t.Fatalf("missing session: %v", err)
	}
}

func TestReadErrorPreservesCancellationAndHostFailure(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	err := getReadError(ctx, audio.ErrNotRouted)
	if !errors.Is(err, context.Canceled) || !errors.Is(err, audio.ErrNotRouted) || errors.Is(err, dictate.ErrNoAudio) {
		t.Fatalf("canceled read: %v", err)
	}
	err = getReadError(t.Context(), audio.ErrNotRouted)
	if !errors.Is(err, dictate.ErrNoAudio) || !errors.Is(err, audio.ErrNotRouted) {
		t.Fatalf("unrouted session: %v", err)
	}
}
