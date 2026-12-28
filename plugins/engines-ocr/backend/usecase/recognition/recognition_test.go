package recognition

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/engines-ocr/backend/domain/progress"
	"github.com/jiva-studio/numen/plugins/engines-ocr/backend/internal/adapter/progressjson"
	"github.com/jiva-studio/numen/plugins/engines-ocr/backend/internal/testsupport"
	"github.com/jiva-studio/numen/plugins/engines-ocr/backend/ports"
)

// The lines of a version file the model of the tests makes of each page.
const (
	firstPageLines = `{"text":"Heading\n\n","heading":"Heading","selector":{"page":1}}
{"text":"line one ","selector":{"page":1,"boxes":[[0,0,1,0.5]]}}
{"text":"line two\n\n","selector":{"page":1,"boxes":[[0,0.5,1,1]]}}
`
	secondPageLines = `{"text":"Heading\n\n","heading":"Heading","selector":{"page":2}}
{"text":"line one ","selector":{"page":2,"boxes":[[0,0,1,0.5]]}}
{"text":"line two\n\n","selector":{"page":2,"boxes":[[0,0.5,1,1]]}}
`
)

func TestARunWritesThePositionedTextAndRecordsItsVersion(t *testing.T) {
	s := newScene(t)

	res, err := s.run(t.Context(), Request{Vault: "Physics", Path: book, IsUserStarted: true})

	if err != nil || res != (Result{Pages: 2}) {
		t.Fatalf("the run returned %+v, %v, want two pages", res, err)
	}
	want := []host.TextPut{{
		Path: book, Key: "recognition", Kind: "recognition", InputHash: domain.HashContent([]byte(bookContent)), File: getBookFileName(),
	}}
	if puts := s.space.Texts.ListPuts(); !slices.Equal(puts, want) {
		t.Errorf("the versions put are %+v, want %+v", puts, want)
	}
	if got := s.space.Folder.GetFile(getBookFileName()); got != firstPageLines+secondPageLines {
		t.Errorf("the file holds\n%s\nwant\n%s", got, firstPageLines+secondPageLines)
	}
	s.checkFolder(t, getBookFileName())
	s.checkNoTask(t)
	if !slices.Equal(s.scans.drawnAt, []int{72, 72}) {
		t.Errorf("the pages were drawn at %v dpi, want the 72 of the model", s.scans.drawnAt)
	}
	if s.scans.closes != 1 || s.model.closes != 1 {
		t.Errorf("the document was closed %d times and the model %d times, want once each", s.scans.closes, s.model.closes)
	}
}

func TestARunReadsARecognizedFileAgain(t *testing.T) {
	s := newScene(t)

	s.recognize(t)
	s.recognize(t)

	if got := s.model.getReadCount(); got != 4 {
		t.Errorf("%d pages were read, want both pages twice", got)
	}
}

func TestARunResumesOnlyFromTheRecordOfTheSameFileAndModel(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(rec *progress.Record)
		reads  int
		text   string
	}{
		{"the record of the file", func(*progress.Record) {}, 1, `{"text":"kept from before\n\n","selector":{"page":1}}` + "\n" + secondPageLines},
		{"the record of other bytes", func(rec *progress.Record) { rec.InputHash = "other" }, 2, firstPageLines + secondPageLines},
		{"the record of another model", func(rec *progress.Record) { rec.Recipe = "a test|layout|lines|300" }, 2, firstPageLines + secondPageLines},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newScene(t)
			rec := newPartialRecord()
			tc.change(rec)
			setRecord(t, s.space.Folder, rec)

			s.recognize(t)

			if got := s.model.getReadCount(); got != tc.reads {
				t.Errorf("%d pages were read, want %d", got, tc.reads)
			}
			if got := s.space.Folder.GetFile(getBookFileName()); got != tc.text {
				t.Errorf("the file holds\n%s\nwant\n%s", got, tc.text)
			}
			s.checkFolder(t, getBookFileName())
		})
	}
}

