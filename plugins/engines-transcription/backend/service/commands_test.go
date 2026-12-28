package service

import (
	"errors"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/command"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/engines-transcription/backend/usecase/transcribe"
)

func TestTheHandlerOfCreateTextAnswersWhileTheTaskTranscribes(t *testing.T) {
	w := newWire(t)

	res, err := w.commands.RunCommand(t.Context(), command.Request{Command: "app:file.createText", Path: lecture})

	if err != nil || res.Message != "command.transcribe" || res.Params["path"] != lecture {
		t.Fatalf("answered %+v (%v)", res, err)
	}
	w.waitUntilStarted(t)
	close(w.recognizer.release)
	w.waitUntilNoTask(t)
	if keys, want := listWholeKeys(w.space), []string{domain.HashContent([]byte(lectureSound))}; !slices.Equal(keys, want) {
		t.Errorf("the transcripts put are %v once the task ended, want %v", keys, want)
	}
}

func TestTheHandlerOfCreateTextFailsForARecordingBeingTranscribed(t *testing.T) {
	w := newWire(t)
	if _, err := w.commands.RunCommand(t.Context(), command.Request{Command: "app:file.createText", Path: lecture}); err != nil {
		t.Fatal(err)
	}
	w.waitUntilStarted(t)

	_, err := w.commands.RunCommand(t.Context(), command.Request{Command: "app:file.createText", Path: lecture})

	if !errors.Is(err, transcribe.ErrAlreadyTranscribing) {
		t.Errorf("a second run while the first transcribes answered %v, want ErrAlreadyTranscribing", err)
	}
	if failed, isFailed := errors.AsType[*command.FailedError](err); !isFailed || failed.Params["path"] != lecture {
		t.Errorf("a second run while the first transcribes answered %v, want the path of the recording", err)
	}
	w.transcriber.Close()
	if _, err := w.commands.RunCommand(t.Context(), command.Request{Command: "app:file.createText", Path: lecture}); err == nil || errors.Is(err, transcribe.ErrAlreadyTranscribing) {
		t.Errorf("a run after the transcriber closed answered %v, want close error", err)
	}
}
