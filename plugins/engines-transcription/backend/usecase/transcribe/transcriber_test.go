package transcribe

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/engines-transcription/backend/domain/speech"
)

func TestARunSavesTheTranscriptInBatchesAndThenWhole(t *testing.T) {
	s := newScene(t)
	key := getLectureKey()

	s.transcribe(t)

	segments := []domain.TextSegment{
		{Text: "first words\n", Selector: `{"t":[0,1]}`},
		{Text: "second words\n", Selector: `{"t":[1,2.5]}`},
	}
	batch := host.TextPut{Path: lecture, Key: key, Kind: "transcript", InputHash: key, InputSize: int64(len(lectureSound)), Segments: segments, IsPartial: true}
	whole := host.TextPut{Path: lecture, Key: key, Kind: "transcript", InputHash: key, InputSize: int64(len(lectureSound)), KeptSegmentCount: 2}
	if puts, want := s.space.Texts.ListPuts(), []host.TextPut{batch, whole}; !reflect.DeepEqual(puts, want) {
		t.Errorf("the versions put are %+v, want %+v", puts, want)
	}
	if got := s.space.Texts.ListSegments(lecture, key); !slices.Equal(got, segments) {
		t.Errorf("the text is %+v, want %+v", got, segments)
	}
	s.checkNoFile(t)
}

func TestARunOfASilentRecordingRecordsAnEmptyTranscript(t *testing.T) {
	s := newScene(t)
	s.model.words = map[int]string{}

	s.transcribe(t)

	checkTranscript(t, s.space, lecture, "")
}

func TestARunOfARecordingWithoutSpeechRecordsNoVersion(t *testing.T) {
	s := newScene(t)
	s.model.segments = nil

	s.transcribe(t)

	if puts := s.space.Texts.ListPuts(); len(puts) != 0 {
		t.Errorf("the versions put are %+v, want none", puts)
	}
	if tasks := s.queue.ListTasks(); len(tasks) != 0 {
		t.Errorf("the tasks %+v are still shown", tasks)
	}
}

func TestALongRecordingIsTranscribedInBatchesOfSixteenSegments(t *testing.T) {
	s := newScene(t)
	text := s.model.setSegments(17)

	s.transcribe(t)

	checkTranscript(t, s.space, lecture, text)
	if starts := s.model.segmentStarts; !slices.Equal(starts, []int{0, 16000, 17000}) {
		t.Errorf("the recording was asked for segments from %v, want from 0, 16000 and 17000", starts)
	}
	if counts := s.model.batchCounts; !slices.Equal(counts, []int{16, 16, 16}) {
		t.Errorf("the recording was asked for %v segments, want 16 each time", counts)
	}
}

func TestARunIsSkippedOnlyOverItsOwnWholeTranscript(t *testing.T) {
	otherKey, otherPlugin := newOwnVersion(false), newOwnVersion(false)
	otherKey.Key, otherPlugin.PluginID = "other", "md.numen.other"
	for _, tc := range []struct {
		name      string
		held      domain.TextVersion
		isSkipped bool
	}{
		{"the whole transcript", newOwnVersion(false), true},
		{"the partial transcript", newOwnVersion(true), false},
		{"the version of another recording", otherKey, false},
		{"the version of another plugin", otherPlugin, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newScene(t)
			s.space.Texts.SetText(lecture, tc.held.Key, heardBefore())
			s.space.Texts.SetVersions(lecture, tc.held.GetID(), tc.held)
			s.space.Folder.SetFile(getStateName(getLectureKey()), heardState)

			s.transcribe(t)

			if opened := s.model.getOpenedCount(); (opened == 0) != tc.isSkipped {
				t.Errorf("the recording was opened %d times, want it skipped: %v", opened, tc.isSkipped)
			}
			if puts := s.space.Texts.ListPuts(); (len(puts) == 0) != tc.isSkipped {
				t.Errorf("the versions put are %+v, want none: %v", puts, tc.isSkipped)
			}
			s.checkNoFile(t)
		})
	}
}

func TestARunResumesFromThePartialTranscript(t *testing.T) {
	s := newScene(t)
	s.interruptRun()
	unfinished := domain.TextSegment{Text: "a batch the state does not count\n"}
	s.space.Texts.SetText(lecture, getLectureKey(), heardBefore(), unfinished)

	s.transcribe(t)

	if starts := s.model.segmentStarts; len(starts) == 0 || starts[0] != 1000 {
		t.Errorf("the recording was asked for segments from %v, want from 1000 first", starts)
	}
	checkTranscript(t, s.space, lecture, "heard before\nsecond words\n")
}

