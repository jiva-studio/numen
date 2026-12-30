package service

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/account/accounttest"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/connection"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/contracts/llm"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/contracts/llm/llmtest"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/contracts/speech"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/hostcall"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/plugintest"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/server/servertest"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/tools/toolstest"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/domain/permission"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/fakecompute"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/internal/adapter/permissionfile"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/usecase/hostsettings"
	gate "github.com/jiva-studio/numen/plugins/numen-compute/backend/usecase/permission"
)

// askingWorld is a world whose app asks the person before content goes to the Compute server.
type askingWorld struct {
	*transcription
	gate *gate.Gate
}

func newAskingWorld(t *testing.T) askingWorld {
	t.Helper()
	dir := t.TempDir()
	permitted := gate.New(permissionfile.New(func() (string, error) { return dir, nil }))
	w := newTranscriptionInWorld(t, newWorldWithGate(t, permitted, newHTTPClient(), isSignedForCompute, "session-1"))
	return askingWorld{transcription: w, gate: permitted}
}

func (w askingWorld) decide(t *testing.T, state permission.State) {
	t.Helper()
	if err := w.gate.SetState(state); err != nil {
		t.Fatal(err)
	}
}

// listContentPaths returns the paths of the requests the Compute server got, without those that carry no content.
func (w askingWorld) listContentPaths() []string {
	var paths []string
	for _, one := range w.stand.ListBearers() {
		if one.Path != fakecompute.ModelsPath && one.Path != fakecompute.UsagePath {
			paths = append(paths, one.Path)
		}
	}
	return paths
}

// contentUse is one way content of the device reaches the Compute server, and the endpoint it goes to.
type contentUse struct {
	name string
	path string
	run  func(t *testing.T, w askingWorld) error
}

func (w askingWorld) readTaskFailure() error {
	for _, task := range w.tasks.ListTasks() {
		if task.FailureReason != "" {
			return errors.New(task.FailureReason)
		}
	}
	return nil
}

func listContentUses() []contentUse {
	return []contentUse{
		{"a chat", "/v1/chat/completions", func(t *testing.T, w askingWorld) error {
			t.Helper()
			_, err := chatWith(t, w.world, map[string]string{}, newChatRequest("Where does the heron nest?"))
			return err
		}},
		{"the embedding of a note", "/v1/embeddings", func(t *testing.T, w askingWorld) error {
			t.Helper()
			_, err := llm.Embed(t.Context(), w.caller, &llm.EmbedRequest{Texts: []string{"passage: Low tide at noon"}}, connection.PriorityBackground)
			return err
		}},
		{"a dictation", "/v1/listen", func(t *testing.T, w askingWorld) error {
			t.Helper()
			w.say("kitchen", "\x10\x00")
			_, err := w.dictate(t, &speech.DictateRequest{SourceId: "kitchen"})
			return err
		}},
		{"a search of the web", "/v1/search", func(t *testing.T, w askingWorld) error {
			t.Helper()
			_, err := w.built.web.Search(t.Context(), []string{"green tea"})
			return err
		}},
		{"a page of the web", "/v1/context", func(t *testing.T, w askingWorld) error {
			t.Helper()
			_, err := w.built.web.Fetch(t.Context(), "https://example.org/tea")
			return err
		}},
		{"the transcription of a recording the person chose", "/v1/listen", func(t *testing.T, w askingWorld) error {
			t.Helper()
			w.transcribe(t, lecture)
			w.waitUntilNoRun(t, lecture)
			return w.readTaskFailure()
		}},
		{"the transcription of a recording a sync brought", "/v1/listen", func(t *testing.T, w askingWorld) error {
			t.Helper()
			w.space.Feed.SetPage(host.FileChangeCursor{}, host.FileChangePage{Next: getCursor(9), IsReset: true})
			w.space.Feed.SetPage(getCursor(0), host.FileChangePage{
				Changes: []host.FileChange{{SourceID: 1, Path: lecture, Event: host.EventFileAdded, Seq: 1}}, Next: getCursor(9),
			})
			w.auto.Update(t.Context(), true)
			waitUntil(t, "the transcription started", func() bool { return len(w.tasks.ListDeadlines()) > 0 })
			w.waitUntilNoRun(t, lecture)
			return w.readTaskFailure()
		}},
	}
}

