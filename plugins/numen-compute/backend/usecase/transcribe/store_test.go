package transcribe_test

import (
	"errors"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/usecase/transcribe"
)

// subtitles is another plugin that makes text versions of recordings.
const subtitles = "md.numen.example.subtitles"

func TestCreateStartsNothingOnlyWhenTheLiveVersionIsATranscriptOfThisPluginOrMadeFromOne(t *testing.T) {
	transcript := newTranscriptVersion(lecture, lectureSound)
	edited := domain.TextVersion{Path: lecture, PluginID: subtitles, Key: "edited", Source: transcript.GetID()}
	heard := domain.TextVersion{Path: lecture, PluginID: "org.example.heron", Key: "heard", Kind: "transcript"}
	for _, tc := range []struct {
		name     string
		live     domain.TextVersionID
		versions []domain.TextVersion
		want     transcribe.State
	}{
		{"no version", "", nil, transcribe.StateStarted},
		{"the transcript is not live", "", []domain.TextVersion{transcript}, transcribe.StateStarted},
		{"the transcript is live", transcript.GetID(), []domain.TextVersion{transcript}, transcribe.StateDone},
		{"a version made from the transcript is live", edited.GetID(), []domain.TextVersion{edited, transcript}, transcribe.StateDone},
		{"the transcript of another plugin is live", heard.GetID(), []domain.TextVersion{heard}, transcribe.StateDone},
		{
			"the subtitles of another plugin are live", edited.GetID(),
			[]domain.TextVersion{{Path: lecture, PluginID: subtitles, Key: "edited"}, transcript}, transcribe.StateStarted,
		},
		{
			"another text of this plugin is live", domain.TextVersion{Path: lecture, PluginID: transcribe.PluginID, Key: "summary"}.GetID(),
			[]domain.TextVersion{{Path: lecture, PluginID: transcribe.PluginID, Key: "summary", Kind: "summary"}, transcript}, transcribe.StateStarted,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newScene(t)
			s.space.Texts.SetVersions(lecture, tc.live, tc.versions...)

			outcome, err := s.transcriber.Create(t.Context(), lectures, lecture)

			want := transcribe.Outcome{TaskID: "compute-transcription:Lectures:" + lecture, Path: lecture, State: tc.want, Version: ""}
			if tc.want == transcribe.StateDone {
				want.Version = tc.live
			}
			if err != nil || outcome != want {
				t.Errorf("Create = %+v, %v, want %+v", outcome, err, want)
			}
			s.waitUntilNoRun(t, lecture)
		})
	}
}

func TestCreateLooksForTheVersionInTheVaultOfTheRequest(t *testing.T) {
	s := newScene(t)
	s.concerts.Vault.SetFile(lecture, "ID3 the bytes of a talk before a concert")
	version := newTranscriptVersion(lecture, lectureSound)
	s.space.Texts.SetVersions(lecture, version.GetID(), version)

	outcome, err := s.transcriber.Create(t.Context(), concerts, lecture)

	if err != nil || outcome.State != transcribe.StateStarted {
		t.Errorf("Create = %+v, %v, want a transcription started", outcome, err)
	}
	s.waitUntilNoRunIn(t, concerts, lecture)
}

func TestATranscriptionWritesOnlyInTheVaultOfTheRequest(t *testing.T) {
	const talk = "ID3 the bytes of a talk before a concert"
	s := newScene(t)
	s.concerts.Vault.SetFile(lecture, talk)

	if err := s.transcriber.Start(t.Context(), concerts, lecture); err != nil {
		t.Fatal(err)
	}
	s.waitUntilNoRunIn(t, concerts, lecture)

	s.checkSent(t, talk)
	if puts := s.concerts.Texts.ListPuts(); len(puts) != 1 || puts[0].InputHash != domain.HashContent([]byte(talk)) {
		t.Errorf("Concerts got the versions %+v, want the transcript of its recording", puts)
	}
	s.checkPutPaths(t)
}

func TestNothingStartsWhenTheVersionsOfTheRecordingCannotBeListed(t *testing.T) {
	s := newScene(t)
	s.space.Texts.SetError("ListVersions", errHost)

	_, createErr := s.transcriber.Create(t.Context(), lectures, lecture)
	_, backgroundErr := s.transcriber.StartInBackground(t.Context(), lectures, lecture, nil)

	if !errors.Is(createErr, errHost) || !errors.Is(backgroundErr, errHost) {
		t.Errorf("Create = %v and StartInBackground = %v, want %v", createErr, backgroundErr, errHost)
	}
	s.checkNoTask(t)
	s.checkSent(t)
}