func TestARunWithoutItsPartialTranscriptStartsFromTheBeginning(t *testing.T) {
	s := newScene(t)
	s.space.Folder.SetFile(getStateName(getLectureKey()), heardState)

	s.transcribe(t)

	if starts := s.model.segmentStarts; len(starts) == 0 || starts[0] != 0 {
		t.Errorf("the recording was asked for segments from %v, want from 0 first", starts)
	}
	checkTranscript(t, s.space, lecture, lectureText)
}

func TestARunRecordsItsVersionsInTheVaultOfTheRequest(t *testing.T) {
	s := newScene(t)
	s.chemistry.Vault.SetFile(lecture, lectureSound)

	if err := s.run(t, "Chemistry", lecture); err != nil {
		t.Fatal(err)
	}

	checkTranscript(t, s.chemistry, lecture, lectureText)
	if puts, names := s.space.Texts.ListPuts(), s.space.Folder.ListNames(); len(puts) != 0 || len(names) != 0 {
		t.Errorf("the shown vault got the versions %+v and the files %v, want none", puts, names)
	}
}

func TestARunReturnsTheErrorAndShowsItOnItsTask(t *testing.T) {
	key := getLectureKey()
	for _, tc := range []struct {
		name   string
		fail   func(s *scene)
		puts   int
		reason string
	}{
		{"the recording cannot be read", func(s *scene) { s.space.Vault.SetError("Read", errBoom) }, 0, "error.notTranscribed"},
		{"the state cannot be read", func(s *scene) { s.space.Folder.SetError("Read "+key+".state.json", errBoom) }, 0, "error.notTranscribed"},
		{"the queue gives no turn", func(s *scene) { s.queue.SetError("EnqueueWork", errBoom) }, 0, "error.notTranscribed"},
		{"the model cannot be opened", func(s *scene) { s.modelErr = errBoom }, 0, "error.modelUnavailable"},
		{"the recording cannot be opened", func(s *scene) { s.model.openErr = errBoom }, 0, "error.unreadableRecording"},
		{"the recording cannot be cut", func(s *scene) { s.model.segmentErr = errBoom }, 0, "error.notTranscribed"},
		{"a segment cannot be transcribed", func(s *scene) { s.model.transcribeErr = errBoom }, 0, "error.notTranscribed"},
		{"the partial version cannot be put", func(s *scene) { s.space.Texts.SetError("PutVersion partial", errBoom) }, 0, "error.notTranscribed"},
		{"the turn cannot be given back to other work", func(s *scene) {
			s.queue.SetContended()
			s.queue.SetError("Release", errBoom)
		}, 1, "error.notTranscribed"},
		{"the queue gives no second turn", func(s *scene) {
			s.queue.SetContended()
			s.model.onTranscribe = func() { s.queue.SetError("EnqueueWork", errBoom) }
		}, 1, "error.notTranscribed"},
		{"the state cannot be written", func(s *scene) { s.space.Folder.SetError("Write", errBoom) }, 1, "error.notTranscribed"},
		{"the versions cannot be listed", func(s *scene) { s.space.Texts.SetError("ListVersions", errBoom) }, 0, "error.notTranscribed"},
		{"the whole version cannot be put", func(s *scene) { s.space.Texts.SetError("PutVersion whole", errBoom) }, 1, "error.notTranscribed"},
		{"the recording cannot be closed", func(s *scene) { s.model.closeErr = errBoom }, 1, "error.notTranscribed"},
		{"the state cannot be deleted", func(s *scene) { s.space.Folder.SetError("Delete "+key+".state.json", errBoom) }, 2, "error.notTranscribed"},
		{"the turn ended with an error", func(s *scene) { s.queue.SetError("Release", errBoom) }, 2, "error.notTranscribed"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newScene(t)
			tc.fail(s)

			err := s.run(t, "Lectures", lecture)

			if !errors.Is(err, errBoom) {
				t.Fatalf("the run returned %v, want %v", err, errBoom)
			}
			if puts := s.space.Texts.ListPuts(); len(puts) != tc.puts {
				t.Errorf("the versions put are %+v, want %d", puts, tc.puts)
			}
			want := host.Task{ID: lectureTask, Title: "task.transcribe", Detail: lecture, FailureReason: tc.reason, IsUserStarted: true}
			if tasks := s.queue.ListTasks(); !reflect.DeepEqual(tasks, []host.Task{want}) {
				t.Errorf("the tasks are %+v, want %+v", tasks, want)
			}
		})
	}
}