func TestABlankScanKeepsOnlyTheReason(t *testing.T) {
	const reason = "books/scan.pdf says nothing that could be read, and nothing was kept"
	s := newScene(t)
	s.model.isBlank = true

	res, err := s.run(t.Context(), Request{Vault: "Physics", Path: book, IsUserStarted: true})

	if err != nil || res != (Result{Pages: 2, IsEmpty: true}) {
		t.Fatalf("the run returned %+v, %v, want an empty result of two pages", res, err)
	}
	if puts := s.space.Texts.ListPuts(); len(puts) != 0 {
		t.Errorf("the versions put are %+v, want none", puts)
	}
	s.checkFolder(t, getBookRecordName())
	if rec := s.readRecord(t); rec.Failure != reason || len(rec.Pages) != 0 || rec.PageCount != 2 || rec.Recipe != bookRecipe {
		t.Errorf("the record is %+v, want the reason without pages", rec)
	}
	if tasks := s.queue.ListTasks(); len(tasks) != 1 || tasks[0].FailureReason != "error.nothingRead" || tasks[0].Params["path"] != book {
		t.Errorf("the tasks are %+v, want that of the run with the reason", tasks)
	}
}

func TestAFailedRunKeepsThePagesReadAndTheReason(t *testing.T) {
	s := newScene(t)
	s.model.onRecognize = func(context.Context) error {
		if s.model.getReadCount() == 2 {
			return errBoom
		}
		return nil
	}

	_, err := s.run(t.Context(), Request{Vault: "Physics", Path: book, IsUserStarted: true})

	const reason = "recognize page 2 of books/scan.pdf: boom"
	if !errors.Is(err, errBoom) || err.Error() != reason {
		t.Errorf("the run returned %v, want %s", err, reason)
	}
	if rec := s.readRecord(t); rec.Failure != reason || len(rec.Pages) != 1 {
		t.Errorf("the record is %+v, want the first page and the reason", rec)
	}
	if tasks := s.queue.ListTasks(); len(tasks) != 1 || tasks[0].FailureReason != "error.notRecognized" || !tasks[0].IsUserStarted {
		t.Errorf("the tasks are %+v, want that of the run that failed", tasks)
	}

	s.model.onRecognize = nil
	s.recognize(t)

	if got := s.model.getReadCount(); got != 3 {
		t.Errorf("%d pages were read, want the second page alone read again", got)
	}
	s.checkNoTask(t)
	s.checkFolder(t, getBookFileName())
}

func TestAFailedFileIsReadAgainOnceItChangedOrAPersonAsks(t *testing.T) {
	for _, tc := range []struct {
		name          string
		content       string
		isUserStarted bool
		reads         int
	}{
		{"the unchanged file in the background", bookContent, false, 0},
		{"the changed file in the background", bookContent + " scanned again", false, 2},
		{"the unchanged file a person asks for", bookContent, true, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newScene(t)
			rec := newPartialRecord()
			rec.Failure = "the model ran out of memory"
			setRecord(t, s.space.Folder, rec)
			s.space.Vault.SetFile(book, tc.content)

			if _, err := s.run(t.Context(), Request{Vault: "Physics", Path: book, IsUserStarted: tc.isUserStarted}); err != nil {
				t.Fatal(err)
			}

			if got := s.model.getReadCount(); got != tc.reads {
				t.Errorf("%d pages were read, want %d", got, tc.reads)
			}
			if puts := s.space.Texts.ListPuts(); (len(puts) == 1) != (tc.reads > 0) {
				t.Errorf("the versions put are %+v after %d pages read", puts, tc.reads)
			}
			s.checkNoTask(t)
		})
	}
}

func TestTheFailureOfAFileThatCannotBeOpenedIsRecorded(t *testing.T) {
	s := newScene(t)
	s.scans.openErr = errBoom
	setRecord(t, s.space.Folder, &progress.Record{Path: book, InputHash: "other", PageCount: 9})

	if _, err := s.run(t.Context(), Request{Vault: "Physics", Path: book}); !errors.Is(err, errBoom) {
		t.Fatalf("the run returned %v, want %v", err, errBoom)
	}

	if rec := s.readRecord(t); !rec.HasFailed(domain.HashContent([]byte(bookContent))) || rec.Failure != "open the file: boom" || rec.PageCount != 0 {
		t.Errorf("the record is %+v, want the failure of the bytes of now", rec)
	}
}