func TestARecordingWithAWholeTranscriptOfThisPluginIsNotSentAgain(t *testing.T) {
	version := newTranscriptVersion(lecture, lectureSound)
	otherPlugin, partial := version, version
	otherPlugin.PluginID, partial.IsPartial = subtitles, true
	for _, tc := range []struct {
		name    string
		version domain.TextVersion
		isSent  bool
	}{
		{"the transcript", version, false},
		{"the version of another plugin", otherPlugin, true},
		{"a partial transcript", partial, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newScene(t)
			s.space.Texts.SetVersions(lecture, "", tc.version)

			s.transcribe(t, lecture)

			if sent := s.server.listContents(); (len(sent) == 1) != tc.isSent {
				t.Errorf("the server got %q, want the recording sent: %v", sent, tc.isSent)
			}
			s.checkNoTask(t)
		})
	}
}

func TestARecordingWhoseVersionsCannotBeListedFailsTheTask(t *testing.T) {
	s := newScene(t)
	s.space.Texts.SetError("ListVersions", errHost)

	s.transcribe(t, lecture)

	s.checkFailure(t, lecture, "error.notTranscribed")
	s.checkSent(t)
}

func TestARecordingIsNotSentAgainAfterTheHostStoredNoTranscript(t *testing.T) {
	s := newScene(t)
	s.space.Texts.SetError("PutVersion", errHost)
	s.transcribe(t, lecture)
	s.space.Texts.SetError("PutVersion", nil)
	s.restart(t)

	s.transcribe(t, lecture)

	s.checkSent(t, lectureSound)
	if text := s.space.Texts.GetText(lecture, getTranscriptKey(lectureSound)); text != "The spring tide comes twice a month.\n" {
		t.Errorf("the transcript is %q, want the answer to the first request", text)
	}
	s.checkNoAnswer(t)
}

func TestAFailedWriteOfAnAnswerIsReportedAndTheTranscriptIsStored(t *testing.T) {
	s := newScene(t)
	s.space.Folder.SetError("Write", errHost)

	s.transcribe(t, lecture)

	s.checkPutPaths(t, lecture)
	s.checkReports(t, "keep the answer for "+lecture+": the host went away")
	s.checkNoTask(t)
}

func TestADamagedAnswerIsAskedForAgain(t *testing.T) {
	s := newScene(t)
	s.space.Folder.SetFile(getAnswerName(), "{")

	s.transcribe(t, lecture)

	s.checkSent(t, lectureSound)
	s.checkPutPaths(t, lecture)
	s.checkNoAnswer(t)
}

func TestAnAnswerThatCannotBeReadFailsTheTaskAndSendsNothing(t *testing.T) {
	s := newScene(t)
	s.space.Folder.SetError("Read "+getAnswerName(), errHost)

	s.transcribe(t, lecture)

	s.checkFailure(t, lecture, "error.notTranscribed")
	s.checkSent(t)
}

func TestTheAnswerOfARecordingWithATranscriptIsDeleted(t *testing.T) {
	s := newScene(t)
	s.space.Folder.SetFile(getAnswerName(), "[]")
	s.space.Texts.SetVersions(lecture, "", newTranscriptVersion(lecture, lectureSound))

	s.transcribe(t, lecture)

	s.checkSent(t)
	s.checkNoAnswer(t)
}

func TestTwoRecordingsWithTheSameBytesStartedTogetherAreSentOnce(t *testing.T) {
	const lectureCopy = "Lectures/spring-tide (copy).mp3"
	s := newScene(t)
	s.space.Vault.SetFile(lectureCopy, lectureSound)
	s.space.Texts.SetCopy(lecture, lectureCopy)
	release := s.server.hold()
	defer release()

	s.start(t, lecture)
	s.start(t, lectureCopy)
	release()
	s.waitUntilNoRun(t, lecture)
	s.waitUntilNoRun(t, lectureCopy)

	s.checkSent(t, lectureSound)
	if puts := s.space.Texts.ListPuts(); len(puts) != 1 {
		t.Errorf("the versions put are %+v, want one for both recordings", puts)
	}
}
