package texts_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/readers-epub/backend/internal/testsupport"
	"github.com/jiva-studio/numen/plugins/readers-epub/backend/usecase/texts"
)

const textNotRead = "error.textNotRead"

var errDisk = errors.New("the disk is full")

func getFailureReasons(queue *testsupport.Queue) []string {
	var reasons []string
	for _, task := range queue.ListTasks() {
		reasons = append(reasons, task.FailureReason)
	}
	return reasons
}

func TestAFailureToWriteATextIsReturnedAndShownInItsTask(t *testing.T) {
	raw := testsupport.CreateImageEpub(t)
	for name, c := range map[string]struct {
		setError func(space *testsupport.Space, queue *testsupport.Queue)
	}{
		"no turn": {
			func(_ *testsupport.Space, queue *testsupport.Queue) { queue.SetError("EnqueueWork", errDisk) },
		},
		"the turn is not released": {
			func(_ *testsupport.Space, queue *testsupport.Queue) { queue.SetError("Release", errDisk) },
		},
		"the text is not written": {
			func(space *testsupport.Space, _ *testsupport.Queue) { space.Folder.SetError("Write", errDisk) },
		},
		"the version is not recorded": {
			func(space *testsupport.Space, _ *testsupport.Queue) { space.Texts.SetError("PutVersion", errDisk) },
		},
	} {
		t.Run(name, func(t *testing.T) {
			space, queue := newSpaceWith("book.epub", raw), testsupport.NewQueue()
			c.setError(space, queue)
			writer := newWriter(t, testsupport.NewSpaces(space), queue)

			err := writer.WriteMissingText(t.Context(), texts.Request{Vault: "vault", Path: "book.epub"})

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
	writer := newReportingWriter(t, testsupport.NewSpaces(space), queue, func(_ string, err error) { reported = append(reported, err.Error()) })
	request := texts.Request{Vault: "vault", Path: "missing.epub"}

	if err := writer.WriteMissingText(t.Context(), request); err != nil {
		t.Errorf("WriteMissingText of a file that is not there = %v, want no error", err)
	}
	if reports := queue.ListReports(); len(reports) != 0 {
		t.Errorf("WriteMissingText of a file that is not there showed %+v, want no task", reports)
	}
	createText(t, writer, request)

	if reasons := getFailureReasons(queue); !slices.Equal(reasons, []string{textNotRead}) {
		t.Errorf("the failed tasks of CreateText are %q, want one", reasons)
	}
	if !slices.Equal(reported, []string{"read missing.epub: " + host.ErrNotExist.Error()}) {
		t.Errorf("reported %q, want the error that names the file", reported)
	}
}

// brokenFiles returns the book to the first read. The next one panics, as every call on a nil Vault does.
type brokenFiles struct{ texts.Vault }

func (f *brokenFiles) Read(ctx context.Context, path string) ([]byte, domain.FileStat, error) {
	files := f.Vault
	f.Vault = nil
	return files.Read(ctx, path)
}

func TestABookWhoseReadingPanicsIsAFailedTaskAndNoError(t *testing.T) {
	space, queue := newSpaceWith("book.epub", testsupport.CreateImageEpub(t)), testsupport.NewQueue()
	files := &brokenFiles{Vault: space.Vault}
	var reported []string
	writer := texts.NewWriter(
		func(domain.VaultID) texts.Vault { return files },
		func(domain.VaultID) host.TextVersions { return space.Texts },
		func(domain.VaultID) host.StoreWriter { return space.Folder },
		queue, func(_ string, err error) { reported = append(reported, err.Error()) })
	t.Cleanup(writer.Close)

	if err := writer.WriteMissingText(t.Context(), texts.Request{Vault: "vault", Path: "book.epub"}); err != nil {
		t.Errorf("WriteMissingText = %v, want no error", err)
	}

	want := "read book.epub: the book cannot be read: runtime error: invalid memory address or nil pointer dereference"
	if reasons := getFailureReasons(queue); !slices.Equal(reasons, []string{textNotRead}) || !slices.Equal(reported, []string{want}) {
		t.Errorf("the failed tasks are %q and the reported errors %q, want %q and %q", reasons, reported, textNotRead, want)
	}
}

func TestATaskTheQueueCannotShowOrFinishIsReported(t *testing.T) {
	raw := testsupport.CreateImageEpub(t)
	for call, want := range map[string]struct {
		what          []string
		versionsCount int
	}{
		"ReportTask": {[]string{"read the text of book.epub", "show the task text:book.epub"}, 0},
		"FinishTask": {[]string{"finish the task text:book.epub"}, 1},
	} {
		space, queue := newSpaceWith("book.epub", raw), testsupport.NewQueue()
		queue.SetError(call, errDisk)
		var reported []string
		writer := newReportingWriter(t, testsupport.NewSpaces(space), queue, func(what string, err error) {
			if !errors.Is(err, errDisk) {
				t.Errorf("%q was reported with %v, want %v", what, err, errDisk)
			}
			reported = append(reported, what)
		})

		createText(t, writer, texts.Request{Path: "book.epub"})

		if !slices.Equal(reported, want.what) {
			t.Errorf("%s: reported %q, want %q", call, reported, want.what)
		}
		if puts := space.Texts.ListPuts(); len(puts) != want.versionsCount {
			t.Errorf("%s: the versions are %+v, want %d", call, puts, want.versionsCount)
		}
	}
}

func TestAFileWithATextMadeFromItsContentGetsNoOther(t *testing.T) {
	raw := testsupport.CreateImageEpub(t)
	made := domain.TextVersion{Path: "book.epub", PluginID: testsupport.PluginID, Key: "text", Kind: texts.Kind, InputHash: domain.HashContent(raw)}
	fromOther, ofOtherKind, ofAnotherText := made, made, made
	fromOther.InputHash = domain.HashContent(testsupport.CreateGuidedEpub(t))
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
		space := newSpaceWith("book.epub", raw)
		space.Texts.SetVersions("book.epub", c.version)
		writer := newWriter(t, testsupport.NewSpaces(space), testsupport.NewQueue())

		if err := writer.WriteMissingText(t.Context(), texts.Request{Vault: "vault", Path: "book.epub"}); err != nil {
			t.Errorf("%s: %v", name, err)
		}

		if puts := space.Texts.ListPuts(); (len(puts) == 1) != c.isWritten {
			t.Errorf("%s: the versions put are %+v, want a text written: %v", name, puts, c.isWritten)
		}
	}
}

func TestAFailureToListTheVersionsIsReturned(t *testing.T) {
	raw := testsupport.CreateImageEpub(t)
	space, queue := newSpaceWith("book.epub", raw), testsupport.NewQueue()
	space.Texts.SetError("ListVersions", errDisk)
	writer := newWriter(t, testsupport.NewSpaces(space), queue)

	err := writer.WriteMissingText(t.Context(), texts.Request{Vault: "vault", Path: "book.epub"})

	if err == nil || err.Error() != "read the text versions of book.epub: the disk is full" {
		t.Errorf("WriteMissingText = %v, want the failure to read the versions", err)
	}
	if works, _ := queue.ListWorks(); len(works) != 0 {
		t.Errorf("the works are %+v, want none", works)
	}
}

// blockedFiles returns from a read after its context is canceled and the test releases it.
type blockedFiles struct {
	texts.Vault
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

func TestCloseWaitsForTheRunningText(t *testing.T) {
	files := blockedFiles{started: make(chan struct{}), canceled: make(chan struct{}), release: make(chan struct{})}
	space := testsupport.NewSpace("vault")
	writer := texts.NewWriter(
		func(domain.VaultID) texts.Vault { return files },
		func(domain.VaultID) host.TextVersions { return space.Texts },
		func(domain.VaultID) host.StoreWriter { return space.Folder },
		testsupport.NewQueue(), func(what string, err error) { t.Errorf("%s: %v", what, err) })
	if err := writer.CreateText(t.Context(), texts.Request{Vault: "vault", Path: "book.epub"}); err != nil {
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

// removedFiles returns the file to the first read and has no file in the next one.
type removedFiles struct {
	texts.Vault
	isRemoved bool
}

func (f *removedFiles) Read(ctx context.Context, path string) ([]byte, domain.FileStat, error) {
	if f.isRemoved {
		return nil, domain.FileStat{}, host.ErrNotExist
	}
	f.isRemoved = true
	return f.Vault.Read(ctx, path)
}

func TestAFileRemovedBeforeItsTurnIsNoError(t *testing.T) {
	space, queue := newSpaceWith("book.epub", testsupport.CreateImageEpub(t)), testsupport.NewQueue()
	files := &removedFiles{Vault: space.Vault}
	writer := texts.NewWriter(
		func(domain.VaultID) texts.Vault { return files },
		func(domain.VaultID) host.TextVersions { return space.Texts },
		func(domain.VaultID) host.StoreWriter { return space.Folder },
		queue, func(what string, err error) { t.Errorf("%s: %v", what, err) })
	t.Cleanup(writer.Close)

	if err := writer.WriteMissingText(t.Context(), texts.Request{Vault: "vault", Path: "book.epub"}); err != nil {
		t.Errorf("WriteMissingText = %v, want no error", err)
	}

	if puts := space.Texts.ListPuts(); len(puts) != 0 {
		t.Errorf("the versions are %+v, want none", puts)
	}
}