func TestARemovedFileHasNoTaskAndNoRecord(t *testing.T) {
	const other = "books/atlas.pdf"
	for _, tc := range []struct {
		name string
		kept [][]progress.Part
		gone func(s *scene, cancel context.CancelFunc)
		want error
	}{
		{"before its run", newPartialRecord().Pages, func(s *scene, _ context.CancelFunc) { s.space.Vault.RemoveFile(book) }, host.ErrNotExist},
		{"during its run", newPartialRecord().Pages, func(s *scene, _ context.CancelFunc) {
			s.space.Texts.SetError("PutVersion", host.ErrNotExist)
			s.model.onRecognize = func(context.Context) error {
				s.space.Vault.RemoveFile(book)
				return nil
			}
		}, host.ErrNotExist},
		{"during a run that is canceled", newPartialRecord().Pages, func(s *scene, cancel context.CancelFunc) {
			s.model.onRecognize = func(ctx context.Context) error {
				s.space.Vault.RemoveFile(book)
				cancel()
				return ctx.Err()
			}
		}, context.Canceled},
		{"during the run of a blank scan", nil, func(s *scene, _ context.CancelFunc) {
			s.model.isBlank = true
			s.model.onRecognize = func(context.Context) error {
				s.space.Vault.RemoveFile(book)
				return nil
			}
		}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newScene(t)
			partial := newPartialRecord()
			partial.Pages = tc.kept
			setRecord(t, s.space.Folder, partial)
			setRecord(t, s.space.Folder, &progress.Record{Path: other, InputHash: "h1", Failure: "failed before"})
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			tc.gone(s, cancel)

			if _, err := s.run(ctx, Request{Vault: "Physics", Path: book, IsUserStarted: true}); !errors.Is(err, tc.want) {
				t.Errorf("the run returned %v, want %v", err, tc.want)
			}

			if names := s.space.Folder.ListNames(); slices.Contains(names, getBookRecordName()) || !slices.Contains(names, progress.GetRecordName(other)) {
				t.Errorf("the folder holds %v, want the record of %s without that of %s", names, other, book)
			}
			s.checkNoTask(t)
		})
	}
}

func TestARecordOfARemovedFileThatCannotBeDeletedIsReported(t *testing.T) {
	s := newScene(t)
	s.space.Vault.RemoveFile(book)
	s.space.Folder.SetError("Delete", errBoom)

	if _, err := s.run(t.Context(), Request{Vault: "Physics", Path: book}); !errors.Is(err, host.ErrNotExist) {
		t.Errorf("the run returned %v, want %v", err, host.ErrNotExist)
	}

	if got := s.getReportedErrors(); !slices.Equal(got, []string{"delete the progress of " + book}) {
		t.Errorf("reported %q, want the failed delete", got)
	}
}

// recordedFolder records how many pages each progress record written holds.
type recordedFolder struct {
	*testsupport.Folder
	pageCounts []int
}

func (f *recordedFolder) Write(ctx context.Context, name string, content []byte) error {
	if progress.IsRecordName(name) {
		rec, err := progressjson.Codec{}.ParseRecord(content)
		if err != nil {
			return err
		}
		f.pageCounts = append(f.pageCounts, len(rec.Pages))
	}
	return f.Folder.Write(ctx, name, content)
}

func TestARunKeepsItsPagesAfterEachBatchAndCountsThemOnItsTask(t *testing.T) {
	s := newScene(t)
	s.scans.pages = 9
	folder := &recordedFolder{Folder: s.space.Folder}
	hosted := s.newHost()
	hosted.Store = func(domain.VaultID) Folder { return folder }
	s.connect(t, hosted)

	s.recognize(t)

	if !slices.Equal(folder.pageCounts, []int{8}) {
		t.Errorf("records of %v pages were written, want one of 8", folder.pageCounts)
	}
	want := make([]host.Task, 0, 10)
	for count := range int64(10) {
		want = append(want, host.Task{
			ID: bookTask, Title: "task.recognize", Params: map[string]string{"file": "scan.pdf"}, Detail: book, CompletedCount: count, TotalCount: 9, IsUserStarted: true,
		})
	}
	if reports := s.queue.ListReports(); !reflect.DeepEqual(reports, want) {
		t.Errorf("the tasks reported are\n%+v\nwant\n%+v", reports, want)
	}
}

