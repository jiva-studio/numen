package service

import (
	"context"
	"errors"
	"io"
	"reflect"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/command"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/plugins/tools-media-importer/backend/domain/fetch"
	"github.com/jiva-studio/numen/plugins/tools-media-importer/backend/usecase/link"
)

func TestImportMakesTheLinkNoteAndNothingElse(t *testing.T) {
	s := newMockFixture(t)

	made := s.runImport(t, videoAddress)
	s.work.Close()

	if made.OpenedPath == "" || made.Message != "Created "+made.OpenedPath {
		t.Errorf("import answered %+v", made)
	}
	if reports := s.queue.ListReports(); len(reports) != 0 {
		t.Errorf("the import ran the tasks %+v, want none", reports)
	}
}

func TestImportOfAnAddressThatHasALinkNoteOpensThatNote(t *testing.T) {
	s := newMockFixture(t)
	first := s.runImport(t, videoAddress)

	again := s.runImport(t, videoAddress)

	if again.OpenedPath != first.OpenedPath || again.Message != "Opened "+first.OpenedPath {
		t.Errorf("Import link again answered %+v, want the note %s opened", again, first.OpenedPath)
	}
}

func TestTheHandlersDownloadAndDeleteTheMediaAndTheText(t *testing.T) {
	s := newMockFixture(t)
	path := s.runImport(t, videoAddress).OpenedPath

	for _, step := range []struct {
		command, want, task string
		copies, texts       int
	}{
		{"link.downloadMedia", "Downloading the media of " + path, "copy:Mills:" + path, 1, 0},
		{"link.deleteMedia", "Deleted the media of " + path, "", 0, 0},
		{commandCreateText, "Fetching the text of " + path, "text:Mills:" + path, 0, 1},
	} {
		answer, err := s.commands.RunCommand(t.Context(), command.Request{Command: step.command, Path: path})
		if err != nil || !reflect.DeepEqual(answer, command.Result{Message: step.want}) {
			t.Fatalf("%s answered %+v (%v), want %q", step.command, answer, err, step.want)
		}
		if step.task != "" {
			s.queue.WaitForEnd(t, step.task)
		}
		if copies, puts := listCopies(t, s.mills.Folder), s.mills.Texts.ListPuts(); len(copies) != step.copies || len(puts) != step.texts {
			t.Errorf("after %s there are the copies %v and the texts %+v, want %d and %d", step.command, copies, puts, step.copies, step.texts)
		}
	}
}

// blockingSites is a site whose texts and copies fail with the errors that are set. With started and gate set, a
// copy closes started and waits for gate.
type blockingSites struct {
	canCopy  bool
	textErr  error
	copyErr  error
	started  chan struct{}
	gate     chan struct{}
	textGate chan struct{}
}

func (f *blockingSites) CanCopy(string) bool { return f.canCopy }

func (f *blockingSites) GetDownloadModel(context.Context, string) fetch.Model {
	return fetch.Model{Tool: "cfg", Version: "1", Producer: "article"}
}

func (f *blockingSites) GetMetadata(context.Context, string) (fetch.Metadata, error) {
	return fetch.Metadata{Bytes: 10}, nil
}

func (f *blockingSites) GetText(context.Context, string, fetch.PreferredCaptions) (fetch.Text, error) {
	if f.textGate != nil {
		<-f.textGate
	}
	return fetch.Text{Producer: "article", Title: "T", Prose: "prose"}, f.textErr
}

func (f *blockingSites) Download(_ context.Context, _ string, _ fetch.Media, into io.Writer) (fetch.Copy, error) {
	if f.gate != nil {
		close(f.started)
		<-f.gate
	}
	if f.copyErr != nil {
		return fetch.Copy{}, f.copyErr
	}
	_, err := into.Write([]byte("0123456789"))
	return fetch.Copy{MediaType: "audio/wav", Extension: ".wav"}, err
}

func TestACommandReturnsTheErrorOfItsLink(t *testing.T) {
	sites := &blockingSites{}
	s := newFixture(t, sites)
	path := s.runImport(t, "https://a3.example/video-bg").OpenedPath

	if _, err := s.commands.RunCommand(t.Context(), command.Request{
		Command: "link.import", Arguments: command.Arguments{"address": "not-a-url"},
	}); err == nil {
		t.Error("import(not-a-url) succeeded")
	}
	for _, id := range []string{commandCreateText, "link.downloadMedia", "link.deleteMedia"} {
		if _, err := s.commands.RunCommand(t.Context(), command.Request{Command: id, Path: "missing.md"}); !errors.Is(err, host.ErrNotExist) {
			t.Errorf("%s(missing.md) = %v, want ErrNotExist", id, err)
		}
		if _, err := s.commands.RunCommand(t.Context(), command.Request{Command: id, Path: "talk.mp4"}); !errors.Is(err, link.ErrNotALink) {
			t.Errorf("%s(talk.mp4) = %v, want ErrNotALink", id, err)
		}
	}
	if _, err := s.commands.RunCommand(t.Context(), command.Request{Command: "link.downloadMedia", Path: path}); !errors.Is(err, link.ErrNotCopyable) {
		t.Errorf("%s of an address nothing copies = %v, want ErrNotCopyable", "link.downloadMedia", err)
	}
	boom := errors.New("the folder is away")
	s.mills.Folder.SetError("List", boom)
	if _, err := s.commands.RunCommand(t.Context(), command.Request{Command: "link.deleteMedia", Path: path}); !errors.Is(err, boom) {
		t.Errorf("%s = %v, want %v", "link.deleteMedia", err, boom)
	}
}

