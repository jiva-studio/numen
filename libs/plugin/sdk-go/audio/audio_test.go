package audio_test

import (
	"errors"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/audio"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/audio/audiotest"
)

const pcm = "audio/x-raw;format=S16LE;rate=16000;channels=1"

func readAll(t *testing.T, stream *audio.Stream) []audio.Chunk {
	t.Helper()
	var chunks []audio.Chunk
	for stream.Next() {
		chunks = append(chunks, stream.Chunk())
	}
	return chunks
}

func TestReadAudioStreamsTheChunksInOrderUntilTheSessionCloses(t *testing.T) {
	host := audiotest.NewHost(t)
	host.OpenSession("kitchen", pcm)
	host.WriteAudio("kitchen", []byte("buy"))
	host.WriteAudio("kitchen", []byte("tomatoes"))
	host.CloseSession("kitchen")

	stream, err := host.NewClient(t).ReadAudio(t.Context(), "kitchen")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := stream.Close(); err != nil {
			t.Error(err)
		}
	})
	chunks := readAll(t, stream)

	if err := stream.Err(); err != nil {
		t.Fatal(err)
	}
	if len(chunks) != 2 || string(chunks[0].Data) != "buy" || string(chunks[1].Data) != "tomatoes" || chunks[1].Format != pcm {
		t.Fatalf("chunks = %v", chunks)
	}
}

func TestReadAudioOfASessionTheHostDoesNotHoldIsErrNoSession(t *testing.T) {
	host := audiotest.NewHost(t)

	stream, err := host.NewClient(t).ReadAudio(t.Context(), "garden")
	if err == nil {
		t.Cleanup(func() {
			if err := stream.Close(); err != nil {
				t.Error(err)
			}
		})
		if chunks := readAll(t, stream); len(chunks) != 0 {
			t.Fatalf("chunks = %v, want none", chunks)
		}
		err = stream.Err()
	}

	if !errors.Is(err, audio.ErrNoSession) {
		t.Fatalf("err = %v, want no session", err)
	}
}
