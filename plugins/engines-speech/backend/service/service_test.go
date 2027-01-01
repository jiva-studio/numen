package service

import (
	"context"
	"errors"
	"runtime"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/audio/audiotest"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/clock"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/connection"
	contract "github.com/jiva-studio/numen/libs/plugin/sdk-go/contracts/speech"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"

	"github.com/jiva-studio/numen/plugins/engines-speech/backend/domain/speech"
	"github.com/jiva-studio/numen/plugins/engines-speech/backend/internal/adapter/audio/hostaudio"
	"github.com/jiva-studio/numen/plugins/engines-speech/backend/internal/testsupport"
	"github.com/jiva-studio/numen/plugins/engines-speech/backend/ports"
	"github.com/jiva-studio/numen/plugins/engines-speech/backend/usecase/dictate"
	"github.com/jiva-studio/numen/plugins/engines-speech/backend/usecase/hostsettings"
)

const (
	lectures   = domain.VaultID("Lectures")
	heron      = "birds/heron.wav"
	microphone = "audio/x-raw;format=S16LE;rate=16000;channels=1"
)

var errOffline = errors.New("no network")

// world is the plugin over the stubs of the host. Only the native library is stood in for.
type world struct {
	*services
	space      *testsupport.Space
	queue      *testsupport.Queue
	audio      *audiotest.Host
	recognizer *testsupport.Recognizer
	hasLibrary bool
	fetchErr   error
}

func (w *world) IsAvailable() bool { return w.hasLibrary }

func (w *world) Open(string, string) (ports.Recognizer, error) { return w.recognizer, nil }

type shownFiles struct{ testsupport.Spaces }

func (f shownFiles) GetShownVaultID(ctx context.Context) (domain.VaultID, error) {
	return f.GetActiveVaultID(ctx)
}

func newWorld(t *testing.T) *world {
	t.Helper()
	return newWorldWithAudio(t, audiotest.NewHost(t))
}

func newWorldWithAudio(t *testing.T, audio *audiotest.Host) *world {
	t.Helper()
	w := createWorld(t, audio)
	t.Cleanup(w.close)
	return w
}

func createWorld(t *testing.T, audio *audiotest.Host) *world {
	t.Helper()
	w := &world{
		services: nil, space: testsupport.NewSpace(lectures), queue: testsupport.NewQueue(), audio: audio,
		recognizer: &testsupport.Recognizer{}, hasLibrary: true, fetchErr: nil,
	}
	w.space.Vault.SetFile(heron, testsupport.EncodeWAV(16000, 3000))
	spaces := testsupport.NewSpaces(w.space)
	var input dictate.Audio
	if audio != nil {
		input = hostaudio.New(audio.NewClient(t))
	}
	w.services = build(w, hostClients{
		audio: input, files: shownFiles{spaces},
		fetchFile: func(_ context.Context, id string) (string, error) { return "/models/" + id, w.fetchErr },
		getFeed:   func(domain.VaultID) host.FileChangeLister { return w.space.Feed },
		getStore:  func(domain.VaultID) ports.Folder { return w.space.Folder },
		getTexts:  func(domain.VaultID) host.TextVersions { return w.space.Texts },
		queue:     w.queue, report: func(what string, err error) { t.Logf("%s: %v", what, err) },
	})
	w.settings.Apply(map[string]string{hostsettings.SettingProvider: hostsettings.PluginID, hostsettings.SettingLanguage: "ru"})
	return w
}

func (w *world) say(id, format string, samples ...int16) {
	w.audio.OpenSession(id, format)
	for _, sample := range samples {
		w.audio.WriteAudio(id, testsupport.AppendSample(nil, sample))
	}
	w.audio.CloseSession(id)
}

func (w *world) dictate(t *testing.T, request *contract.DictateRequest) ([]string, error) {
	t.Helper()
	var frames []string
	err := w.provider.Dictate(t.Context(), connection.Call{}, request, func(frame *contract.DictateFrame) error {
		mark := "~"
		if frame.GetIsFinal() {
			mark = "."
		}
		frames = append(frames, frame.GetText()+mark+frame.GetOpenText())
		return nil
	})
	return frames, err
}

func TestADictationSendsOpenTextAndThenFinalText(t *testing.T) {
	w := newWorld(t)
	w.recognizer.Phrases = [][]speech.Phrase{
		{{Text: "", IsFinal: false}},
		{{Text: "the heron", IsFinal: false}},
		{{Text: "", IsFinal: false}},
		{{Text: "The heron nests.", IsFinal: true, OpenText: "in"}},
		{{Text: "", IsFinal: false}},
		{{Text: "In April.", IsFinal: true}},
	}
	w.say("kitchen", microphone, 1, 2, 3, 4, 5)

	frames, err := w.dictate(t, &contract.DictateRequest{SourceId: "kitchen"})

	if want := []string{"the heron~", "~", "The heron nests..in", "~", "In April.."}; err != nil || !slices.Equal(frames, want) {
		t.Errorf("frames = %q, %v, want %q", frames, err, want)
	}
	if opened := w.recognizer.ListOpened(); !slices.Equal(opened, []string{"live ru"}) || w.recognizer.CountOpen() != 0 {
		t.Errorf("opened %v, %d still open", opened, w.recognizer.CountOpen())
	}
}