func TestARunReturnsTheErrorAndShowsItOnItsTask(t *testing.T) {
	for _, tc := range []struct {
		name string
		fail func(s *scene)
		want string
	}{
		{"the file cannot be read", func(s *scene) { s.space.Vault.SetError("Read", errBoom) }, "read books/scan.pdf: boom"},
		{"the record cannot be read", func(s *scene) { s.space.Folder.SetError("Read", errBoom) }, "read the recognition of books/scan.pdf: boom"},
		{"the queue gives no turn", func(s *scene) { s.queue.SetError("EnqueueWork", errBoom) }, "wait for a turn to recognize books/scan.pdf: boom"},
		{"the file cannot be opened", func(s *scene) { s.scans.openErr = errBoom }, "open the file: boom"},
		{"the model cannot be opened", func(s *scene) { s.modelErr = errBoom }, "open the recognizer: boom"},
		{"a page cannot be drawn", func(s *scene) { s.scans.drawErr = errBoom }, "boom"},
		{"the pages cannot be kept", func(s *scene) {
			s.scans.pages = 8
			s.space.Folder.SetError("Write "+getBookRecordName(), errBoom)
		}, "keep the progress of the recognition of books/scan.pdf: boom"},
		{"the text cannot be written", func(s *scene) { s.space.Folder.SetError("Write "+getBookFileName(), errBoom) }, "boom"},
		{"the version cannot be put", func(s *scene) { s.space.Texts.SetError("PutVersion", errBoom) }, "report the recognition of books/scan.pdf: boom"},
		{"the record cannot be deleted", func(s *scene) { s.space.Folder.SetError("Delete", errBoom) }, "boom"},
		{"the reason of a blank scan cannot be kept", func(s *scene) {
			s.model.isBlank = true
			s.space.Folder.SetError("Write", errBoom)
		}, "keep the progress of the recognition of books/scan.pdf: boom"},
		{"the document cannot be closed", func(s *scene) { s.scans.closeErr = errBoom }, "boom"},
		{"the model cannot be closed", func(s *scene) { s.model.closeErr = errBoom }, "boom"},
		{"the turn ended with an error", func(s *scene) { s.queue.SetError("Release", errBoom) }, "boom"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newScene(t)
			tc.fail(s)

			_, err := s.run(t.Context(), Request{Vault: "Physics", Path: book, IsUserStarted: true})

			if !errors.Is(err, errBoom) || !strings.HasPrefix(err.Error(), tc.want) {
				t.Errorf("the run returned %v, want %s", err, tc.want)
			}
			want := "error.notRecognized"
			if s.scans.openErr != nil {
				want = "error.unreadableFile"
			}
			if tasks := s.queue.ListTasks(); len(tasks) != 1 || tasks[0].FailureReason != want {
				t.Errorf("the tasks are %+v, want that of the run failed with %s", tasks, want)
			}
		})
	}
}

func TestATaskThatLacksAModelNamesTheModel(t *testing.T) {
	s := newScene(t)
	s.modelErr = &ports.ModelError{Role: "layout", Model: "pp-doclayout", Err: errBoom}

	_, err := s.run(t.Context(), Request{Vault: "Physics", Path: book, IsUserStarted: true})

	if !errors.Is(err, errBoom) {
		t.Errorf("the run returned %v, want %v", err, errBoom)
	}
	want := host.Task{
		ID: bookTask, Title: "task.recognize", Detail: book, FailureReason: "error.modelUnavailable", IsUserStarted: true,
		Params: map[string]string{"file": "scan.pdf", "model": "pp-doclayout"},
	}
	if tasks := s.queue.ListTasks(); !reflect.DeepEqual(tasks, []host.Task{want}) {
		t.Errorf("the tasks are %+v, want %+v", tasks, want)
	}
}

