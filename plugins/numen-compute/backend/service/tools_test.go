package service

import (
	"encoding/json"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/tools"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/tools/toolstest"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/usecase/hostsettings"
)

// transcriptAnswer is the result of transcript_create.
type transcriptAnswer struct {
	TaskID  string `json:"taskId"`
	Path    string `json:"path"`
	State   string `json:"state"`
	Version string `json:"version"`
}

// otherSpeechProvider is another plugin that recognizes speech.
const otherSpeechProvider = "org.example.heron"

// agentTools is the tools of the plugin over the transcription of the test, whose server keeps each recording until
// release is called.
type agentTools struct {
	*transcription
	registry *tools.Registry
	server   string
	release  func()
}

func newAgentTools(t *testing.T) *agentTools {
	t.Helper()
	w := newTranscription(t, "session-1")
	release := w.holdRecordings(t)
	registry, err := newTools(w.transcriber, w.settings, w.built.offer, w.built.web)
	if err != nil {
		t.Fatal(err)
	}
	a := &agentTools{transcription: w, registry: registry, server: w.settings.GetServer(), release: release}
	a.chooseProvider(otherSpeechProvider)
	a.useCompute(t)
	return a
}

func (a *agentTools) chooseProvider(provider string) {
	a.settings.Apply(map[string]string{
		hostsettings.SettingServer:         a.server,
		hostsettings.SettingSignInServer:   a.signIn.URL,
		hostsettings.SettingSpeechProvider: provider,
	})
}

func (a *agentTools) isListed(t *testing.T) bool {
	t.Helper()
	listing, err := a.registry.ListTools(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	for _, one := range listing.Tools {
		if one.GetName() == "transcript_create" {
			return one.GetEffect() == tools.ReadWrite
		}
	}
	return false
}

func (a *agentTools) createTranscript(t *testing.T, path string) (transcriptAnswer, *tools.CallResponse) {
	t.Helper()
	response, err := a.registry.InvokeTool(t.Context(), tools.Call{
		Name: "transcript_create", Arguments: []byte(`{"path":"` + path + `"}`), VaultID: string(lectures),
	})
	if err != nil {
		t.Fatal(err)
	}
	var answer transcriptAnswer
	if structured := response.GetResult().GetStructured(); len(structured) > 0 {
		if err := json.Unmarshal(structured, &answer); err != nil {
			t.Fatal(err)
		}
	}
	return answer, response
}

func TestTranscriptCreateIsNotOfferedWhileAnotherPluginRecognizesSpeech(t *testing.T) {
	a := newAgentTools(t)

	if a.isListed(t) {
		t.Error("transcript_create is listed with another plugin chosen")
	}
	_, response := a.createTranscript(t, lecture)
	if response.GetError() != tools.ErrorCodeUnknownTool {
		t.Errorf("a call with another plugin chosen was answered %+v, want an unknown tool", response)
	}
	if a.transcriber.IsRunning(lectures, lecture) || len(a.tasks.ListTasks()) != 0 {
		t.Errorf("a call with another plugin chosen started a transcription; tasks %+v", a.tasks.ListTasks())
	}
}

func TestTranscriptCreateTranscribesARecordingWhileComputeIsChosenForSpeech(t *testing.T) {
	a := newAgentTools(t)
	a.chooseProvider(pluginID)

	if !a.isListed(t) {
		t.Fatal("transcript_create is not listed as a tool that writes with Compute chosen")
	}

	started, response := a.createTranscript(t, lecture)
	if response.GetError() != tools.ErrorCodeUnspecified || response.GetResult().GetIsError() {
		t.Fatalf("the first call was answered %+v", response)
	}
	tasks := a.tasks.ListTasks()
	if started.State != "started" || started.Path != lecture || started.TaskID == "" || len(tasks) != 1 || tasks[0].ID != started.TaskID {
		t.Fatalf("the first call answered %+v with the tasks %+v, want the task it started", started, tasks)
	}

	running, _ := a.createTranscript(t, lecture)
	if running.State != "running" || running.TaskID != started.TaskID || running.Version != "" {
		t.Errorf("a call while the first runs answered %+v, want running under the task %s", running, started.TaskID)
	}

	a.release()
	a.waitUntilNoRun(t, lecture)
	live := newTranscriptVersion(lecture, lectureSound)
	a.space.Texts.SetVersions(lecture, live.GetID(), live)
	done, _ := a.createTranscript(t, lecture)
	if done.State != "done" || done.Path != lecture || done.Version == "" || done.Version != string(live.GetID()) {
		t.Errorf("a call on the transcribed recording answered %+v, want done with the live version %s", done, live.GetID())
	}
	if sent := a.stand.ListListenRequests(); len(sent) != 1 {
		t.Errorf("the server got %d recordings, want one", len(sent))
	}
}

func TestTheToolTextsFollowTheRules(t *testing.T) {
	a := newAgentTools(t)
	a.chooseProvider(pluginID)
	if !a.isListed(t) {
		t.Fatal("transcript_create is not listed")
	}
	toolstest.CheckTexts(t, a.registry)
}