func TestTheLanguageOfTheRequestGoesBeforeThatOfTheApplication(t *testing.T) {
	w := newWorld(t)
	w.say("kitchen", microphone, 1)
	if _, err := w.dictate(t, &contract.DictateRequest{SourceId: "kitchen", Language: "en-GB"}); err != nil {
		t.Fatal(err)
	}
	if opened := w.recognizer.ListOpened(); !slices.Equal(opened, []string{"live en"}) {
		t.Errorf("opened %v, want English", opened)
	}
}

func TestADictationThatCannotRunHereGoesToTheNextConnectionWithItsSoundUnread(t *testing.T) {
	for name, one := range map[string]struct {
		set    func(*world) *contract.DictateRequest
		reason connection.Reason
		wait   time.Duration
	}{
		"a language with no model": {func(*world) *contract.DictateRequest {
			return &contract.DictateRequest{SourceId: "kitchen", Language: "la"}
		}, connection.ReasonInvalidRequest, time.Second},
		"a failed download": {func(w *world) *contract.DictateRequest {
			w.fetchErr = errOffline
			return &contract.DictateRequest{SourceId: "kitchen"}
		}, connection.ReasonModelDownloadFailed, 0},
		"network failure": {func(w *world) *contract.DictateRequest {
			w.fetchErr = host.ErrDependencyNetwork
			return &contract.DictateRequest{SourceId: "kitchen"}
		}, connection.ReasonModelDownloadNetwork, 0},
		"disk full": {func(w *world) *contract.DictateRequest {
			w.fetchErr = host.ErrDependencyNoSpace
			return &contract.DictateRequest{SourceId: "kitchen"}
		}, connection.ReasonModelDownloadNoSpace, 0},
		"write error": {func(w *world) *contract.DictateRequest {
			w.fetchErr = host.ErrDependencyStorage
			return &contract.DictateRequest{SourceId: "kitchen"}
		}, connection.ReasonModelDownloadStorage, 0},
		"no library": {func(w *world) *contract.DictateRequest {
			w.hasLibrary = false
			return &contract.DictateRequest{SourceId: "kitchen"}
		}, connection.ReasonUnavailable, 0},
		"a recognizer that fails": {func(w *world) *contract.DictateRequest {
			w.recognizer.Err = errOffline
			w.say("kitchen", microphone, 1)
			return &contract.DictateRequest{SourceId: "kitchen"}
		}, connection.ReasonUnavailable, 0},
		"a packed sound": {func(w *world) *contract.DictateRequest {
			w.say("kitchen", "audio/ogg", 1)
			return &contract.DictateRequest{SourceId: "kitchen"}
		}, connection.ReasonInvalidRequest, time.Second},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			frames, err := w.dictate(t, one.set(w))
			wait, isTryNext := connection.IsTryNext(err)
			if !isTryNext || wait != one.wait || len(frames) != 0 {
				t.Errorf("the dictation returned %v, %v and the wait %s, want try next with the wait %s", frames, err, wait, one.wait)
			}
			if want := connection.NewTryNextError(one.reason, wait); err.Error() != want.Error() {
				t.Errorf("the error is %v, want %v", err, want)
			}
		})
	}
}

func TestADeviceWithTheLibraryDetectsOneConnection(t *testing.T) {
	w := newWorld(t)
	found, err := w.provider.detectConnections(t.Context(), connection.Call{})
	if err != nil || len(found) != 1 || found[0].Name != "On this device" {
		t.Errorf("found %v, %v", found, err)
	}
	w.hasLibrary = false
	if found, err := w.provider.detectConnections(t.Context(), connection.Call{}); err != nil || len(found) != 0 {
		t.Errorf("without the library found %v, %v", found, err)
	}
}

func (w *world) setFeed(paths ...string) {
	next := host.FileChangeCursor{FeedID: "feed", Seq: 100}
	var changes []host.FileChange
	for i, path := range paths {
		changes = append(changes, host.FileChange{SourceID: int64(i + 1), Path: path, Event: host.EventFileAdded, Seq: int64(i + 1)})
	}
	w.space.Feed.SetPage(host.FileChangeCursor{}, host.FileChangePage{Next: next, IsReset: true})
	w.space.Feed.SetPage(host.FileChangeCursor{FeedID: "feed", Seq: 0}, host.FileChangePage{Changes: changes, Next: next})
}

func (w *world) waitForRuns() {
	for w.transcriber.IsRunning(lectures, heron) {
		runtime.Gosched()
	}
}

func (w *world) hasTranscript() bool {
	return slices.ContainsFunc(w.space.Texts.ListPuts(), func(put host.TextPut) bool { return !put.IsPartial })
}