func TestARunWhoseTaskCannotBeShownFails(t *testing.T) {
	for _, tc := range []struct {
		name  string
		fail  func(s *scene)
		reads int
	}{
		{"at its start", func(s *scene) { s.queue.SetError("ReportTask", errBoom) }, 0},
		{"after a page", func(s *scene) {
			s.model.onRecognize = func(context.Context) error {
				s.queue.SetError("ReportTask", errBoom)
				return nil
			}
		}, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newScene(t)
			tc.fail(s)

			if _, err := s.run(t.Context(), Request{Vault: "Physics", Path: book}); !errors.Is(err, errBoom) {
				t.Errorf("the run returned %v, want %v", err, errBoom)
			}
			if got := s.model.getReadCount(); got != tc.reads {
				t.Errorf("%d pages were read, want %d", got, tc.reads)
			}
			if rec := s.readRecord(t); rec.Failure != errBoom.Error() {
				t.Errorf("the record is %+v, want the reason %v", rec, errBoom)
			}
		})
	}
}

func TestARunWhoseTurnEndsWithAnErrorReturnsItsResult(t *testing.T) {
	errDenied := errors.New("permission denied")
	for _, reportErr := range []error{nil, errBoom} {
		s := newScene(t)
		hosted := s.newHost()
		hosted.Queue = releaseQueue{Queue: s.queue, onRelease: func() error {
			s.queue.SetError("ReportTask", reportErr)
			return errDenied
		}}
		s.connect(t, hosted)

		res, err := s.run(t.Context(), Request{Vault: "Physics", Path: book})

		if res != (Result{Pages: 2}) || !errors.Is(err, errDenied) || (reportErr != nil && !errors.Is(err, reportErr)) {
			t.Errorf("the run returned %+v, %v, want two pages, %v and %v", res, err, errDenied, reportErr)
		}
	}
}

func TestARunWhoseTaskCannotBeFinishedReturnsItsResultAndTheError(t *testing.T) {
	s := newScene(t)
	s.queue.SetError("FinishTask", errBoom)

	if res, err := s.run(t.Context(), Request{Vault: "Physics", Path: book}); !errors.Is(err, errBoom) || res.Pages != 2 {
		t.Errorf("the run returned %+v, %v, want two pages and %v", res, err, errBoom)
	}
}

func TestACanceledRunEndsItsTaskWithoutAFailure(t *testing.T) {
	s := newScene(t)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	s.model.onRecognize = func(ctx context.Context) error {
		cancel()
		return ctx.Err()
	}

	if _, err := s.run(ctx, Request{Vault: "Physics", Path: book, IsUserStarted: true}); !errors.Is(err, context.Canceled) {
		t.Errorf("the run returned %v, want %v", err, context.Canceled)
	}

	s.checkNoTask(t)
	s.checkFolder(t)
}

// releaseQueue calls onRelease when a turn ends, and returns its error from the release of the turn.
type releaseQueue struct {
	*testsupport.Queue
	onRelease func() error
}

func (q releaseQueue) EnqueueWork(ctx context.Context, work host.Work) (host.Turn, error) {
	turn, err := q.Queue.EnqueueWork(ctx, work)
	return releaseTurn{Turn: turn, onRelease: q.onRelease}, err
}

type releaseTurn struct {
	host.Turn
	onRelease func() error
}

func (t releaseTurn) Release() error { return errors.Join(t.onRelease(), t.Turn.Release()) }

func TestARunCanceledAtTheEndOfItsTurnReturnsItsResult(t *testing.T) {
	for _, isBlank := range []bool{false, true} {
		s := newScene(t)
		s.model.isBlank = isBlank
		ctx, cancel := context.WithCancel(t.Context())
		hosted := s.newHost()
		hosted.Queue = releaseQueue{Queue: s.queue, onRelease: func() error {
			cancel()
			return context.Canceled
		}}
		s.connect(t, hosted)

		res, err := s.run(ctx, Request{Vault: "Physics", Path: book})
		cancel()

		if !errors.Is(err, context.Canceled) || res != (Result{Pages: 2, IsEmpty: isBlank}) {
			t.Errorf("the run returned %+v, %v, want two pages, empty %v, and %v", res, err, isBlank, context.Canceled)
		}
		s.checkNoTask(t)
	}
}

