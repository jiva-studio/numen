package recognize

import (
	"errors"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"

	"github.com/jiva-studio/numen/plugins/engines-speech/backend/domain/transcript"
	"github.com/jiva-studio/numen/plugins/engines-speech/backend/internal/adapter/hosttasks"
	"github.com/jiva-studio/numen/plugins/engines-speech/backend/internal/adapter/transcriptjson"
	"github.com/jiva-studio/numen/plugins/engines-speech/backend/internal/testsupport"
	"github.com/jiva-studio/numen/plugins/engines-speech/backend/ports"
)

var errStorage = errors.New("the store is unavailable")

func newWork(t *testing.T) (*work, *testsupport.Space, *testsupport.Queue) {
	t.Helper()
	space := testsupport.NewSpace("Lectures")
	queue := testsupport.NewQueue()
	tasks := hosttasks.New(queue, func(what string, err error) { t.Errorf("%s: %v", what, err) })
	return &work{
		job:      ports.Job{Vault: "Lectures", Path: "lecture.wav", Origin: ports.Resumed},
		fileHash: "hash", fileSize: 100, texts: space.Texts,
		state: stateFile{folder: space.Folder, format: transcriptjson.Codec{}, key: "hash-ru"},
		tasks: tasks, length: 10000,
	}, space, queue
}

func TestProgressRequiresTheMatchingPartialVersion(t *testing.T) {
	for name, version := range map[string]domain.TextVersion{
		"another plugin":   {PluginID: "other", Key: "hash-ru", IsPartial: true},
		"another language": {PluginID: pluginID, Key: "hash-en", IsPartial: true},
		"whole transcript": {PluginID: pluginID, Key: "hash-ru", IsPartial: false},
	} {
		t.Run(name, func(t *testing.T) {
			w, space, _ := newWork(t)
			space.Folder.SetFile("hash-ru.state.json", `{"ms":4000,"segments":4,"failure":"interrupted"}`)
			space.Texts.SetVersions(w.job.Path, "", version)
			if from, err := w.readProgress(t.Context()); err != nil || from != 0 {
				t.Fatalf("progress returned %d, %v, want a fresh start", from, err)
			}
			if got := space.Folder.GetFile("hash-ru.state.json"); got != `{"failure":"interrupted"}` {
				t.Errorf("the saved state is %s", got)
			}
		})
	}
}

func TestProgressWithOnlyOneCounterStillChecksTheVersion(t *testing.T) {
	for _, state := range []string{`{"ms":4000}`, `{"segments":4}`} {
		w, space, _ := newWork(t)
		space.Folder.SetFile("hash-ru.state.json", state)
		space.Texts.SetError("ListVersions", errStorage)
		if _, err := w.readProgress(t.Context()); !errors.Is(err, errStorage) {
			t.Errorf("reading %s returned %v, want the listing error", state, err)
		}
		if got := space.Folder.GetFile("hash-ru.state.json"); got != state {
			t.Errorf("the saved state changed to %s", got)
		}
	}
}

func TestProgressSkipsVersionLookupWithBothCountersAtZero(t *testing.T) {
	w, space, _ := newWork(t)
	space.Texts.SetError("ListVersions", errStorage)
	space.Folder.SetFile("hash-ru.state.json", `{"failure":"interrupted"}`)
	if from, err := w.readProgress(t.Context()); err != nil || from != 0 {
		t.Errorf("progress returned %d, %v, want zero", from, err)
	}
}

func TestProgressReportsStorageErrors(t *testing.T) {
	for _, call := range []string{"Read", "Delete"} {
		w, space, _ := newWork(t)
		space.Folder.SetFile("hash-ru.state.json", `{"ms":4000,"segments":4}`)
		space.Folder.SetError(call, errStorage)
		if _, err := w.readProgress(t.Context()); !errors.Is(err, errStorage) {
			t.Errorf("%s returned %v, want the storage error", call, err)
		}
	}
}

func TestBatchPublishesProgressAfterStoringTheSegments(t *testing.T) {
	w, space, queue := newWork(t)
	cues := []transcript.Cue{{Text: "first", From: 100, To: 900}}
	if err := w.storeBatch(t.Context(), cues, 1000); err != nil {
		t.Fatal(err)
	}
	if reports := queue.ListReports(); len(reports) != 1 || reports[0].CompletedCount != 1 || reports[0].TotalCount != 10 {
		t.Errorf("progress reports are %+v", reports)
	}
	if got := space.Folder.GetFile("hash-ru.state.json"); got != `{"ms":1000,"segments":1}` {
		t.Errorf("the saved state is %s", got)
	}
}

func TestFailedBatchKeepsTheLastStoredPosition(t *testing.T) {
	for _, call := range []string{"Read", "PutVersion partial"} {
		w, space, queue := newWork(t)
		const state = `{"ms":1000,"segments":1}`
		space.Folder.SetFile("hash-ru.state.json", state)
		space.Texts.SetText(w.job.Path, "hash-ru", domain.TextSegment{Text: "first"})
		space.Folder.SetError(call, errStorage)
		space.Texts.SetError(call, errStorage)
		cues := []transcript.Cue{{Text: "second", From: 1100, To: 1900}}
		if err := w.storeBatch(t.Context(), cues, 2000); !errors.Is(err, errStorage) {
			t.Errorf("%s returned %v, want the storage error", call, err)
		}
		if space.Folder.GetFile("hash-ru.state.json") != state || len(queue.ListReports()) != 0 || len(space.Texts.ListPuts()) != 0 {
			t.Errorf("%s advanced the transcript after a failure", call)
		}
	}
}

func TestFailedFinalWriteKeepsThePartialState(t *testing.T) {
	for _, call := range []string{"Read", "PutVersion whole"} {
		w, space, _ := newWork(t)
		const state = `{"ms":1000,"segments":1}`
		space.Folder.SetFile("hash-ru.state.json", state)
		space.Texts.SetText(w.job.Path, "hash-ru", domain.TextSegment{Text: "first"})
		space.Folder.SetError(call, errStorage)
		space.Texts.SetError(call, errStorage)
		if err := w.storeWhole(t.Context()); !errors.Is(err, errStorage) {
			t.Errorf("%s returned %v, want the storage error", call, err)
		}
		if space.Folder.GetFile("hash-ru.state.json") != state || len(space.Texts.ListPuts()) != 0 {
			t.Errorf("%s changed the transcript after a failure", call)
		}
	}
}

func TestResumeIgnoresTheFailureOfAnEarlierRun(t *testing.T) {
	w, space, _ := newWork(t)
	space.Folder.SetFile("hash-ru.state.json", `{"failure":"interrupted"}`)
	if skip, err := w.settleFailure(t.Context()); skip || err != nil {
		t.Errorf("resume returned %v, %v, want to continue", skip, err)
	}
}

func TestManualRetryReportsTheFailureToClearTheState(t *testing.T) {
	w, space, _ := newWork(t)
	w.job.Origin = ports.ByPerson
	space.Folder.SetFile("hash-ru.state.json", `{"failure":"interrupted"}`)
	space.Folder.SetError("Delete", errStorage)
	if skip, err := w.settleFailure(t.Context()); skip || !errors.Is(err, errStorage) {
		t.Errorf("manual retry returned %v, %v, want the storage error", skip, err)
	}
}

func TestTranscriptLookupReturnsTheHostError(t *testing.T) {
	w, space, _ := newWork(t)
	space.Texts.SetError("ListVersions", errStorage)
	if has, err := w.hasTranscript(t.Context()); has || !errors.Is(err, errStorage) {
		t.Errorf("the lookup returned %v, %v, want the host error", has, err)
	}
}
