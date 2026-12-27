package transcribe

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/engines-transcription/backend/internal/testsupport"
)

func (s *scene) create(t *testing.T, vault domain.VaultID, path string) Outcome {
	t.Helper()
	out, err := s.requests.Create(t.Context(), vault, path)
	if err != nil {
		t.Fatalf("the request for %s in %s was rejected: %v", path, vault, err)
	}
	return out
}

func TestCreateReturnsBeforeTheTranscriptionEnds(t *testing.T) {
	s := newScene(t)
	started, release := s.blockModel()

	first := s.create(t, "Lectures", lecture)

	if want := (Outcome{TaskID: lectureTask, Path: lecture, State: "started"}); first != want {
		t.Fatalf("Create = %+v, want %+v", first, want)
	}
	<-started
	if !s.requests.IsRunning("Lectures", lecture) {
		t.Error("the transcription is not running")
	}
	second := s.create(t, "Lectures", lecture)
	if want := (Outcome{TaskID: lectureTask, Path: lecture, State: "running"}); second != want {
		t.Errorf("Create during the transcription = %+v, want %+v", second, want)
	}
	release()
	s.wait()
	checkTranscript(t, s.space, lecture, lectureText)
	if s.requests.IsRunning("Lectures", lecture) {
		t.Error("the ended transcription is still running")
	}
	if works, _ := s.queue.ListWorks(); len(works) != 1 || !works[0].IsUserStarted {
		t.Errorf("the works are %+v, want one started by a person", works)
	}
}

func TestCreateInBackgroundStartsWorkOfThePlugin(t *testing.T) {
	s := newScene(t)

	out, err := s.requests.CreateInBackground(t.Context(), "Lectures", lecture)
	s.wait()

	if err != nil || out.State != StateStarted {
		t.Errorf("CreateInBackground = %+v, %v, want started", out, err)
	}
	if works, _ := s.queue.ListWorks(); len(works) != 1 || works[0].IsUserStarted {
		t.Errorf("the works are %+v, want one the plugin started", works)
	}
}

func TestCreateRejectsWhatIsNoRecordingOfTheVault(t *testing.T) {
	s := newScene(t)
	s.space.Vault.SetFile("notes/plan.md", "# Plan\nRecord the lecture on tides.\n")
	s.chemistry.Vault.SetFile("assets/titration.wav", "RIFF the bytes of a titration lecture")
	for _, tc := range []struct {
		name  string
		vault domain.VaultID
		path  string
		want  error
	}{
		{"no vault", "", lecture, errNoVault},
		{"a recording that is not there", "Lectures", "assets/missing.wav", errNotFound},
		{"a note that is not there", "Lectures", "notes.md", errNotFound},
		{"a recording of another vault", "Lectures", "assets/titration.wav", errNotFound},
		{"a note", "Lectures", "notes/plan.md", errNoRecording},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := s.requests.Create(t.Context(), tc.vault, tc.path)

			if !errors.Is(err, tc.want) {
				t.Errorf("Create = %v, want %v", err, tc.want)
			}
			if tc.vault != "" && (err == nil || !strings.Contains(err.Error(), tc.path)) {
				t.Errorf("the error reads %v, want it to name %s", err, tc.path)
			}
			if reports := s.queue.ListReports(); len(reports) != 0 {
				t.Errorf("a rejected request reported the tasks %+v", reports)
			}
		})
	}
	if _, err := s.requests.Create(t.Context(), "Lectures", ""); err == nil || err.Error() != "path required" {
		t.Errorf("Create without a path = %v, want path required", err)
	}
}

func TestCreateReturnsTheErrorOfTheHost(t *testing.T) {
	for _, tc := range []struct {
		name string
		fail func(s *scene)
	}{
		{"the recording cannot be looked up", func(s *scene) { s.space.Vault.SetError("StatFile", errBoom) }},
		{"the versions cannot be listed", func(s *scene) { s.space.Texts.SetError("ListVersions", errBoom) }},
		{"the task cannot be shown", func(s *scene) { s.queue.SetError("ReportTask", errBoom) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newScene(t)
			tc.fail(s)

			out, err := s.requests.Create(t.Context(), "Lectures", lecture)

			if out != (Outcome{}) || !errors.Is(err, errBoom) || errors.Is(err, errNotFound) {
				t.Errorf("Create = %+v, %v, want %v alone", out, err, errBoom)
			}
		})
	}
}

func TestCreateAfterCloseIsRejected(t *testing.T) {
	s := newScene(t)
	s.transcriber.Close()

	if _, err := s.requests.Create(t.Context(), "Lectures", lecture); !errors.Is(err, errClosed) {
		t.Errorf("Create after Close = %v, want %v", err, errClosed)
	}
}

