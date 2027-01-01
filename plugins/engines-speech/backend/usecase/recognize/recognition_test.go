package recognize

import (
	"context"
	"errors"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"

	"github.com/jiva-studio/numen/plugins/engines-speech/backend/domain/language"
	"github.com/jiva-studio/numen/plugins/engines-speech/backend/internal/adapter/audio/recordingsound"
	"github.com/jiva-studio/numen/plugins/engines-speech/backend/internal/adapter/hosttasks"
	"github.com/jiva-studio/numen/plugins/engines-speech/backend/internal/adapter/transcriptjson"
	"github.com/jiva-studio/numen/plugins/engines-speech/backend/internal/testsupport"
	"github.com/jiva-studio/numen/plugins/engines-speech/backend/ports"
	"github.com/jiva-studio/numen/plugins/engines-speech/backend/usecase/runs"
)

var errRecognition = errors.New("the operation failed")

type recognitionModel struct {
	testsupport.Recognizer
	onWait    func()
	openError error
}

func (m *recognitionModel) Wait(context.Context, language.Language) error {
	if m.onWait != nil {
		m.onWait()
	}
	return nil
}

func (m *recognitionModel) Use(context.Context, language.Language) (ports.Recognizer, func(), error) {
	return m, func() {}, nil
}

func (m *recognitionModel) OpenFile(code string) (ports.File, error) {
	if m.openError != nil {
		return nil, m.openError
	}
	return m.Recognizer.OpenFile(code)
}

type recognitionScene struct {
	deps  Deps
	job   ports.Job
	space *testsupport.Space
	queue *testsupport.Queue
	model *recognitionModel
	key   string
}

func newRecognitionScene(t *testing.T) *recognitionScene {
	t.Helper()
	spoken, err := language.Find("ru")
	if err != nil {
		t.Fatal(err)
	}
	job := ports.Job{Vault: "Lectures", Path: "lesson.wav", Spoken: spoken, Origin: ports.Resumed}
	space := testsupport.NewSpace(job.Vault)
	raw := testsupport.EncodeWAV(16000, 5000)
	space.Vault.SetFile(job.Path, raw)
	model := &recognitionModel{}
	queue := testsupport.NewQueue()
	deps := Deps{
		Files:    testsupport.NewSpaces(space),
		GetVault: func(domain.VaultID) Vault { return Vault{Folder: space.Folder, Texts: space.Texts} },
		Queue:    queue, Format: transcriptjson.Codec{}, Models: model,
		OpenRecording:     func(raw []byte) (Recording, error) { return recordingsound.Open(raw) },
		Tasks:             hosttasks.New(queue, func(what string, err error) { t.Errorf("%s: %v", what, err) }),
		WaitForDictations: func(context.Context) error { return nil },
		LockContent:       runs.New().LockContent,
	}
	return &recognitionScene{
		deps: deps, job: job, space: space, model: model, queue: queue,
		key: domain.HashContent([]byte(raw)) + "-ru",
	}
}

func (s *recognitionScene) transcribe(t *testing.T) error {
	t.Helper()
	return New(s.deps).Transcribe(t.Context(), s.job)
}

func TestRecognitionReportsTheRecordingSizeAndInitialProgress(t *testing.T) {
	s := newRecognitionScene(t)
	if err := s.transcribe(t); err != nil {
		t.Fatal(err)
	}
	size := int64(len(s.space.Vault.GetContent(s.job.Path)))
	puts := s.space.Texts.ListPuts()
	if len(puts) != 3 || puts[0].InputSize != size || puts[2].InputSize != size {
		t.Errorf("versions %+v, want the input size %d", puts, size)
	}
	reports := s.queue.ListReports()
	if len(reports) != 4 || reports[0].Title != "task.waitForModel" || reports[1].CompletedCount != 0 || reports[1].TotalCount != 5 {
		t.Errorf("task reports %+v", reports)
	}
}

func TestRecognitionStopsWhenTheFirstReadFails(t *testing.T) {
	s := newRecognitionScene(t)
	s.space.Vault.SetError("Read", errRecognition)
	if err := s.transcribe(t); !errors.Is(err, errRecognition) {
		t.Fatalf("recognition returned %v, want the read error", err)
	}
	if reports := s.queue.ListReports(); len(reports) != 0 {
		t.Errorf("the failed read started tasks %+v", reports)
	}
}

func TestRecognitionReturnsTheErrorAcquiringTheContentLock(t *testing.T) {
	s := newRecognitionScene(t)
	s.deps.LockContent = func(context.Context, domain.VaultID, string, func()) (func(), error) {
		return nil, errRecognition
	}
	if err := s.transcribe(t); !errors.Is(err, errRecognition) {
		t.Errorf("recognition returned %v, want the lock error", err)
	}
}

func TestRecognitionStopsWhenTheInitialVersionLookupFails(t *testing.T) {
	s := newRecognitionScene(t)
	s.space.Texts.SetError("ListVersions", errRecognition)
	if err := s.transcribe(t); !errors.Is(err, errRecognition) {
		t.Errorf("recognition returned %v, want the listing error", err)
	}
	if reports := s.queue.ListReports(); len(reports) != 0 {
		t.Errorf("the failed lookup started tasks %+v", reports)
	}
}