func TestTheErrorOfARecordingNamesItsFileAndTheMoment(t *testing.T) {
	for _, tc := range []struct {
		name string
		fail func(m *heardModel)
		want string
		task string
	}{
		{
			"a recording that cannot be opened", func(m *heardModel) { m.openErr = errBoom },
			"assets/lecture.wav cannot be opened: boom", "error.unreadableRecording",
		},
		{
			"a recording that cannot be cut", func(m *heardModel) { m.segmentErr = errBoom },
			"transcribe assets/lecture.wav at 00:00:00.000: boom", "error.notTranscribed",
		},
		{
			"a segment that cannot be transcribed", func(m *heardModel) { m.transcribeErr = errBoom },
			"transcribe assets/lecture.wav at 00:00:00.000: boom", "error.notTranscribed",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newScene(t)
			tc.fail(s.model)

			if err := s.run(t, "Lectures", lecture); err == nil || err.Error() != tc.want {
				t.Errorf("the run returned %v, want %s", err, tc.want)
			}
			if tasks := s.queue.ListTasks(); len(tasks) != 1 || tasks[0].FailureReason != tc.task {
				t.Errorf("the tasks are %+v, want one failed with %s", tasks, tc.task)
			}
		})
	}
}

func TestTheTaskCountsTheSecondsHeard(t *testing.T) {
	const length = 1998
	s := newScene(t)
	s.model.segments[1].To = length*1000 + 999

	s.transcribe(t)

	loading := host.Task{ID: lectureTask, Title: "task.loadModels", Detail: lecture, IsUserStarted: true}
	start, first, last := loading, loading, loading
	start.Title, first.Title, last.Title = "task.transcribe", "task.transcribe", "task.transcribe"
	first.Unit, last.Unit = host.UnitSeconds, host.UnitSeconds
	first.TotalCount, last.TotalCount = length, length
	last.CompletedCount = length
	if reports, want := s.queue.ListReports(), []host.Task{start, loading, first, last}; !reflect.DeepEqual(reports, want) {
		t.Errorf("the tasks reported are\n%+v\nwant\n%+v", reports, want)
	}
	if tasks := s.queue.ListTasks(); len(tasks) != 0 {
		t.Errorf("the tasks %+v are still shown after the run", tasks)
	}
}

func TestATaskThatCannotBeShownIsReportedAndTheRunGoesOn(t *testing.T) {
	s := newScene(t)
	s.model.onTranscribe = func() {
		s.queue.SetError("ReportTask", errBoom)
		s.queue.SetError("FinishTask", errBoom)
	}

	s.transcribe(t)

	checkTranscript(t, s.space, lecture, lectureText)
	if got, want := s.getReportedErrors(), []string{"show the task " + lectureTask, "finish the task of " + lecture}; !slices.Equal(got, want) {
		t.Errorf("reported %q, want %q", got, want)
	}
}

func TestARunWaitsForItsTurn(t *testing.T) {
	s := newScene(t)
	release := s.queue.Hold()
	if _, err := s.transcriber.Start(t.Context(), "Lectures", lecture); err != nil {
		t.Fatal(err)
	}
	want := host.Task{ID: lectureTask, Title: "task.waitForModels", Detail: lecture, IsUserStarted: true}
	waitUntil(t, "the task waits for the models", func() bool { return reflect.DeepEqual(s.queue.ListTasks(), []host.Task{want}) })
	if opened := s.model.getOpenedCount(); opened != 0 {
		t.Errorf("the recording was opened %d times before the turn", opened)
	}

	release()
	s.wait()

	checkTranscript(t, s.space, lecture, lectureText)
}

func TestARunRequestsItsTurnAgainAfterEachBatchWhileOtherWorkWaits(t *testing.T) {
	for _, tc := range []struct {
		name        string
		isContended bool
		turns       int
	}{
		{"no other work waits", false, 1},
		{"other work waits", true, 3},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newScene(t)
			text := s.model.setSegments(2 * batchSize)
			if tc.isContended {
				s.queue.SetContended()
			}

			s.transcribe(t)

			checkTranscript(t, s.space, lecture, text)
			if works, released := s.queue.ListWorks(); len(works) != tc.turns || released != tc.turns {
				t.Errorf("the run took %d turns and released %d, want %d", len(works), released, tc.turns)
			}
		})
	}
}