func TestAnEventTranscribesTheVaultOnlyWithTheAutomaticTranscriptionOn(t *testing.T) {
	for _, isOn := range []bool{false, true} {
		w := newWorld(t)
		w.setFeed(heron)
		w.background.auto.Update(t.Context(), isOn)
		if err := w.handleEvent(t.Context(), "onFilesChanged:Lectures"); err != nil {
			t.Fatal(err)
		}
		w.waitForRuns()
		if w.hasTranscript() != isOn {
			t.Errorf("with the setting %v the versions put are %+v", isOn, w.space.Texts.ListPuts())
		}
	}
}

func TestAnEventResumesWhatAPersonAskedForWithTheAutomaticTranscriptionOff(t *testing.T) {
	w := newWorld(t)
	w.space.Folder.SetFile("requests.json", `{"requests":[{"path":"birds/heron.wav","language":"en"}]}`)
	if err := w.handleEvent(t.Context(), "onFilesChanged:Lectures"); err != nil {
		t.Fatal(err)
	}
	w.waitForRuns()
	if !w.hasTranscript() || !slices.Equal(w.recognizer.ListOpened(), []string{"file en"}) {
		t.Errorf("the folder keeps %v, opened %v", w.space.Folder.ListNames(), w.recognizer.ListOpened())
	}
}

func TestWhatAPersonAskedForGoesOnWithTheNextStartOfThePlugin(t *testing.T) {
	w := newWorld(t)
	w.space.Folder.SetFile("requests.json", `{"requests":[{"path":"birds/heron.wav","language":"ru"}]}`)
	w.background.resume.Start(t.Context())
	w.background.resume.Wait()
	w.waitForRuns()
	if !w.hasTranscript() {
		t.Errorf("the folder keeps %v", w.space.Folder.ListNames())
	}
}

func TestFileChangesLeaveBothQueuesUnreadUntilTheModelArrives(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		w := newWorldWithAudio(t, nil)
		w.fetchErr = errOffline
		w.space.Folder.SetFile("requests.json", `{"requests":[{"path":"birds/heron.wav","language":"en"}]}`)
		const owl = "birds/owl.wav"
		w.space.Vault.SetFile(owl, testsupport.EncodeWAV(16000, 5000))
		w.setFeed(owl)
		w.background.start(t.Context(), true)
		synctest.Wait()
		for range 2 {
			if err := w.handleEvent(t.Context(), "onFilesChanged:Lectures"); err != nil {
				t.Fatal(err)
			}
			synctest.Wait()
		}
		if reads := w.space.Vault.ListReads(); len(reads) != 0 {
			t.Errorf("recordings read while offline: %v", reads)
		}
		if reports := w.queue.ListReports(); len(reports) != 0 {
			t.Errorf("tasks reported while offline: %v", reports)
		}
		w.fetchErr = nil
		<-(clock.System{}).StartTimer(time.Minute)
		synctest.Wait()
		var paths []string
		for _, put := range w.space.Texts.ListPuts() {
			if !put.IsPartial {
				paths = append(paths, put.Path)
			}
		}
		slices.Sort(paths)
		if !slices.Equal(paths, []string{heron, owl}) {
			t.Errorf("transcripts after the download: %v", paths)
		}
	})
}

func TestAWaitingBatchUsesTheRemainingRequestsAndCurrentSettings(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		w := newWorldWithAudio(t, nil)
		w.fetchErr = errOffline
		w.space.Folder.SetFile("requests.json", `{"requests":[{"path":"birds/heron.wav","language":"en"}]}`)
		w.setFeed("birds/owl.wav")
		w.background.start(t.Context(), true)
		synctest.Wait()
		w.space.Folder.SetFile("requests.json", `{"requests":[]}`)
		w.background.auto.Update(t.Context(), false)
		w.fetchErr = nil
		<-(clock.System{}).StartTimer(time.Minute)
		synctest.Wait()
		if reads := w.space.Vault.ListReads(); len(reads) != 0 {
			t.Errorf("recordings read after cancellation: %v", reads)
		}
		if reports := w.queue.ListReports(); len(reports) != 0 {
			t.Errorf("tasks reported after cancellation: %v", reports)
		}
	})
}

func TestAutomaticTranscriptionWaitsForASupportedLanguage(t *testing.T) {
	w := newWorldWithAudio(t, nil)
	w.settings.Apply(map[string]string{hostsettings.SettingLanguage: "la"})
	w.setFeed(heron)
	w.background.auto.Update(t.Context(), true)
	if err := w.handleEvent(t.Context(), "onFilesChanged:Lectures"); err != nil {
		t.Fatal(err)
	}
	if reads := w.space.Vault.ListReads(); len(reads) != 0 {
		t.Errorf("recordings read without a supported language: %v", reads)
	}
	w.settings.Apply(map[string]string{hostsettings.SettingLanguage: "en"})
	if err := w.handleEvent(t.Context(), "onFilesChanged:Lectures"); err != nil {
		t.Fatal(err)
	}
	w.waitForRuns()
	if !w.hasTranscript() {
		t.Error("the recording is missing after the language changed")
	}
}
