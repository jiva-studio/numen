package service

import (
	"context"
	"image"
	"sync"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/tools"
	"github.com/jiva-studio/numen/plugins/engines-ocr/backend/domain/scan"
	"github.com/jiva-studio/numen/plugins/engines-ocr/backend/internal/adapter/pendingjson"
	"github.com/jiva-studio/numen/plugins/engines-ocr/backend/internal/adapter/progressjson"
	"github.com/jiva-studio/numen/plugins/engines-ocr/backend/internal/testsupport"
	"github.com/jiva-studio/numen/plugins/engines-ocr/backend/ports"
	"github.com/jiva-studio/numen/plugins/engines-ocr/backend/usecase/feed"
	"github.com/jiva-studio/numen/plugins/engines-ocr/backend/usecase/recognition"
)

const (
	// scanPath is the scan of the shown vault.
	scanPath = "books/scan.pdf"
	scanTask = "recognize:Physics:books/scan.pdf"
	// workDeadline is how long a recognition may run before the test fails.
	workDeadline = time.Minute
)

// drawnPage is a document of one page.
type drawnPage struct{}

func (drawnPage) GetPageCount() int  { return 1 }
func (drawnPage) HasTextLayer() bool { return false }
func (drawnPage) Close() error       { return nil }

func (drawnPage) RenderPage(int, int) (image.Image, error) {
	return image.NewRGBA(image.Rect(0, 0, 100, 100)), nil
}

// drawnPages opens every file as a document of one page.
type drawnPages struct{}

func (drawnPages) Prepare(func(error)) {}

func (drawnPages) Open(string, []byte) (recognition.Document, error) { return drawnPage{}, nil }

// blockingRecognizer reads a page as fixedRecognizer does once release is closed. The first page it reads closes
// startCh.
type blockingRecognizer struct {
	fixedRecognizer
	startCh   chan struct{}
	startOnce *sync.Once
	release   chan struct{}
}

func (r blockingRecognizer) Recognize(ctx context.Context, page image.Image) ([]scan.Block, error) {
	r.startOnce.Do(func() { close(r.startCh) })
	select {
	case <-r.release:
		return r.fixedRecognizer.Recognize(ctx, page)
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func newStubHost(space *testsupport.Space, queue host.Queue) recognition.Host {
	return recognition.Host{
		GetVault:  func(domain.VaultID) recognition.Files { return space.Vault },
		Store:     func(domain.VaultID) recognition.Folder { return space.Folder },
		GetTexts:  func(domain.VaultID) host.TextVersions { return space.Texts },
		Queue:     queue,
		Documents: drawnPages{},
		Records:   progressjson.Codec{},
		Report:    nil,
	}
}

func newFeeds(space *testsupport.Space) func(domain.VaultID) feed.Vault {
	return func(domain.VaultID) feed.Vault {
		return feed.Vault{Feed: space.NewReader(), Store: space.Folder, Pending: pendingjson.Codec{}, Records: progressjson.Codec{}}
	}
}

// toolFixture is the tool and the launcher over the vault Physics, which holds the scan, and a recognizer that waits
// for the test.
type toolFixture struct {
	space      *testsupport.Space
	queue      *testsupport.Queue
	recognizer blockingRecognizer
	launcher   *recognition.Launcher
	registry   *tools.Registry
}

func newToolFixture(t *testing.T) *toolFixture {
	t.Helper()
	s := &toolFixture{
		space: testsupport.NewSpace("Physics"), queue: testsupport.NewQueue(),
		recognizer: blockingRecognizer{startCh: make(chan struct{}), startOnce: &sync.Once{}, release: make(chan struct{})},
	}
	s.space.Vault.SetFile(scanPath, "%PDF the bytes of a scan")
	recognitions, err := recognition.New(newStubHost(s.space, s.queue), func(context.Context) (ports.Recognizer, error) { return s.recognizer, nil })
	if err != nil {
		t.Fatal(err)
	}
	s.launcher = recognition.NewLauncher(recognitions, PluginID, func(context.Context, domain.VaultID, string) {})
	t.Cleanup(s.launcher.Close)
	s.registry, err = newToolRegistry(s.launcher)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func (s *toolFixture) waitUntilStarted(t *testing.T) {
	t.Helper()
	select {
	case <-s.recognizer.startCh:
	case <-time.After(workDeadline):
		t.Fatalf("no page was read within %v; tasks %+v", workDeadline, s.queue.ListTasks())
	}
}

func waitUntil(t *testing.T, what string, condition func() bool) {
	t.Helper()
	deadline := time.After(workDeadline)
	for !condition() {
		select {
		case <-deadline:
			t.Fatalf("after %v still not: %s", workDeadline, what)
		case <-time.After(time.Millisecond):
		}
	}
}

func (s *toolFixture) finishRun(t *testing.T) {
	t.Helper()
	close(s.recognizer.release)
	waitUntil(t, "the recognition of the scan ended", func() bool {
		isRunning, err := s.launcher.IsRunning(t.Context(), "Physics", scanPath)
		return err == nil && !isRunning
	})
	s.launcher.Close()
}