func TestTheTurnOfAFailedRunIsReleased(t *testing.T) {
	s := newScene(t)
	s.model.openErr = errBoom

	if err := s.run(t, "Lectures", lecture); !errors.Is(err, errBoom) {
		t.Fatal(err)
	}

	if works, released := s.queue.ListWorks(); len(works) != 1 || released != 1 {
		t.Errorf("the run took %d turns and released %d, want 1", len(works), released)
	}
}

func TestTheQueueDistinguishesTheWorkOfAPersonFromTheWorkOfThePlugin(t *testing.T) {
	for _, tc := range []struct {
		name          string
		start         func(*Transcriber, context.Context, domain.VaultID, string) (bool, error)
		isUserStarted bool
	}{
		{"Start", (*Transcriber).Start, true},
		{"StartInBackground", (*Transcriber).StartInBackground, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newScene(t)

			if isStarted, err := tc.start(s.transcriber, t.Context(), "Lectures", lecture); err != nil || !isStarted {
				t.Fatalf("the start returned %v, %v", isStarted, err)
			}
			s.wait()

			checkTranscript(t, s.space, lecture, lectureText)
			if works, _ := s.queue.ListWorks(); len(works) != 1 || works[0].IsUserStarted != tc.isUserStarted {
				t.Errorf("the works are %+v, want one started by a person: %v", works, tc.isUserStarted)
			}
			for _, task := range s.queue.ListReports() {
				if task.IsUserStarted != tc.isUserStarted {
					t.Errorf("the task %+v is shown as started by a person: %v", task, task.IsUserStarted)
				}
			}
			waitUntil(t, "the ended task is not marked as work of the plugin", func() bool { return !s.transcriber.transcription.tasks.IsBackground(lectureTask) })
		})
	}
}

func TestStartReturnsBeforeTheRunEndsWithTheTaskShown(t *testing.T) {
	s := newScene(t)
	started, release := s.blockModel()

	isStarted, err := s.transcriber.Start(t.Context(), "Lectures", lecture)

	if err != nil || !isStarted {
		t.Fatalf("Start = %v, %v", isStarted, err)
	}
	if tasks := s.queue.ListTasks(); len(tasks) != 1 || tasks[0].Detail != lecture {
		t.Errorf("the tasks right after Start are %+v, want the one of the run", tasks)
	}
	<-started
	if isStarted, err := s.transcriber.Start(t.Context(), "Lectures", lecture); err != nil || isStarted {
		t.Errorf("a second start during the run returned %v, %v, want nothing started", isStarted, err)
	}
	release()
	s.wait()
	checkTranscript(t, s.space, lecture, lectureText)
	if got := s.getReportedErrors(); len(got) != 0 {
		t.Errorf("reported %q, want nothing", got)
	}
}

func TestAStartWhoseTaskCannotBeShownStartsNothing(t *testing.T) {
	s := newScene(t)
	s.queue.SetError("ReportTask", errBoom)

	isStarted, err := s.transcriber.Start(t.Context(), "Lectures", lecture)

	if isStarted || !errors.Is(err, errBoom) {
		t.Errorf("Start = %v, %v, want nothing started and %v", isStarted, err, errBoom)
	}
	if s.transcriber.isRunning("Lectures", lecture) {
		t.Error("the recording is still running")
	}
	s.wait()
	if err := s.run(t, "Lectures", lecture); !errors.Is(err, errBoom) {
		t.Errorf("a run whose task cannot be shown returned %v, want %v", err, errBoom)
	}
	if opened := s.model.getOpenedCount(); opened != 0 {
		t.Errorf("the recording was opened %d times, want never", opened)
	}
}

func TestStartWithoutAVaultTranscribesInTheShownOne(t *testing.T) {
	s := newScene(t)

	if _, err := s.transcriber.Start(t.Context(), "", lecture); err != nil {
		t.Fatal(err)
	}
	s.wait()

	checkTranscript(t, s.space, lecture, lectureText)
	if reports := s.queue.ListReports(); reports[0].ID != lectureTask {
		t.Errorf("the task is %s, want %s", reports[0].ID, lectureTask)
	}
	s.space.Vault.SetError("GetVault", errBoom)
	if isStarted, err := s.transcriber.Start(t.Context(), "", lecture); isStarted || !errors.Is(err, errBoom) {
		t.Errorf("Start without a shown vault = %v, %v, want %v", isStarted, err, errBoom)
	}
}