func TestNoContentLeavesTheDeviceWithoutThePermissionOfThePerson(t *testing.T) {
	for _, use := range listContentUses() {
		for _, decision := range []permission.State{permission.Undecided, permission.Off} {
			t.Run(use.name+" while "+string(decision), func(t *testing.T) {
				w := newAskingWorld(t)
				w.identity.RemoveIdentity()
				if decision != permission.Undecided {
					w.decide(t, permission.Allowed)
					w.decide(t, decision)
				}

				if err := use.run(t, w); err == nil {
					t.Error("it succeeded, want a failure")
				}

				if paths := w.listContentPaths(); len(paths) != 0 {
					t.Errorf("the server got %q, want nothing", paths)
				}
				if w.signIn.CountSignIns() != 0 || w.identity.CreateCount() != 0 {
					t.Errorf("%d sign-ins and %d identities made, want none", w.signIn.CountSignIns(), w.identity.CreateCount())
				}
			})
		}
	}
}

func TestContentReachesTheServerOnceThePersonAllowsIt(t *testing.T) {
	for _, use := range listContentUses() {
		t.Run(use.name, func(t *testing.T) {
			w := newAskingWorld(t)
			w.stand.SetPages(fakecompute.Page{URL: "https://example.org/tea", Title: "Green tea", Markdown: "Steep the leaves."})
			w.decide(t, permission.Allowed)

			if err := use.run(t, w); err != nil {
				t.Error(err)
			}

			if paths := w.listContentPaths(); !slices.Equal(paths, []string{use.path}) {
				t.Errorf("the server got %q, want one request of %s", paths, use.path)
			}
		})
	}
}

func TestACallWithoutThePermissionLetsTheNextConnectionAnswer(t *testing.T) {
	w := newAskingWorld(t)

	_, err := chatWith(t, w.world, map[string]string{}, newChatRequest("Where does the heron nest?"))

	failed, isAllFailed := errors.AsType[*connection.AllFailedError](err)
	if !isAllFailed || failed.Failures[0].Code != connection.ReasonUnavailable || failed.Failures[0].RetryAfter != 0 {
		t.Errorf("err = %v, want the connection unavailable without a wait", err)
	}
}

func TestSwitchingOffEndsTheRunningChat(t *testing.T) {
	w := newAskingWorld(t)
	ended := make(chan struct{})
	silent := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		if r.URL.Path != fakecompute.ChatPath {
			http.NotFound(rw, r)
			return
		}
		if _, err := io.Copy(io.Discard, r.Body); err != nil {
			t.Error(err)
		}
		rw.Header().Set("Content-Type", "text/event-stream")
		if _, err := io.WriteString(rw, "data: {\"choices\":[{\"index\":0,\"delta\":{\"content\":\"The heron\"}}]}\n\n"); err != nil {
			t.Error(err)
		}
		if err := http.NewResponseController(rw).Flush(); err != nil {
			t.Error(err)
		}
		<-r.Context().Done()
		close(ended)
	}))
	t.Cleanup(silent.Close)
	w.settings.Apply(map[string]string{hostsettings.SettingServer: silent.URL, hostsettings.SettingSignInServer: w.signIn.URL})
	w.decide(t, permission.Allowed)

	var text strings.Builder
	_, err := llmtest.Chat(t.Context(), w.provider.roles(), newComputeCall(), newChatRequest("Where does the heron nest?"), func(frame *llm.ChatFrame) error {
		text.WriteString(frame.GetTextDelta())
		return w.gate.SetState(permission.Off)
	})

	if err == nil || text.String() != "The heron" {
		t.Errorf("the chat gave %q and ended with %v, want the first words and a failure", text.String(), err)
	}
	<-ended
}

func TestSwitchingOffEndsTheRunningDictation(t *testing.T) {
	w := newAskingWorld(t)
	w.stand.SetTranscripts(fakecompute.Transcript{Text: "tomato"}, fakecompute.Transcript{Text: "tomatoes", IsFinal: true})
	w.audio.OpenSession("kitchen", microphone)
	w.audio.WriteAudio("kitchen", []byte("\x10\x00"))
	w.decide(t, permission.Allowed)

	var heard []string
	err := w.provider.Dictate(t.Context(), newComputeCall(), &speech.DictateRequest{SourceId: "kitchen"}, func(frame *speech.DictateFrame) error {
		heard = append(heard, frame.GetText())
		if err := w.gate.SetState(permission.Off); err != nil {
			return err
		}
		w.audio.WriteAudio("kitchen", []byte("\x20\x00"))
		return nil
	})

	if err == nil || !slices.Equal(heard, []string{"tomato"}) {
		t.Errorf("the dictation heard %q and ended with %v, want the first word and a failure", heard, err)
	}
	if streams := w.stand.ListListenStreams(); len(streams) != 1 || !bytes.Equal(streams[0].Audio, []byte("\x10\x00")) {
		t.Errorf("the server heard %v, want only the sound before the switch", streams)
	}
}

