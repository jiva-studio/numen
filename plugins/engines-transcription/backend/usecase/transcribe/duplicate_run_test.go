package transcribe

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/engines-transcription/backend/domain/speech"
)

// The palette command transcribes in the vault the host shows, passed as no vault. A request that
// names that vault by its identity is the same recording, and must not start a second run.
func TestTranscriptCreateDuringPaletteTranscriptionReportsRunning(t *testing.T) {
	s := newRequestFixture(t)
	result := make(chan error, 1)
	go func() {
		_, err := s.transcriber.Start(t.Context(), "", lecture)
		result <- err
	}()
	s.waitUntilStarted(t)

	out := s.createTranscript(t, "Lectures", lecture)

	if out.State != StateRunning || out.TaskID != getTaskID("Lectures", lecture) {
		t.Errorf("a request in the shown vault while the command transcribes the recording returned %+v, want the state running", out)
	}
	close(s.blocking.release)
	if err := <-result; err != nil {
		t.Errorf("the command: %v", err)
	}
}

const lectureBackup = "backup/lecture.wav"

func (s *scene) readLiveText(t *testing.T, path string) (string, error) {
	t.Helper()
	listing, err := s.texts.ListVersions(t.Context(), path)
	if err != nil {
		return "", err
	}
	i := slices.IndexFunc(listing.Versions, func(v domain.TextVersion) bool { return v.GetID() == listing.Live })
	if i < 0 {
		return "", fmt.Errorf("no version of %s is live: %+v", path, listing)
	}
	text, err := host.ReadWholeText(t.Context(), s.texts, listing.Versions[i])
	return text.Text, err
}

func (s *scene) waitForTitle(ctx context.Context, id, title string, grace time.Duration) {
	ctx, cancel := context.WithTimeout(ctx, grace)
	defer cancel()
	ticker := time.NewTicker(time.Millisecond)
	defer ticker.Stop()
	for ctx.Err() == nil {
		i := slices.IndexFunc(s.queue.ListTasks(), func(task host.Task) bool { return task.ID == id && task.Title == title })
		if i >= 0 {
			return
		}
		select {
		case <-ctx.Done():
		case <-ticker.C:
		}
	}
}

func TestTwoCopiesOfOneRecordingShareOneRun(t *testing.T) {
	s := newScene(t)
	vault := s.vault.Vault().ID
	s.vault.WriteFile(lectureBackup, lectureSound)
	s.texts.WriteFile(lectureBackup, []byte(lectureSound))
	s.model.segments, s.model.words = nil, map[int]string{}
	var want strings.Builder
	for i := range 2*batchSize + 4 {
		s.model.segments = append(s.model.segments, speech.Audio{From: i * 1000, To: (i + 1) * 1000})
		s.model.words[i*1000] = fmt.Sprintf("words at second %d", i)
		fmt.Fprintf(&want, "words at second %d\n", i)
	}
	held, err := s.queue.EnqueueWork(t.Context(), host.Work{})
	if err != nil {
		t.Fatal(err)
	}

	for _, path := range []string{lecture, lectureBackup} {
		if isStarted, err := s.transcriber.Start(t.Context(), vault, path); err != nil || !isStarted {
			t.Fatalf("starting %s returned %v, %v", path, isStarted, err)
		}
	}
	s.waitForTitle(t.Context(), getTaskID(vault, lecture), taskWaiting, 2*time.Second)
	s.waitForTitle(t.Context(), getTaskID(vault, lectureBackup), taskWaiting, 2*time.Second)
	if err := held.Release(); err != nil {
		t.Fatal(err)
	}
	waitUntil(t, func() bool {
		return !s.transcriber.isRunning(vault, lecture) && !s.transcriber.isRunning(vault, lectureBackup)
	})
	s.transcriber.Close()

	s.model.mu.Lock()
	opened := s.model.opened
	s.model.mu.Unlock()
	if opened != 1 {
		t.Errorf("two copies of one recording were transcribed %d times, want one transcription", opened)
	}
	for _, path := range []string{lecture, lectureBackup} {
		text, err := s.readLiveText(t, path)
		if err != nil || text != want.String() {
			t.Errorf("the transcript of %s reads %q (%v), want the whole transcript %q", path, text, err, want.String())
		}
	}
}