func TestARunPreparesTheDocumentsAndCountsItsPagesWhileItWaitsForItsTurn(t *testing.T) {
	s := newScene(t)
	s.scans.prepareErr = errBoom
	setRecord(t, s.space.Folder, newPartialRecord())
	letGo := s.queue.Hold()

	runEnd, _, err := s.recognitions.Start(t.Context(), Request{Vault: "Physics", Path: book})
	if err != nil {
		t.Fatal(err)
	}
	waitUntil(t, "the task counts the page kept", func() bool {
		tasks := s.queue.ListTasks()
		return len(tasks) == 1 && tasks[0].CompletedCount == 1 && tasks[0].TotalCount == 2
	})

	if prepares, reads := s.scans.getPrepareCount(), s.model.getReadCount(); prepares != 1 || reads != 0 {
		t.Errorf("the documents were prepared %d times and %d pages read before the turn, want 1 and 0", prepares, reads)
	}
	letGo()
	<-runEnd
	if got := s.getReportedErrors(); !slices.Equal(got, []string{"prepare the documents"}) {
		t.Errorf("reported %q, want the failed preparation", got)
	}
}

func TestEveryTurnIsReleased(t *testing.T) {
	for _, tc := range []struct {
		name          string
		isUserStarted bool
		fail          func(s *scene)
	}{
		{"of a run a person started", true, func(*scene) {}},
		{"of a run of the plugin", false, func(*scene) {}},
		{"of a file that cannot be opened", true, func(s *scene) { s.scans.openErr = errBoom }},
		{"of a model that cannot be opened", true, func(s *scene) { s.modelErr = errBoom }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newScene(t)
			tc.fail(s)

			if _, err := s.run(t.Context(), Request{Vault: "Physics", Path: book, IsUserStarted: tc.isUserStarted}); err != nil && !errors.Is(err, errBoom) {
				t.Fatal(err)
			}

			works, released := s.queue.ListWorks()
			if len(works) != 1 || released != 1 || works[0].IsUserStarted != tc.isUserStarted {
				t.Errorf("the run took the turns %+v and released %d, want one, started by a person %v", works, released, tc.isUserStarted)
			}
		})
	}
}

func TestRunsOfOnePathInTwoVaultsHaveTheirOwnTasksAndTexts(t *testing.T) {
	s := newScene(t)
	s.chemistry.Vault.SetFile(book, bookContent)
	started, release := s.blockModel()

	physicsEnd, _, err := s.recognitions.Start(t.Context(), Request{Vault: "Physics", Path: book})
	if err != nil {
		t.Fatal(err)
	}
	<-started
	chemistryEnd, isStarted, err := s.recognitions.Start(t.Context(), Request{Vault: "Chemistry", Path: book})
	if err != nil || !isStarted {
		t.Fatalf("the start in Chemistry returned %v, %v", isStarted, err)
	}

	if tasks := s.queue.ListTasks(); len(tasks) != 2 || tasks[0].ID != bookTask || tasks[1].ID != "recognize:Chemistry:"+book {
		t.Errorf("the tasks are %+v, want one for each vault", tasks)
	}
	release()
	<-physicsEnd
	<-chemistryEnd
	for _, space := range []*testsupport.Space{s.space, s.chemistry} {
		if puts := space.Texts.ListPuts(); len(puts) != 1 || !strings.HasPrefix(space.Folder.GetFile(puts[0].File), firstPageLines) {
			t.Errorf("the versions put in a vault are %+v, want its recognition", puts)
		}
	}
}

func TestARunWritesOnlyInTheVaultOfTheRequest(t *testing.T) {
	s := newScene(t)
	s.chemistry.Vault.SetFile(book, bookContent)

	if _, err := s.run(t.Context(), Request{Vault: "Chemistry", Path: book}); err != nil {
		t.Fatal(err)
	}

	if puts := s.chemistry.Texts.ListPuts(); len(puts) != 1 {
		t.Errorf("the versions put in Chemistry are %+v, want one", puts)
	}
	if puts := s.space.Texts.ListPuts(); len(puts) != 0 {
		t.Errorf("the versions put in the shown vault are %+v, want none", puts)
	}
	s.checkFolder(t)
}

