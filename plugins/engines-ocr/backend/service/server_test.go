package service

import (
	"encoding/json"
	"errors"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/command"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	ocr "github.com/jiva-studio/numen/plugins/engines-ocr"
	"github.com/jiva-studio/numen/plugins/engines-ocr/backend/domain/settings"
)

func (s *toolFixture) createText(t *testing.T, path string) (command.Result, error) {
	t.Helper()
	commands, err := newCommands(s.launcher)
	if err != nil {
		t.Fatal(err)
	}
	return commands.RunCommand(t.Context(), command.Request{Command: "app:file.createText", Path: path})
}

func TestTheHandlerOfCreateTextAnswersWhileTheTaskRecognizes(t *testing.T) {
	s := newToolFixture(t)

	res, err := s.createText(t, scanPath)

	if err != nil || res.Message != "command.recognize" || res.Params["path"] != scanPath {
		t.Fatalf("answered %+v (%v)", res, err)
	}
	s.waitUntilStarted(t)
	if tasks := s.queue.ListTasks(); len(tasks) != 1 || tasks[0].ID != scanTask {
		t.Errorf("the tasks are %+v, want that of the scan", tasks)
	}
	s.finishRun(t)
	if puts := s.space.Texts.ListPuts(); len(puts) != 1 {
		t.Errorf("the versions put are %+v, want that of the scan", puts)
	}
}

func TestTheHandlerOfCreateTextNamesAFileThatIsBeingRecognized(t *testing.T) {
	s := newToolFixture(t)
	if _, err := s.createText(t, scanPath); err != nil {
		t.Fatal(err)
	}
	s.waitUntilStarted(t)

	_, err := s.createText(t, scanPath)

	failed, isFailed := errors.AsType[*command.FailedError](err)
	if !isFailed || failed.Message != "error.alreadyRecognizing" || failed.Params["path"] != scanPath {
		t.Errorf("a second run answered %v, want error.alreadyRecognizing of %s", err, scanPath)
	}
	s.finishRun(t)
}

func TestTheHandlerOfCreateTextFailsBeforeAnyTask(t *testing.T) {
	s := newToolFixture(t)

	if _, err := s.createText(t, "books/gone.pdf"); !errors.Is(err, host.ErrNotExist) {
		t.Errorf("a file that is not there was answered %v, want %v", err, host.ErrNotExist)
	}
	if reports := s.queue.ListReports(); len(reports) != 0 {
		t.Errorf("the tasks %+v were shown for a file that is not there", reports)
	}
}

// Each model the manifest offers is one the engine runs, fetched by the id its option names.
func TestEveryModelOfTheManifestIsOneTheEngineRuns(t *testing.T) {
	var manifest struct {
		Settings []struct {
			Key     string `json:"key"`
			Options []struct {
				Value        string   `json:"value"`
				Dependencies []string `json:"dependencies"`
			} `json:"options"`
		} `json:"settings"`
	}
	if err := json.Unmarshal(ocr.Manifest, &manifest); err != nil {
		t.Fatal(err)
	}
	count := 0
	for _, setting := range manifest.Settings {
		if setting.Key != "model" {
			continue
		}
		for _, option := range setting.Options {
			count++
			id, ok := settings.FindRecognizer(option.Value)
			if !ok {
				t.Errorf("the manifest offers %s, which the engine does not run", option.Value)
				continue
			}
			want := []string{id}
			if id == "" {
				want = nil
			}
			if !slices.Equal(option.Dependencies, want) {
				t.Errorf("%s names %v, the engine fetches %v", option.Value, option.Dependencies, want)
			}
		}
	}
	if count == 0 {
		t.Fatal("the manifest offers no model")
	}
}
