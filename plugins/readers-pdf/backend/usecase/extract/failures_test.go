package extract_test

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/readers-pdf/backend/internal/testsupport"
	"github.com/jiva-studio/numen/plugins/readers-pdf/backend/pdf"
	"github.com/jiva-studio/numen/plugins/readers-pdf/backend/usecase/extract"
)

const textNotRead = "error.textNotRead"

var errDisk = errors.New("the disk is full")

// stubEngine reads a content as a book of one page with the content as its text.
type stubEngine struct {
	readErr  error
	boxesErr error
	mu       sync.Mutex
	contents []string
}

func newStubEngine() *stubEngine { return &stubEngine{} }

func (e *stubEngine) listContents() []string {
	e.mu.Lock()
	defer e.mu.Unlock()
	return slices.Clone(e.contents)
}

func (e *stubEngine) Read(raw []byte) (*pdf.Book, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.contents = append(e.contents, string(raw))
	if e.readErr != nil {
		return nil, e.readErr
	}
	return &pdf.Book{Text: string(raw), Pages: []pdf.Page{{Offset: 0}}}, nil
}

func (e *stubEngine) FindHighlights(*pdf.Book, []byte, []int) ([]pdf.HighlightBox, error) {
	return nil, e.boxesErr
}

func getFailureReasons(queue *testsupport.Queue) []string {
	var reasons []string
	for _, task := range queue.ListTasks() {
		reasons = append(reasons, task.FailureReason)
	}
	return reasons
}

func TestAFailureToWriteALayerIsReturnedAndShownInItsTask(t *testing.T) {
	for name, c := range map[string]struct {
		setError func(space *testsupport.Space, queue *testsupport.Queue)
	}{
		"no turn": {
			func(_ *testsupport.Space, queue *testsupport.Queue) { queue.SetError("EnqueueWork", errDisk) },
		},
		"the turn is not released": {
			func(_ *testsupport.Space, queue *testsupport.Queue) { queue.SetError("Release", errDisk) },
		},
		"the version is not recorded": {
			func(space *testsupport.Space, _ *testsupport.Queue) { space.Texts.SetError("PutVersion", errDisk) },
		},
	} {
		t.Run(name, func(t *testing.T) {
			space, queue := newSpaceWith("a.pdf", []byte("Alpha")), testsupport.NewQueue()
			c.setError(space, queue)
			writer := testsupport.NewWriter(t, testsupport.NewSpaces(space), queue, newStubEngine())

			err := writer.WriteMissingText(t.Context(), extract.Request{Vault: "vault", Path: "a.pdf"})

			if !errors.Is(err, errDisk) {
				t.Errorf("WriteMissingText = %v, want %v", err, errDisk)
			}
			if reasons := getFailureReasons(queue); !slices.Equal(reasons, []string{textNotRead}) {
				t.Errorf("the failed tasks are %q, want %q", reasons, textNotRead)
			}
			if works, releases := queue.ListWorks(); len(works) != releases {
				t.Errorf("%d turns of %d were released", releases, len(works))
			}
		})
	}
}

func TestAFileThatCannotBeReadIsAFailedTaskOfCreateTextOnly(t *testing.T) {
	space, queue := testsupport.NewSpace("vault"), testsupport.NewQueue()
	var reported []string
	writer := testsupport.NewReportingWriter(t, testsupport.NewSpaces(space), queue, newStubEngine(), func(_ string, err error) {
		reported = append(reported, err.Error())
	})
	request := extract.Request{Vault: "vault", Path: "missing.pdf"}

	if err := writer.WriteMissingText(t.Context(), request); err != nil {
		t.Errorf("WriteMissingText of a file that is not there = %v, want no error", err)
	}
	if reports := queue.ListReports(); len(reports) != 0 {
		t.Errorf("WriteMissingText of a file that is not there showed %+v, want no task", reports)
	}
	testsupport.CreateText(t, writer, request)

	if reasons := getFailureReasons(queue); !slices.Equal(reasons, []string{textNotRead}) {
		t.Errorf("the failed tasks of CreateText are %q, want one", reasons)
	}
	if !slices.Equal(reported, []string{"read missing.pdf: " + host.ErrNotExist.Error()}) {
		t.Errorf("reported %q, want the error that names the file", reported)
	}
}