func TestARunStaysInTheVaultShownAtItsStart(t *testing.T) {
	s := newScene(t)
	shown := s.space
	hosted := s.newHost()
	spaces := testsupport.NewSpaces(s.space, s.chemistry)
	get := func(id domain.VaultID) *testsupport.Space {
		if id == "" {
			return shown
		}
		return spaces.Get(id)
	}
	hosted.GetVault = func(id domain.VaultID) Files { return get(id).Vault }
	hosted.Store = func(id domain.VaultID) Folder { return get(id).Folder }
	hosted.GetTexts = func(id domain.VaultID) host.TextVersions { return get(id).Texts }
	s.connect(t, hosted)
	req, key, err := s.recognitions.claim(t.Context(), Request{Path: book})
	if err != nil {
		t.Fatal(err)
	}

	shown = s.chemistry
	if _, err := s.recognitions.runRecognition(t.Context(), req, func() { s.recognitions.release(key) }); err != nil {
		t.Fatal(err)
	}

	if puts, other := s.space.Texts.ListPuts(), s.chemistry.Texts.ListPuts(); len(puts) != 1 || len(other) != 0 {
		t.Errorf("the versions put are %+v in Physics and %+v in Chemistry, want one in Physics", puts, other)
	}
}

func TestStartShowsTheTaskAndReservesTheFileUntilTheRunEnds(t *testing.T) {
	s := newScene(t)
	started, release := s.blockModel()

	runEnd, isStarted, err := s.recognitions.Start(t.Context(), Request{Path: book, IsUserStarted: true})

	if err != nil || !isStarted {
		t.Fatalf("Start = %v, %v", isStarted, err)
	}
	want := host.Task{ID: bookTask, Title: "task.recognize", Params: map[string]string{"file": "scan.pdf"}, Detail: book, IsUserStarted: true}
	if reports := s.queue.ListReports(); len(reports) == 0 || !reflect.DeepEqual(reports[0], want) {
		t.Errorf("the tasks reported right after Start are %+v, want first %+v", reports, want)
	}
	<-started
	if isRunning, err := s.recognitions.IsRunning(t.Context(), "", book); err != nil || !isRunning {
		t.Errorf("IsRunning during the run = %v, %v, want true", isRunning, err)
	}
	if ch, isStarted, err := s.recognitions.Start(t.Context(), Request{Vault: "Physics", Path: book}); ch != nil || isStarted || err != nil {
		t.Errorf("a second Start = %v, %v, %v, want nothing started", ch, isStarted, err)
	}
	release()
	<-runEnd
	if isRunning, err := s.recognitions.IsRunning(t.Context(), "Physics", book); err != nil || isRunning {
		t.Errorf("IsRunning after the run = %v, %v, want false", isRunning, err)
	}
	if got := s.getReportedErrors(); len(got) != 0 {
		t.Errorf("reported %q, want nothing", got)
	}
}

func TestStartReportsTheFailureOfItsRun(t *testing.T) {
	s := newScene(t)
	s.modelErr = errBoom

	runEnd, _, err := s.recognitions.Start(t.Context(), Request{Vault: "Physics", Path: book})
	if err != nil {
		t.Fatal(err)
	}
	<-runEnd

	if got := s.getReportedErrors(); !slices.Equal(got, []string{"recognize " + book}) {
		t.Errorf("reported %q, want the failed run", got)
	}
}

func TestAStartWhoseTaskCannotBeShownStartsNothing(t *testing.T) {
	s := newScene(t)
	s.queue.SetError("ReportTask", errBoom)

	ch, isStarted, err := s.recognitions.Start(t.Context(), Request{Vault: "Physics", Path: book})

	if ch != nil || isStarted || !errors.Is(err, errBoom) {
		t.Errorf("Start = %v, %v, %v, want nothing started and %v", ch, isStarted, err, errBoom)
	}
	if isRunning, err := s.recognitions.IsRunning(t.Context(), "Physics", book); err != nil || isRunning {
		t.Errorf("IsRunning after the failed start = %v, %v, want false", isRunning, err)
	}
}

func TestTheErrorOfTheShownVaultIsReturned(t *testing.T) {
	s := newScene(t)
	s.space.Vault.SetError("GetVault", errBoom)

	if _, err := s.recognitions.GetVaultID(t.Context(), ""); !errors.Is(err, errBoom) {
		t.Errorf("GetVaultID = %v, want %v", err, errBoom)
	}
	if isRunning, err := s.recognitions.IsRunning(t.Context(), "", book); isRunning || !errors.Is(err, errBoom) {
		t.Errorf("IsRunning = %v, %v, want %v", isRunning, err, errBoom)
	}
	if ch, isStarted, err := s.recognitions.Start(t.Context(), Request{Path: book}); ch != nil || isStarted || !errors.Is(err, errBoom) {
		t.Errorf("Start = %v, %v, %v, want nothing started and %v", ch, isStarted, err, errBoom)
	}
}

