package core_test

import (
	"path/filepath"
	"testing"

	"github.com/jiva-studio/numen/apps/mobile/notes/core"
)

func startCoreWithAGraph(t *testing.T) *core.Core {
	t.Helper()
	started := core.NewCore()
	dir := t.TempDir()
	writeGraph(t, filepath.Join(dir, "vault"))
	startCore(t, started, dir)
	return started
}

func openAudio(t *testing.T, started *core.Core) string {
	t.Helper()
	id, err := started.GetAudio().Open(16000)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func TestTheMicrophoneWritesIntoAnOpenSessionUntilItIsClosed(t *testing.T) {
	started := startCoreWithAGraph(t)
	id := openAudio(t, started)

	if isWritten, err := started.GetAudio().Write(id, []byte{0x10, 0x00, 0x20, 0x00}); !isWritten || err != nil {
		t.Fatalf("writing an open session = %t, %v", isWritten, err)
	}
	started.GetAudio().Close(id)

	if isWritten, err := started.GetAudio().Write(id, []byte{0x30, 0x00}); isWritten || err != nil {
		t.Errorf("writing a closed session = %t, %v, want false without error", isWritten, err)
	}
}

func TestSuspendClosesEveryAudioSession(t *testing.T) {
	started := startCoreWithAGraph(t)
	first, second := openAudio(t, started), openAudio(t, started)

	if err := started.Suspend(); err != nil {
		t.Fatal(err)
	}

	for _, id := range []string{first, second} {
		if isWritten, err := started.GetAudio().Write(id, []byte{0x10, 0x00}); isWritten || err != nil {
			t.Errorf("writing session %s after Suspend = %t, %v, want false without error", id, isWritten, err)
		}
	}
}

func TestACoreThatIsNotRunningOpensNoAudioSession(t *testing.T) {
	if _, err := core.NewCore().GetAudio().Open(16000); err == nil {
		t.Fatal("a stopped core opened a session")
	}
}

func TestACoreThatIsNotRunningTakesNoSound(t *testing.T) {
	stopped := core.NewCore().GetAudio()

	if isWritten, err := stopped.Write("audio-1", []byte{0x10, 0x00}); isWritten || err == nil {
		t.Errorf("writing into a stopped core = %t, %v, want false with an error", isWritten, err)
	}
	stopped.Close("audio-1")
	stopped.Discard("audio-1")
}

func TestADiscardedSessionTakesNoMoreSound(t *testing.T) {
	started := startCoreWithAGraph(t)
	id := openAudio(t, started)

	started.GetAudio().Discard(id)

	if isWritten, err := started.GetAudio().Write(id, []byte{0x10, 0x00}); isWritten || err != nil {
		t.Errorf("writing a discarded session = %t, %v, want false without error", isWritten, err)
	}
}