func TestAnUnreadablePDFIsAFailedTaskAndNoError(t *testing.T) {
	for reason, engine := range map[string]*stubEngine{
		"read a.pdf: the PDF cannot be read: the disk is full":              {readErr: errDisk},
		"the PDF cannot be read: read the words of a.pdf: the disk is full": {boxesErr: errDisk},
	} {
		space, queue := newSpaceWith("a.pdf", []byte("Alpha")), testsupport.NewQueue()
		var reported []string
		writer := testsupport.NewReportingWriter(t, testsupport.NewSpaces(space), queue, engine, func(_ string, err error) {
			if !errors.Is(err, errDisk) {
				t.Errorf("reported %v, want the underlying disk failure", err)
			}
			reported = append(reported, err.Error())
		})

		if err := writer.WriteMissingText(t.Context(), extract.Request{Vault: "vault", Path: "a.pdf"}); err != nil {
			t.Errorf("WriteMissingText = %v, want no error", err)
		}

		if reasons := getFailureReasons(queue); !slices.Equal(reasons, []string{textNotRead}) || !slices.Equal(reported, []string{reason}) {
			t.Errorf("the failed tasks are %q and the reported errors %q, want %q and %q", reasons, reported, textNotRead, reason)
		}
	}
}

func TestAFileThatIsNoPDFOrIsEncryptedGetsNoTask(t *testing.T) {
	for _, readErr := range []error{pdf.ErrNotPDF, pdf.ErrEncrypted} {
		space, queue := newSpaceWith("a.pdf", []byte("Alpha")), testsupport.NewQueue()
		writer := testsupport.NewWriter(t, testsupport.NewSpaces(space), queue, &stubEngine{readErr: readErr})

		err := writer.WriteMissingText(t.Context(), extract.Request{Vault: "vault", Path: "a.pdf"})

		if tasks, puts := queue.ListTasks(), space.Texts.ListPuts(); err != nil || len(tasks) != 0 || len(puts) != 0 {
			t.Errorf("%v: WriteMissingText = %v with the tasks %+v and the versions %+v, want nothing", readErr, err, tasks, puts)
		}
	}
}

func TestATaskTheQueueCannotShowOrFinishIsReported(t *testing.T) {
	for call, want := range map[string]struct {
		what          []string
		versionsCount int
	}{
		"ReportTask": {[]string{"read the text of a.pdf", "show the task text:a.pdf"}, 0},
		"FinishTask": {[]string{"finish the task text:a.pdf"}, 1},
	} {
		space, queue := newSpaceWith("a.pdf", []byte("Alpha")), testsupport.NewQueue()
		queue.SetError(call, errDisk)
		var reported []string
		writer := testsupport.NewReportingWriter(t, testsupport.NewSpaces(space), queue, newStubEngine(), func(what string, err error) {
			if !errors.Is(err, errDisk) {
				t.Errorf("%q was reported with %v, want %v", what, err, errDisk)
			}
			reported = append(reported, what)
		})

		testsupport.CreateText(t, writer, extract.Request{Path: "a.pdf"})

		if !slices.Equal(reported, want.what) {
			t.Errorf("%s: reported %q, want %q", call, reported, want.what)
		}
		if puts := space.Texts.ListPuts(); len(puts) != want.versionsCount {
			t.Errorf("%s: the versions are %+v, want %d", call, puts, want.versionsCount)
		}
	}
}

func TestAFileWithALayerMadeFromItsContentGetsNoOther(t *testing.T) {
	made := domain.TextVersion{Path: "a.pdf", PluginID: testsupport.PluginID, Key: "layer", Kind: extract.TextKind, InputHash: domain.HashContent([]byte("Alpha"))}
	fromOther, ofOtherKind, ofAnotherText := made, made, made
	fromOther.InputHash = domain.HashContent([]byte("Beta"))
	ofOtherKind.Kind = "recognition"
	ofAnotherText.Source = "md.numen.ocr/scan"
	for name, c := range map[string]struct {
		version   domain.TextVersion
		isWritten bool
	}{
		"made from the content":     {made, false},
		"made from another content": {fromOther, true},
		"a version of another kind": {ofOtherKind, true},
		"made from another text":    {ofAnotherText, true},
	} {
		space := newSpaceWith("a.pdf", []byte("Alpha"))
		space.Texts.SetVersions("a.pdf", c.version)
		writer := testsupport.NewWriter(t, testsupport.NewSpaces(space), testsupport.NewQueue(), newStubEngine())

		if err := writer.WriteMissingText(t.Context(), extract.Request{Vault: "vault", Path: "a.pdf"}); err != nil {
			t.Errorf("%s: %v", name, err)
		}

		if puts := space.Texts.ListPuts(); (len(puts) == 1) != c.isWritten {
			t.Errorf("%s: the versions put are %+v, want a layer written: %v", name, puts, c.isWritten)
		}
	}
}