func TestCreateTextWhileTheFetchRunsFails(t *testing.T) {
	sites := &blockingSites{textGate: make(chan struct{})}
	s := newFixture(t, sites)
	request := command.Request{Command: commandCreateText, Path: s.runImport(t, "https://a3.example/video-bg").OpenedPath}
	if _, err := s.commands.RunCommand(t.Context(), request); err != nil {
		t.Fatal(err)
	}

	_, err := s.commands.RunCommand(t.Context(), request)
	close(sites.textGate)

	if !errors.Is(err, link.ErrBeingFetched) {
		t.Errorf("a second %s = %v, want ErrBeingFetched", commandCreateText, err)
	}
	s.queue.WaitForEnd(t, "text:Mills:"+request.Path)
}

func TestDownloadMediaWhileTheDownloadRunsAnswersThatItRuns(t *testing.T) {
	sites := &blockingSites{canCopy: true, started: make(chan struct{}), gate: make(chan struct{})}
	s := newFixture(t, sites)
	request := command.Request{Command: "link.downloadMedia", Path: s.runImport(t, "https://a3.example/video-bg").OpenedPath}
	if _, err := s.commands.RunCommand(t.Context(), request); err != nil {
		t.Fatal(err)
	}
	<-sites.started

	answer, err := s.commands.RunCommand(t.Context(), request)
	close(sites.gate)

	if want := "Already downloading the media of " + request.Path; err != nil || answer.Message != want {
		t.Errorf("%s answered %+v (%v), want %q", "link.downloadMedia", answer, err, want)
	}
	s.queue.WaitForEnd(t, "copy:Mills:"+request.Path)
}

func TestAFailedFetchFailsTheTaskAndNotTheCommand(t *testing.T) {
	sites := &blockingSites{canCopy: true, textErr: errors.New("404 Not Found"), copyErr: errors.New("403 Forbidden")}
	s := newFixture(t, sites)
	path := s.runImport(t, "https://a3.example/video-bg").OpenedPath

	for _, one := range []struct{ command, task, reason string }{
		{commandCreateText, "text:Mills:" + path, "404 Not Found"},
		{"link.downloadMedia", "copy:Mills:" + path, "403 Forbidden"},
	} {
		if _, err := s.commands.RunCommand(t.Context(), command.Request{Command: one.command, Path: path}); err != nil {
			t.Fatalf("%s answered %v, want the failure on its task alone", one.command, err)
		}
		s.queue.WaitForEnd(t, one.task)
		tasks := s.queue.ListTasks()
		if last := tasks[len(tasks)-1]; last.ID != one.task || last.FailureReason != one.reason {
			t.Errorf("after %s the last task is %+v, want %s failed with %q", one.command, last, one.task, one.reason)
		}
	}
}

func TestDownloadMediaDownloadsTheItemPicked(t *testing.T) {
	for item, want := range map[string]string{"audio": ".audio.wav", "video": ".video.wav", "": ".video.wav"} {
		t.Run("item "+item, func(t *testing.T) {
			s := newMockFixture(t)
			path := s.runImport(t, videoAddress).OpenedPath

			_, err := s.commands.RunCommand(t.Context(), command.Request{Command: "link.downloadMedia", Path: path, ItemID: item})

			if err != nil {
				t.Fatal(err)
			}
			s.queue.WaitForEnd(t, "copy:Mills:"+path)
			if names := listCopies(t, s.mills.Folder); len(names) != 1 || !strings.HasSuffix(names[0], want) {
				t.Errorf("Download media of the item %q keeps %v, want one copy ending in %s", item, names, want)
			}
		})
	}
}

func TestDownloadMediaOfAStoredCopyAnswersItsSize(t *testing.T) {
	s := newFixture(t, &blockingSites{canCopy: true})
	request := command.Request{Command: "link.downloadMedia", Path: s.runImport(t, "https://a3.example/video-bg").OpenedPath}
	if _, err := s.commands.RunCommand(t.Context(), request); err != nil {
		t.Fatal(err)
	}
	s.queue.WaitForEnd(t, "copy:Mills:"+request.Path)
	s.work.Close()

	answer, err := s.commands.RunCommand(t.Context(), request)

	if want := "Downloaded the media of " + request.Path + " (10 bytes)"; err != nil || answer.Message != want {
		t.Errorf("%s answered %+v (%v), want %q", "link.downloadMedia", answer, err, want)
	}
}

func TestDownloadMediaRejectsAnUnknownItem(t *testing.T) {
	s := newMockFixture(t)
	made := s.runImport(t, videoAddress)

	_, err := s.commands.RunCommand(t.Context(), command.Request{Command: "link.downloadMedia", Path: made.OpenedPath, ItemID: "subtitles"})

	if !errors.Is(err, command.ErrBadArguments) {
		t.Errorf("Download media of the item subtitles answered %v, want ErrBadArguments", err)
	}
}
