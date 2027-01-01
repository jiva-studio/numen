package service

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"testing/synctest"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/hostcall"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/server"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/server/servertest"

	"github.com/jiva-studio/numen/plugins/engines-speech/backend/usecase/feed"
	"github.com/jiva-studio/numen/plugins/engines-speech/backend/usecase/hostsettings"
)

func mountWorld(t *testing.T) (*world, http.Handler, *server.Server) {
	t.Helper()
	w := createWorld(t, nil)
	var plugin *server.Server
	handler, err := servertest.NewHandler(map[string]string{hostcall.PluginTokenEnv: "token"}, func(s *server.Server) error {
		plugin = s
		return w.mount(s)
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := plugin.Close(); err != nil {
			t.Error(err)
		}
	})
	return w, handler, plugin
}

func configureWorld(t *testing.T, plugin *server.Server, values map[string]string) {
	t.Helper()
	if _, err := plugin.Lifecycle().ApplyConfig(t.Context(), values); err != nil {
		t.Fatal(err)
	}
}

func TestMountRegistersAllThreeAuthenticatedServices(t *testing.T) {
	_, handler, _ := mountWorld(t)
	for _, path := range []string{
		"/numen.v1.ProviderService/Call",
		"/numen.v1.PluginCommandService/RunCommand",
		"/numen.v1.PluginToolService/ListTools",
	} {
		request := httptest.NewRequestWithContext(t.Context(), http.MethodPost, path, nil)
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		if response.Code != http.StatusUnauthorized {
			t.Errorf("%s returned %d, want a request for credentials", path, response.Code)
		}
	}
}

func TestMountedConfigurationResumesRequestedWorkWithAutomaticTranscriptionOff(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		w, _, plugin := mountWorld(t)
		w.space.Folder.SetFile("requests.json", `{"requests":[{"path":"birds/heron.wav","language":"ru"}]}`)
		configureWorld(t, plugin, map[string]string{hostsettings.SettingLanguage: "en"})
		synctest.Wait()
		if w.settings.GetLanguage() != "en" || !w.hasTranscript() || !slices.Equal(w.recognizer.ListOpened(), []string{"file ru"}) {
			t.Errorf("language %q, transcripts %+v, opened %v", w.settings.GetLanguage(), w.space.Texts.ListPuts(), w.recognizer.ListOpened())
		}
	})
}

func TestChangingTheLanguageRestartsTheAutomaticFeed(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		w, _, plugin := mountWorld(t)
		w.setFeed(heron)
		values := map[string]string{
			hostsettings.SettingProvider:  hostsettings.PluginID,
			hostsettings.SettingLanguage:  "la",
			hostsettings.SettingAutomatic: "true",
		}
		configureWorld(t, plugin, values)
		synctest.Wait()
		if len(w.space.Feed.ListQueries()) == 0 || len(w.space.Vault.ListReads()) != 0 {
			t.Fatal("the first configuration must follow the feed and leave the recording pending")
		}
		values[hostsettings.SettingLanguage] = "en"
		configureWorld(t, plugin, values)
		synctest.Wait()
		if !w.hasTranscript() || !slices.Equal(w.recognizer.ListOpened(), []string{"file en"}) {
			t.Errorf("the language change opened %v and stored %+v", w.recognizer.ListOpened(), w.space.Texts.ListPuts())
		}
	})
}

func TestServerShutdownClosesTheModelAndRefusesNewRuns(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		w, _, plugin := mountWorld(t)
		if err := w.transcriber.Start(t.Context(), lectures, heron); err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		if !w.hasTranscript() || w.recognizer.IsClosed() {
			t.Fatal("the recording must have an open model before shutdown")
		}
		if err := plugin.Close(); err != nil {
			t.Fatal(err)
		}
		if !w.recognizer.IsClosed() {
			t.Error("the model stayed open")
		}
		if claimed, err := w.background.runs.Claim(lectures, heron); err == nil || claimed {
			t.Errorf("the registry returned %v, %v after shutdown", claimed, err)
		}
	})
}

func TestApplicationReturnsTheErrorFromTheVaultEvent(t *testing.T) {
	w := newWorldWithAudio(t, nil)
	app := &App{built: w.services}
	w.space.Folder.SetError("Read requests.json", errOffline)
	if err := app.HandleEvent(t.Context(), "onFilesChanged:Lectures"); !errors.Is(err, errOffline) {
		t.Errorf("the vault event returned %v, want the request error", err)
	}
	if err := app.HandleEvent(t.Context(), "onSomethingElse"); err != nil {
		t.Errorf("an unrelated event returned %v", err)
	}
}

func TestBothQueuesWaitForTheLibrary(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		w := newWorldWithAudio(t, nil)
		w.hasLibrary = false
		w.space.Folder.SetFile("requests.json", `{"requests":[{"path":"birds/heron.wav","language":"ru"}]}`)
		w.setFeed(heron)
		w.background.start(t.Context(), true)
		synctest.Wait()
		if len(w.space.Vault.ListReads()) != 0 || len(w.queue.ListReports()) != 0 {
			t.Fatal("the unavailable library started work")
		}
		w.hasLibrary = true
		if err := w.handleEvent(t.Context(), "onFilesChanged:Lectures"); err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		if !w.hasTranscript() {
			t.Error("the recording stayed pending after the library became available")
		}
	})
}

func TestTheNextEventClearsACompletedRecordingFromTheQueue(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		w := newWorldWithAudio(t, nil)
		w.setFeed(heron)
		w.background.start(t.Context(), true)
		synctest.Wait()
		if !w.hasTranscript() {
			t.Fatal("the recording did not finish")
		}
		if err := w.handleEvent(t.Context(), "onFilesChanged:Lectures"); err != nil {
			t.Fatal(err)
		}
		if file := w.space.Folder.GetFile(feed.PendingFile); file != `{"version":1,"files":{}}` {
			t.Errorf("the pending file after completion is %s", file)
		}
	})
}

func TestChangeDuringRecognitionTriggersASecondFeedPass(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		w := newWorldWithAudio(t, nil)
		release := w.queue.Hold()
		w.setFeed(heron)
		w.background.start(t.Context(), true)
		synctest.Wait()
		if !w.transcriber.IsRunning(lectures, heron) {
			t.Fatal("the recording did not start")
		}
		cursor := host.FileChangeCursor{FeedID: "feed", Seq: 100}
		w.space.Feed.SetPage(cursor, host.FileChangePage{
			Changes: []host.FileChange{{SourceID: 1, Path: heron, Event: host.EventFileChanged, Seq: 101}},
			Next:    host.FileChangeCursor{FeedID: "feed", Seq: 101},
		})
		if err := w.handleEvent(t.Context(), "onFilesChanged:Lectures"); err != nil {
			t.Fatal(err)
		}
		release()
		synctest.Wait()
		if file := w.space.Folder.GetFile(feed.PendingFile); file != `{"version":1,"files":{}}` {
			t.Errorf("the changed recording stayed pending after the run: %s", file)
		}
	})
}

func TestVaultEventReportsErrorsFromBothQueues(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		w := newWorldWithAudio(t, nil)
		w.setFeed()
		w.background.auto.Update(t.Context(), true)
		synctest.Wait()
		requestError := errors.New("requests unavailable")
		w.space.Folder.SetError("Read requests.json", requestError)
		w.space.Feed.SetError("ListFileChanges", errOffline)
		err := w.handleEvent(t.Context(), "onFilesChanged:Lectures")
		if !errors.Is(err, requestError) || !errors.Is(err, errOffline) {
			t.Errorf("the vault event returned %v, want both errors", err)
		}
	})
}
