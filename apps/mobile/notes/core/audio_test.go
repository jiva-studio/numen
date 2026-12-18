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

	if err := started.GetAudio().Write(id, []byte{0x10, 0x00, 0x20, 0x00}); err != nil {
		t.Fatalf("writing an open session: %v", err)
	}
	started.GetAudio().Close(id)

	if err := started.GetAudio().Write(id, []byte{0x30, 0x00}); err == nil {
		t.Fatal("a closed session took sound")
	}
}

func TestSuspendClosesEveryAudioSession(t *testing.T) {
	started := startCoreWithAGraph(t)
	first, second := openAudio(t, started), openAudio(t, started)

	if err := started.Suspend(); err != nil {
		t.Fatal(err)
	}

	for _, id := range []string{first, second} {
		if err := started.GetAudio().Write(id, []byte{0x10, 0x00}); err == nil {
			t.Errorf("session %s took sound after Suspend", id)
		}
	}
}

func TestACoreThatIsNotRunningOpensNoAudioSession(t *testing.T) {
	if _, err := core.NewCore().GetAudio().Open(16000); err == nil {
		t.Fatal("a stopped core opened a session")
	}
}