// endingQueue calls onFinish before a task ends.
type endingQueue struct {
	*testsupport.Queue
	onFinish func()
}

func (q endingQueue) FinishTask(ctx context.Context, id string) error {
	q.onFinish()
	return q.Queue.FinishTask(ctx, id)
}

func TestTheFileIsNotRunningWhenItsTaskEnds(t *testing.T) {
	s := newScene(t)
	var running []bool
	hosted := s.newHost()
	hosted.Queue = endingQueue{Queue: s.queue, onFinish: func() {
		isRunning, err := s.recognitions.IsRunning(t.Context(), "Physics", book)
		if err != nil {
			t.Error(err)
		}
		running = append(running, isRunning)
	}}
	s.connect(t, hosted)

	s.recognize(t)

	if !slices.Equal(running, []bool{false}) {
		t.Errorf("IsRunning while the task ends = %v, want false once", running)
	}
}

func TestNewRequiresHostAndRecognizer(t *testing.T) {
	open := func(context.Context) (ports.Recognizer, error) { return &readModel{}, nil }
	for name, remove := range map[string]func(h *Host){
		"no vault":     func(h *Host) { h.GetVault = nil },
		"no store":     func(h *Host) { h.Store = nil },
		"no texts":     func(h *Host) { h.GetTexts = nil },
		"no queue":     func(h *Host) { h.Queue = nil },
		"no documents": func(h *Host) { h.Documents = nil },
		"no records":   func(h *Host) { h.Records = nil },
	} {
		hosted := newScene(t).newHost()
		remove(&hosted)
		if _, err := New(hosted, open); err == nil {
			t.Errorf("%s: a recognition was made", name)
		}
	}
	if _, err := New(newScene(t).newHost(), nil); err == nil {
		t.Error("a recognition was made with nothing to recognize with")
	}
}

func TestFindLiveDerivedVersionFollowsTheSourcesOfTheLiveVersion(t *testing.T) {
	recognized := domain.TextVersion{Path: book, PluginID: pluginID, Key: VersionKey}
	proofread := domain.TextVersion{Path: book, PluginID: "md.numen.tools.proofreading", Key: "proofread-1", Source: recognized.GetID()}
	ofTheFile, foreign := proofread, recognized
	ofTheFile.Source = ""
	foreign.PluginID = "md.numen.other"
	first := domain.TextVersion{Path: book, PluginID: "md.numen.other", Key: "a"}
	second := domain.TextVersion{Path: book, PluginID: "md.numen.other", Key: "b", Source: first.GetID()}
	first.Source = second.GetID()
	for _, tc := range []struct {
		name     string
		live     domain.TextVersionID
		versions []domain.TextVersion
		isFound  bool
	}{
		{"the recognition", recognized.GetID(), []domain.TextVersion{recognized}, true},
		{"a version made from the recognition", proofread.GetID(), []domain.TextVersion{recognized, proofread}, true},
		{"a version made from the file", ofTheFile.GetID(), []domain.TextVersion{recognized, ofTheFile}, false},
		{"the recognition of another plugin", foreign.GetID(), []domain.TextVersion{foreign}, false},
		{"two versions made from each other", first.GetID(), []domain.TextVersion{first, second}, false},
		{"no live version, as for a changed file", "", []domain.TextVersion{recognized}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newScene(t)
			s.space.Texts.SetVersions(book, tc.live, tc.versions...)

			version, isFound, err := s.recognitions.FindLiveDerivedVersion(t.Context(), "Physics", book, pluginID)

			if err != nil || isFound != tc.isFound {
				t.Fatalf("FindLiveDerivedVersion = %+v, %v, %v, want found %v", version, isFound, err, tc.isFound)
			}
			if isFound && version.GetID() != tc.live {
				t.Errorf("found the version %s, want the live %s", version.GetID(), tc.live)
			}
		})
	}
}
