package transcribe_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/usecase/transcribe"
)

// subtitles is another plugin that makes text versions of recordings.
const subtitles = "md.numen.example.subtitles"

func TestCreateStartsNothingOnlyWhenTheLiveVersionIsATranscriptOfThisPluginOrMadeFromOne(t *testing.T) {
	transcript := newTranscriptVersion(lecture, lectureSound)
	edited := domain.TextVersion{Path: lecture, PluginID: subtitles, Key: "edited", File: "edited.jsonl", Source: transcript.GetID()}
	heard := domain.TextVersion{Path: lecture, PluginID: "org.example.heron", Key: "heard", Kind: "transcript", File: "heard.jsonl"}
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
			[]domain.TextVersion{{Path: lecture, PluginID: subtitles, Key: "edited", File: "edited.jsonl"}, transcript}, transcribe.StateStarted,
		},
		{
			"another text of this plugin is live", domain.TextVersion{Path: lecture, PluginID: transcribe.PluginID, Key: "summary"}.GetID(),
			[]domain.TextVersion{{Path: lecture, PluginID: transcribe.PluginID, Key: "summary", File: "summary.md"}, transcript}, transcribe.StateStarted,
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
	if puts, names := s.concerts.Texts.ListPuts(), s.concerts.Folder.ListNames(); len(puts) != 1 || !slices.Equal(names, []string{getTranscriptFile(talk)}) {
		t.Errorf("Concerts got the versions %+v and the files %v, want one of each", puts, names)
	}
	if names := s.space.Folder.ListNames(); len(names) != 0 {
		t.Errorf("the shown vault got the files %v", names)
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

func TestAStoredTranscriptIsNotRequestedAgainAndItsMissingVersionIsRecorded(t *testing.T) {
	version := newTranscriptVersion(lecture, lectureSound)
	otherPlugin, otherFile := version, version
	otherPlugin.PluginID, otherFile.File = subtitles, "summary.md"
	for _, tc := range []struct {
		name     string
		versions []domain.TextVersion
		want     []string
	}{
		{"the host has the version", []domain.TextVersion{version}, nil},
		{"the host has none", nil, []string{lecture}},
		{"the host has the version of another plugin", []domain.TextVersion{otherPlugin}, []string{lecture}},
		{"the host has another file under the key", []domain.TextVersion{otherFile}, []string{lecture}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newScene(t)
			s.space.Folder.SetFile(getTranscriptFile(lectureSound), "{}")
			s.space.Texts.SetVersions(lecture, "", tc.versions...)

			s.transcribe(t, lecture)

			s.checkSent(t)
			s.checkPutPaths(t, tc.want...)
			s.checkNoTask(t)
		})
	}
}

func TestAStoredTranscriptWhoseVersionsCannotBeListedFailsTheTask(t *testing.T) {
	s := newScene(t)
	s.space.Folder.SetFile(getTranscriptFile(lectureSound), "{}")
	s.space.Texts.SetError("ListVersions", errHost)

	s.transcribe(t, lecture)

	s.checkFailure(t, lecture, "error.notTranscribed")
}

func TestTwoRecordingsWithTheSameBytesStartedTogetherAreSentOnce(t *testing.T) {
	const lectureCopy = "Lectures/spring-tide (copy).mp3"
	s := newScene(t)
	s.space.Vault.SetFile(lectureCopy, lectureSound)
	release := s.server.hold()
	defer release()

	s.start(t, lecture)
	s.start(t, lectureCopy)
	release()
	s.waitUntilNoRun(t, lecture)
	s.waitUntilNoRun(t, lectureCopy)

	s.checkSent(t, lectureSound)
	s.checkPutPaths(t, lecture, lectureCopy)
}