func TestCreateStartsNothingOnlyWhenTheLiveVersionIsMadeFromTheWholeTranscript(t *testing.T) {
	key := getLectureKey()
	whole := domain.TextVersion{Path: lecture, PluginID: PluginID, Key: key, Kind: textKind, File: key + ".jsonl"}
	partial := whole
	partial.File = key + ".partial.jsonl"
	proofread := domain.TextVersion{
		Path: lecture, PluginID: "md.numen.tools.proofreading", Key: "proofread-1", Source: whole.GetID(), Kind: textKind, File: "proofread-1.jsonl",
	}
	proofreadFile, foreign, cycle := proofread, whole, proofread
	proofreadFile.Source = ""
	foreign.PluginID = "md.numen.other"
	cycle.Source = cycle.GetID()
	for _, tc := range []struct {
		name     string
		live     domain.TextVersionID
		versions []domain.TextVersion
		isDone   bool
	}{
		{"the whole transcript", whole.GetID(), []domain.TextVersion{whole}, true},
		{"a version made from the whole transcript", proofread.GetID(), []domain.TextVersion{whole, proofread}, true},
		{"the partial transcript", partial.GetID(), []domain.TextVersion{partial}, false},
		{"a version made from the partial transcript", proofread.GetID(), []domain.TextVersion{partial, proofread}, false},
		{"a version made from the recording", proofreadFile.GetID(), []domain.TextVersion{whole, proofreadFile}, false},
		{"the whole version of another plugin", foreign.GetID(), []domain.TextVersion{foreign}, false},
		{"a version made from itself", cycle.GetID(), []domain.TextVersion{cycle}, false},
		{"no live version, as for a changed recording", "", []domain.TextVersion{whole}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newScene(t)
			s.space.Texts.SetVersions(lecture, tc.live, tc.versions...)
			s.space.Folder.SetFile(key+".jsonl", heardLine)

			out := s.create(t, "Lectures", lecture)
			s.wait()

			want := Outcome{TaskID: lectureTask, Path: lecture, State: "started"}
			if tc.isDone {
				want.State, want.Version = "done", string(tc.live)
			}
			if out != want {
				t.Errorf("Create = %+v, want %+v", out, want)
			}
			reads, reports := s.space.Vault.ListReads(), s.queue.ListReports()
			if tc.isDone && (len(reads) != 0 || len(reports) != 0) {
				t.Errorf("the request read %v and reported the tasks %+v, want neither", reads, reports)
			}
		})
	}
}

func TestCreateDuringARunReportsItRunningOverAWholeTranscript(t *testing.T) {
	s := newScene(t)
	key := getLectureKey()
	whole := domain.TextVersion{Path: lecture, PluginID: PluginID, Key: key, File: key + ".jsonl"}
	s.space.Texts.SetVersions(lecture, whole.GetID(), whole)
	started, release := s.blockModel()
	if _, err := s.transcriber.Start(t.Context(), "", lecture); err != nil {
		t.Fatal(err)
	}
	<-started

	out := s.create(t, "Lectures", lecture)

	if want := (Outcome{TaskID: lectureTask, Path: lecture, State: "running"}); out != want {
		t.Errorf("Create during the run of the shown vault = %+v, want %+v", out, want)
	}
	release()
	s.wait()
}

func TestCreateLooksForTheVersionInTheVaultOfTheRequest(t *testing.T) {
	s := newScene(t)
	s.chemistry.Vault.SetFile(lecture, lectureSound)
	key := getLectureKey()
	whole := domain.TextVersion{Path: lecture, PluginID: PluginID, Key: key, File: key + ".jsonl"}
	s.chemistry.Texts.SetVersions(lecture, whole.GetID(), whole)

	inChemistry, inLectures := s.create(t, "Chemistry", lecture), s.create(t, "Lectures", lecture)
	s.wait()

	if inChemistry.State != "done" || inChemistry.Version != string(whole.GetID()) || inLectures.State != "started" {
		t.Errorf("Create = %+v in Chemistry and %+v in Lectures, want done and started", inChemistry, inLectures)
	}
}

func TestCreateTranscribesOnePathInTwoVaultsAtOnce(t *testing.T) {
	s := newScene(t)
	s.chemistry.Vault.SetFile(lecture, lectureSound)
	started, release := s.blockModel()

	s.create(t, "Lectures", lecture)
	<-started
	other := s.create(t, "Chemistry", lecture)

	if want := (Outcome{TaskID: "transcription:Chemistry:" + lecture, Path: lecture, State: "started"}); other != want {
		t.Errorf("Create in Chemistry = %+v, want %+v", other, want)
	}
	release()
	s.wait()
	checkTranscript(t, s.space, lecture, lectureText)
	checkTranscript(t, s.chemistry, lecture, lectureText)
}

// heldFiles reads a recording once release is closed.
type heldFiles struct {
	testsupport.Spaces
	release chan struct{}
}

func (f heldFiles) ReadFile(ctx context.Context, vault domain.VaultID, path string) ([]byte, error) {
	select {
	case <-f.release:
		return f.Spaces.ReadFile(ctx, vault, path)
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func TestCreateReturnsBeforeTheRecordingIsRead(t *testing.T) {
	s := newScene(t)
	files := heldFiles{Spaces: s.spaces, release: make(chan struct{})}
	hosted := s.newHost()
	hosted.Files = files
	s.connect(t, hosted)

	out := s.create(t, "Lectures", lecture)

	if out.State != StateStarted {
		t.Errorf("Create = %+v, want started", out)
	}
	close(files.release)
	s.wait()
	checkTranscript(t, s.space, lecture, lectureText)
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

func TestCreateWhenTheTaskEndsReturnsTheVersion(t *testing.T) {
	s := newScene(t)
	key := getLectureKey()
	whole := domain.TextVersion{Path: lecture, PluginID: PluginID, Key: key, File: key + ".jsonl"}
	hosted := s.newHost()
	var states []string
	hosted.Queue = endingQueue{Queue: s.queue, onFinish: func() {
		s.space.Texts.SetVersions(lecture, whole.GetID(), whole)
		out, err := s.requests.Create(t.Context(), "Lectures", lecture)
		if err != nil {
			t.Errorf("Create = %v", err)
		}
		states = append(states, out.State)
	}}
	s.connect(t, hosted)

	s.create(t, "Lectures", lecture)
	s.wait()

	if !slices.Equal(states, []string{StateDone}) {
		t.Errorf("Create while the task ends reported %v, want done", states)
	}
}

func TestGetShownVaultIDReturnsTheVaultTheHostShows(t *testing.T) {
	s := newScene(t)

	if shown, err := s.requests.GetShownVaultID(t.Context()); shown != "Lectures" || err != nil {
		t.Errorf("GetShownVaultID = %q, %v, want Lectures", shown, err)
	}
}
