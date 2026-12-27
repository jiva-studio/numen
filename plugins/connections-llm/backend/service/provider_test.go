package service

import (
	"slices"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/clock"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/contracts/llm"
	"github.com/jiva-studio/numen/libs/shared/rerank"
	"github.com/jiva-studio/numen/plugins/connections-llm/backend/fakeopenai"
	"github.com/jiva-studio/numen/plugins/connections-llm/backend/usecase/models"
)

func TestTheProviderServesEveryOperationOfTheContract(t *testing.T) {
	provider := newTestService(t).built.provider.roles()
	for _, operation := range []string{
		llm.OperationComplete, llm.OperationChat, llm.OperationEmbed, llm.OperationProfile, llm.OperationModels, llm.OperationReasoning,
		llm.OperationRerank,
	} {
		if provider[operation] == nil {
			t.Errorf("the provider does not serve %s", operation)
		}
	}
	if _, err := newService(clock.System{}, models.Lists{}); err == nil {
		t.Error("newService without a report callback succeeded, want error")
	}
}

func TestEachOperationAsksTheServiceWithTheModelAndTheKeyOfTheCall(t *testing.T) {
	fake, address := startFakeServer(t, fakeopenai.Config{APIKey: testKey, Dimensions: 6})
	svc := newTestService(t)
	call := newCall("openrouter", address, testKey, "meadow-model")

	completed, err := svc.Complete(newContext(t), call, oneUserMessage("hi"))
	if err != nil || completed.GetText() != "echo: hi" {
		t.Errorf("Complete = %v, %v", completed, err)
	}
	events, err := runChat(t, svc, call, chatUser("hi"))
	if err != nil || joinText(events) != "echo: hi" || events[len(events)-1].Finish.GetReason() != llm.FinishReason_FINISH_REASON_STOP {
		t.Errorf("Chat = %+v, %v", events, err)
	}
	vectors, err := svc.Embed(newContext(t), call, []string{"a", "b"})
	if err != nil || len(vectors) != 2 || !slices.Equal(vectors[1], fake.BuildVector("b")) {
		t.Errorf("Embed = %v, %v", vectors, err)
	}
	ranked, err := svc.Rerank(newContext(t), call, &rerank.RerankRequest{Instruction: "Find the timetable", Query: "ferry", Documents: []string{"Ferry times"}})
	if err != nil || !slices.Equal(ranked.GetScores(), []float32{fake.Score("Find the timetable\nferry", "Ferry times")}) {
		t.Errorf("Rerank = %v, %v", ranked, err)
	}
	profile, err := svc.GetProfile(newContext(t), call)
	if err != nil || profile.GetWidth() != 6 || profile.GetModel() != "meadow-model" {
		t.Errorf("GetProfile = %v, %v", profile, err)
	}

	for _, one := range fake.Requests() {
		if !strings.Contains(string(one.Body), `"model":"meadow-model"`) || one.Header.Get("Authorization") != "Bearer "+testKey {
			t.Errorf("%s was asked with %s and the headers %v", one.Path, one.Body, one.Header)
		}
	}
}