func TestAFailedRunInTheBackgroundIsReported(t *testing.T) {
	s := newScene(t)
	s.model.openErr = errBoom

	if _, err := s.transcriber.Start(t.Context(), "Lectures", lecture); err != nil {
		t.Fatalf("Start = %v, want the failure on the task alone", err)
	}
	waitUntil(t, "the failure is reported", func() bool { return len(s.getReportedErrors()) > 0 })

	if got := s.getReportedErrors(); !slices.Equal(got, []string{"transcribe " + lecture}) {
		t.Errorf("reported %q, want the failed run", got)
	}
}

func TestCloseCancelsTheRunAndNothingStartsAfterIt(t *testing.T) {
	s := newScene(t)
	started, _ := s.blockModel()
	if _, err := s.transcriber.Start(t.Context(), "Lectures", lecture); err != nil {
		t.Fatal(err)
	}
	<-started

	s.transcriber.Close()

	if tasks, reported := s.queue.ListTasks(), s.getReportedErrors(); len(tasks) != 0 || len(reported) != 0 {
		t.Errorf("the canceled run left the tasks %+v and reported %q, want neither", tasks, reported)
	}
	if names := s.space.Folder.ListNames(); len(names) != 0 {
		t.Errorf("the canceled run left the files %v, want none", names)
	}
	if isStarted, err := s.transcriber.Start(t.Context(), "Lectures", lecture); isStarted || !errors.Is(err, errClosed) {
		t.Errorf("Start after Close = %v, %v, want %v", isStarted, err, errClosed)
	}
}

func TestTwoCopiesOfOneRecordingShareOneRun(t *testing.T) {
	const backup = "backup/lecture.wav"
	s := newScene(t)
	s.space.Vault.SetFile(backup, lectureSound)
	s.space.Texts.SetCopy(lecture, backup)
	text := s.model.setSegments(2*batchSize + 4)
	release := s.queue.Hold()

	for _, path := range []string{lecture, backup} {
		if isStarted, err := s.transcriber.Start(t.Context(), "Lectures", path); err != nil || !isStarted {
			t.Fatalf("starting %s returned %v, %v", path, isStarted, err)
		}
	}
	waitUntil(t, "both copies wait", func() bool {
		return !slices.ContainsFunc(s.queue.ListTasks(), func(task host.Task) bool { return task.Title != "task.waitForModels" })
	})
	release()
	s.wait()

	if opened := s.model.getOpenedCount(); opened != 1 {
		t.Errorf("two copies of one recording were transcribed %d times, want one transcription", opened)
	}
	for _, path := range []string{lecture, backup} {
		if got := s.space.Texts.GetText(path, getLectureKey()); got != text {
			t.Errorf("the transcript of %s reads %q, want %q", path, got, text)
		}
	}
}

func (s *scene) failAfterFirstBatch(t *testing.T) {
	t.Helper()
	s.interruptRun()
	s.model.transcribeErr = errBoom
	if err := s.run(t, "Lectures", lecture); !errors.Is(err, errBoom) {
		t.Fatalf("the failing run returned %v, want %v", err, errBoom)
	}
	s.model.transcribeErr = nil
}

func TestAFailedRunKeepsItsProgressAndTheReason(t *testing.T) {
	s := newScene(t)

	s.failAfterFirstBatch(t)

	key := getLectureKey()
	if names := s.space.Folder.ListNames(); !slices.Equal(names, []string{key + ".state.json"}) {
		t.Fatalf("the folder holds %v, want the state alone", names)
	}
	var state struct {
		MS      int    `json:"ms"`
		Failure string `json:"failure"`
	}
	if err := json.Unmarshal([]byte(s.space.Folder.GetFile(key+".state.json")), &state); err != nil {
		t.Fatal(err)
	}
	if state.MS != 1000 || state.Failure != "transcribe assets/lecture.wav at 00:00:01.000: boom" {
		t.Errorf("the state is %+v, want 1000 ms and the error of the model", state)
	}
}