func TestAFailureToListTheVersionsIsReturned(t *testing.T) {
	space, queue := newSpaceWith("a.pdf", []byte("Alpha")), testsupport.NewQueue()
	space.Texts.SetError("ListVersions", errDisk)
	writer := testsupport.NewWriter(t, testsupport.NewSpaces(space), queue, newStubEngine())

	err := writer.WriteMissingText(t.Context(), extract.Request{Vault: "vault", Path: "a.pdf"})

	if !errors.Is(err, errDisk) || err.Error() != "read the text versions of a.pdf: the disk is full" {
		t.Errorf("WriteMissingText = %v, want the failure to read the versions", err)
	}
	if works, _ := queue.ListWorks(); len(works) != 0 {
		t.Errorf("the works are %+v, want none", works)
	}
}

// blockedFiles returns from a read after its context is canceled and the test releases it.
type blockedFiles struct {
	extract.Files
	started  chan struct{}
	canceled chan struct{}
	release  chan struct{}
}

func (f blockedFiles) Read(ctx context.Context, _ string) ([]byte, domain.FileStat, error) {
	close(f.started)
	<-ctx.Done()
	close(f.canceled)
	<-f.release
	return nil, domain.FileStat{}, ctx.Err()
}

func TestCloseWaitsForTheRunningLayer(t *testing.T) {
	files := blockedFiles{started: make(chan struct{}), canceled: make(chan struct{}), release: make(chan struct{})}
	space := testsupport.NewSpace("vault")
	writer := extract.NewWriter(
		func(domain.VaultID) extract.Files { return files },
		func(domain.VaultID) host.TextVersions { return space.Texts },
		testsupport.NewQueue(), newStubEngine(), func(what string, err error) { t.Errorf("%s: %v", what, err) })
	if err := writer.CreateText(t.Context(), extract.Request{Vault: "vault", Path: "a.pdf"}); err != nil {
		t.Fatal(err)
	}
	<-files.started

	closed := make(chan struct{})
	go func() {
		writer.Close()
		close(closed)
	}()
	<-files.canceled
	select {
	case <-closed:
		t.Error("Close returned before the running read was released")
	case <-time.After(50 * time.Millisecond):
	}
	close(files.release)
	<-closed
}

// failedSecondRead returns the file on its first read and an error on the second.
type failedSecondRead struct {
	extract.Files
	isRead  bool
	readErr error
}

func (f *failedSecondRead) Read(ctx context.Context, path string) ([]byte, domain.FileStat, error) {
	if f.isRead {
		return nil, domain.FileStat{}, f.readErr
	}
	f.isRead = true
	return f.Files.Read(ctx, path)
}

func TestAReadFailureAfterTheFirstReadSkipsTheLayer(t *testing.T) {
	for _, c := range []struct{ readErr, want error }{
		{host.ErrNotExist, nil},
		{errDisk, errDisk},
	} {
		space, queue := newSpaceWith("tiny.pdf", []byte("Alpha")), testsupport.NewQueue()
		files := &failedSecondRead{Files: space.Vault, readErr: c.readErr}
		writer := extract.NewWriter(
			func(domain.VaultID) extract.Files { return files },
			func(domain.VaultID) host.TextVersions { return space.Texts },
			queue, newStubEngine(), func(what string, err error) { t.Errorf("%s: %v", what, err) })
		t.Cleanup(writer.Close)
		err := writer.WriteMissingText(t.Context(), extract.Request{Vault: "vault", Path: "tiny.pdf"})
		if !errors.Is(err, c.want) {
			t.Errorf("WriteMissingText after %v = %v, want %v", c.readErr, err, c.want)
		}
		if puts := space.Texts.ListPuts(); len(puts) != 0 {
			t.Errorf("the versions are %+v, want none", puts)
		}
	}
}