func TestSwitchingOffEndsTheRunningTranscription(t *testing.T) {
	w := newAskingWorld(t)
	w.decide(t, permission.Allowed)
	received, ended := make(chan struct{}), make(chan struct{})
	held := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		if _, err := io.Copy(io.Discard, r.Body); err != nil {
			t.Error(err)
		}
		close(received)
		<-r.Context().Done()
		close(ended)
	}))
	t.Cleanup(held.Close)
	w.settings.Apply(map[string]string{hostsettings.SettingServer: held.URL, hostsettings.SettingSignInServer: w.signIn.URL})
	w.transcribe(t, lecture)
	<-received

	w.decide(t, permission.Off)
	<-ended
	w.waitUntilNoRun(t, lecture)

	if err := w.readTaskFailure(); err == nil || err.Error() != "error.notAllowed" {
		t.Errorf("the task ended with %v, want error.notAllowed", err)
	}
	if puts := w.space.Texts.ListPuts(); len(puts) != 0 {
		t.Errorf("the versions put are %+v, want none", puts)
	}
}

func mountAsking(t *testing.T, app *App) string {
	t.Helper()
	identityHost, toolsHost := accounttest.NewFake(t, pluginID), toolstest.NewHost(t)
	hostServer := httptest.NewServer(newHostOf(t, map[string]map[string]string{
		"numen.v1.HostAccountService": identityHost.BuildVars(mountedToken),
		"numen.v1.HostToolService":    toolsHost.BuildVars(mountedToken),
	}))
	t.Cleanup(hostServer.Close)
	port := hostServer.URL[strings.LastIndex(hostServer.URL, ":")+1:]
	handler, err := servertest.NewHandler(map[string]string{hostcall.PluginTokenEnv: mountedToken, hostcall.HostPortEnv: port}, app.Mount)
	if err != nil {
		t.Fatal(err)
	}
	web := httptest.NewServer(handler)
	t.Cleanup(web.Close)
	return web.URL
}

type permissionAnswer struct {
	State string `json:"state"`
	Code  string `json:"code"`
}

func callPermission(t *testing.T, address, method, body string) (int, permissionAnswer) {
	t.Helper()
	request, err := http.NewRequestWithContext(t.Context(), http.MethodPost, address+"/md.numen.compute/"+method, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Authorization", "Bearer "+mountedToken)
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := response.Body.Close(); err != nil {
			t.Error(err)
		}
	}()
	data, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	var answer permissionAnswer
	if response.StatusCode == http.StatusOK || response.StatusCode == http.StatusBadRequest {
		if err := json.Unmarshal(data, &answer); err != nil {
			t.Fatalf("%s answered %d %q", method, response.StatusCode, data)
		}
	}
	return response.StatusCode, answer
}

func TestTheDecisionOfThePersonOutlivesTheProcess(t *testing.T) {
	plugintest.GrantStorage(t)
	first := mountAsking(t, NewAppWithPermission())
	if status, answer := callPermission(t, first, "GetPermission", "{}"); status != http.StatusOK || answer.State != "undecided" {
		t.Fatalf("GetPermission before a decision answered %d %+v", status, answer)
	}

	if status, answer := callPermission(t, first, "SetPermission", `{"state":"allowed"}`); status != http.StatusOK {
		t.Fatalf("SetPermission answered %d %+v", status, answer)
	}

	second := mountAsking(t, NewAppWithPermission())
	if status, answer := callPermission(t, second, "GetPermission", "{}"); status != http.StatusOK || answer.State != "allowed" {
		t.Errorf("GetPermission of the next process answered %d %+v, want allowed", status, answer)
	}
}

func TestAnUnknownDecisionIsRefused(t *testing.T) {
	plugintest.GrantStorage(t)
	address := mountAsking(t, NewAppWithPermission())

	if status, answer := callPermission(t, address, "SetPermission", `{"state":"undecided"}`); status != http.StatusBadRequest || answer.Code != "invalid_argument" {
		t.Errorf("SetPermission answered %d %+v, want an invalid argument", status, answer)
	}
}

func TestAnAppThatAsksNothingServesNoPermission(t *testing.T) {
	plugintest.GrantStorage(t)

	if status, _ := callPermission(t, mountAsking(t, NewApp()), "GetPermission", "{}"); status != http.StatusNotFound {
		t.Errorf("GetPermission answered %d, want it not served", status)
	}
}
