package service

import (
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/hosttest"
	"github.com/jiva-studio/numen/plugins/engines-transcription/backend/usecase/feed"
)

func (w *wire) deliver(t *testing.T, event string) {
	t.Helper()
	if err := w.auto.HandleEvent(t.Context(), event); err != nil {
		t.Fatal(err)
	}
}

func TestAFilesChangedEventTranscribesTheRecordingOfTheFeedOnceInTheBackground(t *testing.T) {
	w := newWire(t)
	w.auto.UpdateSettings(t.Context(), map[string]string{feed.SettingAutomatic: "true"})

	w.deliver(t, "onFilesChanged:Lectures")
	w.waitUntilStarted(t)
	for _, task := range w.queue.ListTasks() {
		if task.IsUserStarted {
			t.Errorf("the task %s is shown as started by a person", task.ID)
		}
	}
	w.deliver(t, "onFilesChanged:Lectures")
	close(w.recognizer.release)
	w.waitUntilNoTask(t)
	w.deliver(t, "onFilesChanged:Lectures")

	listing, err := w.texts.ListVersions(t.Context(), lecture)
	if err != nil || listing.Live == "" {
		t.Errorf("the recording lists %+v (%v), want its transcript live", listing, err)
	}
	if opened := w.recognizer.opened.Load(); opened != 1 {
		t.Errorf("the recording was opened %d times, want once", opened)
	}
}

func TestAFilesChangedEventTranscribesNothingWhileTheSettingIsOff(t *testing.T) {
	w := newWire(t)

	w.deliver(t, "onFilesChanged:Lectures")
	w.deliver(t, hosttest.GetIndexChangedEvent("Lectures"))
	w.transcriber.Close()

	if opened := w.recognizer.opened.Load(); opened != 0 {
		t.Errorf("the recording was opened %d times, want never", opened)
	}
}

func TestTurningTheSettingOnTranscribesTheRecordingsOfTheShownVault(t *testing.T) {
	w := newWire(t)

	w.auto.UpdateSettings(t.Context(), map[string]string{feed.SettingAutomatic: "true"})
	w.waitUntilStarted(t)
	close(w.recognizer.release)
	w.waitUntilNoTask(t)

	listing, err := w.texts.ListVersions(t.Context(), lecture)
	if err != nil || listing.Live == "" {
		t.Errorf("the recording lists %+v (%v), want its transcript live", listing, err)
	}
}

func TestAResetOfTheFeedSkipsARecordingWithItsTranscript(t *testing.T) {
	w := newWire(t)
	w.auto.UpdateSettings(t.Context(), map[string]string{feed.SettingAutomatic: "true"})
	w.deliver(t, "onFilesChanged:Lectures")
	w.waitUntilStarted(t)
	close(w.recognizer.release)
	w.waitUntilNoTask(t)

	w.vault.ResetFeed()
	w.deliver(t, "onFilesChanged:Lectures")
	w.transcriber.Close()

	if opened := w.recognizer.opened.Load(); opened != 1 {
		t.Errorf("the recording was opened %d times, want once", opened)
	}
}

func TestARecordingChangedDuringItsRunIsTranscribedAgainWhenTheRunEnds(t *testing.T) {
	w := newWire(t)
	w.auto.UpdateSettings(t.Context(), map[string]string{feed.SettingAutomatic: "true"})
	w.deliver(t, "onFilesChanged:Lectures")
	w.waitUntilStarted(t)

	w.vault.WriteFile(lecture, "RIFF the bytes of the second edition")
	w.texts.WriteFile(lecture, []byte("RIFF the bytes of the second edition"))
	w.deliver(t, "onFilesChanged:Lectures")
	close(w.recognizer.release)

	w.waitUntilTranscribed(t)
	if opened := w.recognizer.opened.Load(); opened != 2 {
		t.Errorf("the recording was opened %d times, want once for each edition", opened)
	}
}