func TestRecognitionClearsStateForAnExistingWholeTranscript(t *testing.T) {
	s := newRecognitionScene(t)
	s.space.Texts.SetVersions(s.job.Path, "", domain.TextVersion{PluginID: pluginID, Key: s.key, Kind: "transcript"})
	s.space.Folder.SetFile(s.key+".state.json", `{"ms":1000,"segments":1}`)
	if err := s.transcribe(t); err != nil {
		t.Fatal(err)
	}
	if names := s.space.Folder.ListNames(); len(names) != 0 {
		t.Errorf("the folder keeps %v", names)
	}
	if reports := s.queue.ListReports(); len(reports) != 0 {
		t.Errorf("the completed transcript started tasks %+v", reports)
	}
}

func TestAutomaticRecognitionStopsWhenFailureHistoryIsUnreadable(t *testing.T) {
	s := newRecognitionScene(t)
	s.job.Origin = ports.Automatic
	s.space.Folder.SetError("Read", errRecognition)
	if err := s.transcribe(t); !errors.Is(err, errRecognition) {
		t.Errorf("recognition returned %v, want the storage error", err)
	}
	if reports := s.queue.ListReports(); len(reports) != 0 {
		t.Errorf("the failed lookup started tasks %+v", reports)
	}
}

func TestRecognitionChecksForAnotherTranscriptBeforeAndAfterWaiting(t *testing.T) {
	for _, afterWait := range []bool{false, true} {
		s := newRecognitionScene(t)
		publish := func() {
			s.space.Texts.SetVersions(s.job.Path, "", domain.TextVersion{PluginID: "other", Key: "external", Kind: "transcript"})
		}
		if afterWait {
			s.model.onWait = publish
		} else {
			publish()
		}
		if err := s.transcribe(t); err != nil {
			t.Fatal(err)
		}
		turns, releases := s.queue.ListWorks()
		wantTurns := 0
		if afterWait {
			wantTurns = 1
		}
		if releases != wantTurns || len(turns) != wantTurns || len(s.model.ListOpened()) != 0 {
			t.Errorf("published during wait %v, turns %d, releases %d, openings %v", afterWait, len(turns), releases, s.model.ListOpened())
		}
	}
}

func TestRecognitionReleasesTheTurnWhenTheSecondLookupFails(t *testing.T) {
	s := newRecognitionScene(t)
	s.model.onWait = func() { s.space.Texts.SetError("ListVersions", errRecognition) }
	if err := s.transcribe(t); !errors.Is(err, errRecognition) {
		t.Errorf("recognition returned %v, want the listing error", err)
	}
	if _, releases := s.queue.ListWorks(); releases != 1 {
		t.Errorf("released %d turns, want 1", releases)
	}
}

func TestRecognitionRejectsARecordingChangedDuringTheWait(t *testing.T) {
	s := newRecognitionScene(t)
	s.model.onWait = func() { s.space.Vault.SetFile(s.job.Path, testsupport.EncodeWAV(16000, 3000)) }
	if err := s.transcribe(t); !errors.Is(err, errChanged) {
		t.Errorf("recognition returned %v, want the changed recording error", err)
	}
	if puts := s.space.Texts.ListPuts(); len(puts) != 0 {
		t.Errorf("stored versions %+v for the changed recording", puts)
	}
}

func TestRecognitionReportsAReadFailureAfterWaiting(t *testing.T) {
	s := newRecognitionScene(t)
	s.model.onWait = func() { s.space.Vault.SetError("Read", errRecognition) }
	if err := s.transcribe(t); !errors.Is(err, errRecognition) {
		t.Errorf("recognition returned %v, want the second read error", err)
	}
}

func TestRecognitionReportsTheQueueError(t *testing.T) {
	s := newRecognitionScene(t)
	s.queue.SetError("EnqueueWork", errRecognition)
	if err := s.transcribe(t); !errors.Is(err, errRecognition) {
		t.Errorf("recognition returned %v, want the queue error", err)
	}
}

func TestRecognitionReportsTheTurnReleaseError(t *testing.T) {
	s := newRecognitionScene(t)
	s.queue.SetError("Release", errRecognition)
	if err := s.transcribe(t); !errors.Is(err, errRecognition) {
		t.Errorf("recognition returned %v, want the release error", err)
	}
}

func TestRecognitionReportsTheErrorOpeningTheRecording(t *testing.T) {
	s := newRecognitionScene(t)
	s.deps.OpenRecording = func([]byte) (Recording, error) { return nil, errRecognition }
	if err := s.transcribe(t); !errors.Is(err, errRecognition) {
		t.Errorf("recognition returned %v, want the recording error", err)
	}
	if len(s.model.ListOpened()) != 0 {
		t.Error("opened the model for an unreadable recording")
	}
}

func TestRecognitionReportsTheErrorOpeningTheModel(t *testing.T) {
	s := newRecognitionScene(t)
	s.model.openError = errRecognition
	if err := s.transcribe(t); !errors.Is(err, errRecognition) {
		t.Errorf("recognition returned %v, want the model error", err)
	}
}

func TestRecognitionClosesTheFileWhenDecodingFails(t *testing.T) {
	s := newRecognitionScene(t)
	s.model.OnPiece = func(int) error { return errRecognition }
	if err := s.transcribe(t); !errors.Is(err, errRecognition) {
		t.Fatalf("recognition returned %v, want the decoding error", err)
	}
	if count := s.model.CountOpen(); count != 0 {
		t.Errorf("the model has %d open files", count)
	}
}

func TestRecognitionYieldsToWaitingWorkAfterTheFirstBatch(t *testing.T) {
	s := newRecognitionScene(t)
	s.queue.SetContended()
	if err := s.transcribe(t); err != nil {
		t.Fatal(err)
	}
	if turns, releases := s.queue.ListWorks(); len(turns) != 2 || releases != 2 {
		t.Errorf("took %d turns and released %d, want two of each", len(turns), releases)
	}
}