func TestOnlyAPersonStartsAFailedRecordingAgain(t *testing.T) {
	s := newScene(t)
	s.failAfterFirstBatch(t)
	s.model.segmentStarts = nil
	opened := s.model.opened

	if _, err := s.transcriber.StartInBackground(t.Context(), "Lectures", lecture); err != nil {
		t.Fatal(err)
	}
	s.wait()
	if s.model.opened != opened {
		t.Error("the plugin opened the failed recording again")
	}

	if _, err := s.transcriber.Start(t.Context(), "Lectures", lecture); err != nil {
		t.Fatal(err)
	}
	s.wait()

	if starts := s.model.segmentStarts; len(starts) == 0 || starts[0] != 1000 {
		t.Errorf("the recording was asked for segments from %v, want from 1000 first", starts)
	}
	checkTranscript(t, s.space, lecture, "heard before\nsecond words\n")
	s.checkNoFile(t)
}

func TestThePluginTranscribesARecordingAgainAfterTheHostStoredNoTranscript(t *testing.T) {
	s := newScene(t)
	s.space.Texts.SetError("PutVersion partial", errBoom)
	if err := s.run(t, "Lectures", lecture); !errors.Is(err, errBoom) {
		t.Fatalf("the run returned %v, want %v", err, errBoom)
	}
	s.space.Texts.SetError("PutVersion partial", nil)

	if _, err := s.transcriber.StartInBackground(t.Context(), "Lectures", lecture); err != nil {
		t.Fatal(err)
	}
	s.wait()

	checkTranscript(t, s.space, lecture, lectureText)
	s.checkNoFile(t)
}

func TestThePluginStartsAFailedRecordingAgainOnceItChanged(t *testing.T) {
	s := newScene(t)
	s.failAfterFirstBatch(t)
	s.space.Vault.SetFile(lecture, lectureSound+" edited")

	if _, err := s.transcriber.StartInBackground(t.Context(), "Lectures", lecture); err != nil {
		t.Fatal(err)
	}
	s.wait()

	checkTranscript(t, s.space, lecture, lectureText)
}

func TestTheEndOfARunIsNotifiedOnceTheRecordingCanBeClaimed(t *testing.T) {
	s := newScene(t)
	hosted := s.newHost()
	var ended []string
	hosted.NotifyRunEnd = func(_ context.Context, vault domain.VaultID, path string) {
		if s.transcriber.isRunning(vault, path) {
			t.Error("the recording still counts as running")
		}
		ended = append(ended, string(vault)+" "+path)
	}
	s.connect(t, hosted)

	s.transcribe(t)

	if !slices.Equal(ended, []string{"Lectures " + lecture}) {
		t.Errorf("the ends notified are %q, want that of the run", ended)
	}
}

// ownedModel is a model opened for one run, which counts its closes.
type ownedModel struct {
	*heardModel
	closes   int
	modelErr error
}

func (m *ownedModel) Close() error {
	m.closes++
	return m.modelErr
}

func TestARunWithASelectedModelKeepsItsOwnTranscriptAndClosesTheModel(t *testing.T) {
	s := newScene(t)
	selected := &ownedModel{heardModel: &heardModel{segments: []speech.Audio{{From: 0, To: 1000}}, words: map[int]string{0: "other words"}}, modelErr: errBoom}

	if _, err := s.transcriber.StartWithModel(t.Context(), "Lectures", lecture, "parakeet", func(context.Context) (OpenedModel, error) { return selected, nil }); err != nil {
		t.Fatal(err)
	}
	s.wait()

	checkTranscript(t, s.space, lecture, "other words\n")
	puts := s.space.Texts.ListPuts()
	if last := puts[len(puts)-1]; last.Key != getLectureKey()+"-parakeet" || last.InputHash != getLectureKey() {
		t.Errorf("the version put is %+v, want the key of the recording and the model", last)
	}
	if selected.closes != 1 || s.model.getOpenedCount() != 0 {
		t.Errorf("the selected model was closed %d times and the model of the settings opened %d recordings, want 1 and 0", selected.closes, s.model.getOpenedCount())
	}
	if got := s.getReportedErrors(); !slices.Equal(got, []string{"close the transcription model"}) {
		t.Errorf("reported %q, want the failed close", got)
	}
}

func TestASelectedModelThatCannotBeOpenedFailsTheRun(t *testing.T) {
	s := newScene(t)

	if _, err := s.transcriber.StartWithModel(t.Context(), "Lectures", lecture, "parakeet", func(context.Context) (OpenedModel, error) { return nil, errBoom }); err != nil {
		t.Fatal(err)
	}
	s.wait()

	if tasks := s.queue.ListTasks(); len(tasks) != 1 || tasks[0].FailureReason != "error.modelUnavailable" {
		t.Errorf("the tasks are %+v, want that of the run with its failure", tasks)
	}
}
