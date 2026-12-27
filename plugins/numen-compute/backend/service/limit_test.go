package service

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/coder/websocket"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/connection"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/contracts/llm"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/contracts/speech"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/health"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/fakecompute"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/usecase/hostsettings"
)

// monthlyLimit is the text of the health item until the reset of the fake server, in the zone of the test machine.
const monthlyLimit = "Monthly limit reached until 31 December 2026"

func embedTide(t *testing.T, w world) error {
	t.Helper()
	_, err := llm.Embed(t.Context(), w.caller, &llm.EmbedRequest{Texts: []string{"passage: Low tide at noon"}}, connection.PriorityBackground)
	return err
}

func askHello(t *testing.T, w world) error {
	t.Helper()
	_, err := chatWith(t, w, map[string]string{}, newChatRequest("Hello"))
	return err
}

func dictateKitchen(t *testing.T, w world) error {
	t.Helper()
	w.say("kitchen", "\x10\x00")
	_, err := w.dictate(t, &speech.DictateRequest{SourceId: "kitchen"})
	return err
}

func listHealthTexts(w world) []string {
	items := w.health.List()
	texts := make([]string, len(items))
	for i, item := range items {
		texts[i] = item.Text
	}
	return texts
}

func TestAReachedLimitIsAHealthItemUntilTheNextAnsweredCall(t *testing.T) {
	for name, call := range map[string]func(*testing.T, world) error{"embedding": embedTide, "chat": askHello, "dictation": dictateKitchen} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t, "session-1")
			w.stand.SetLimitCode(fakecompute.LimitReached)

			if err := call(t, w); err == nil {
				t.Fatal("a call over the limit was answered")
			}

			items := w.health.List()
			if len(items) != 1 || items[0].Key != "limit" || items[0].Severity != health.Error || items[0].Text != monthlyLimit {
				t.Fatalf("items = %+v, want the monthly limit until the reset of the server", items)
			}

			w.stand.SetLimitCode("")
			if err := call(t, w); err != nil {
				t.Fatal(err)
			}

			if texts := listHealthTexts(w); len(texts) != 0 {
				t.Errorf("items after an answered call = %q, want none", texts)
			}
		})
	}
}

func (w world) closeRecognitionsAtTheLimit(t *testing.T) {
	t.Helper()
	mux := http.NewServeMux()
	mux.Handle("/", w.stand)
	mux.HandleFunc("GET /v1/listen", func(answer http.ResponseWriter, r *http.Request) {
		conn, err := websocket.Accept(answer, r, nil)
		if err != nil {
			t.Error(err)
			return
		}
		text := `{"type":"Results","is_final":true,"channel":{"alternatives":[{"transcript":"tomatoes"}]}}`
		if err := conn.Write(r.Context(), websocket.MessageText, []byte(text)); err != nil {
			t.Error(err)
		}
		if err := conn.Close(websocket.StatusNormalClosure, "LIMIT_REACHED"); err != nil {
			return
		}
	})
	listener := httptest.NewServer(mux)
	t.Cleanup(listener.Close)
	w.settings.Apply(map[string]string{hostsettings.SettingServer: listener.URL, hostsettings.SettingSignInServer: w.signIn.URL})
}

func TestADictationThatReachesTheLimitWhileItRunsIsRateLimitedAndShowsTheHealthItem(t *testing.T) {
	w := newWorld(t, "session-1")
	w.closeRecognitionsAtTheLimit(t)
	w.audio.OpenSession("kitchen", microphone)
	w.audio.WriteAudio("kitchen", []byte("\x10\x00"))

	frames, err := w.dictate(t, &speech.DictateRequest{SourceId: "kitchen"})

	if len(frames) != 1 || frames[0].GetText() != "tomatoes" {
		t.Errorf("frames = %v, want the text before the limit", frames)
	}
	failed, isAllFailed := errors.AsType[*connection.AllFailedError](err)
	if !isAllFailed || failed.Failures[0].Code != connection.ReasonRateLimited {
		t.Errorf("err = %v, want the connection rate limited", err)
	}
	if texts := listHealthTexts(w); !slices.Equal(texts, []string{monthlyLimit}) {
		t.Errorf("items = %q, want the monthly limit until the reset of the server", texts)
	}
}

func TestEveryServiceAtTheLimitSharesOneHealthItem(t *testing.T) {
	w := newWorld(t, "session-1")
	w.stand.SetLimitCode(fakecompute.LimitReached)

	for _, call := range []func(*testing.T, world) error{embedTide, askHello, dictateKitchen} {
		if err := call(t, w); err == nil {
			t.Fatal("a call over the limit was answered")
		}
	}

	if texts := listHealthTexts(w); !slices.Equal(texts, []string{monthlyLimit}) {
		t.Fatalf("items = %q, want the monthly limit once", texts)
	}

	w.stand.SetLimitCode("")
	if err := askHello(t, w); err != nil {
		t.Fatal(err)
	}

	if texts := listHealthTexts(w); len(texts) != 0 {
		t.Errorf("items after an answered chat = %q, want none", texts)
	}
}

func TestACallTheServerDoesNotGetKeepsTheHealthItem(t *testing.T) {
	w := newWorld(t, "session-1")
	w.stand.SetLimitCode(fakecompute.LimitReached)
	if err := embedTide(t, w); err == nil {
		t.Fatal("a call over the limit was answered")
	}
	w.stand.SetLimitCode("")

	if _, err := w.provider.Embed(t.Context(), newComputeCall(), &llm.EmbedRequest{Texts: nil}); err != nil {
		t.Fatal(err)
	}
	w.say("silence")
	if _, err := w.dictate(t, &speech.DictateRequest{SourceId: "silence"}); err != nil {
		t.Fatal(err)
	}

	if texts := listHealthTexts(w); !slices.Equal(texts, []string{monthlyLimit}) {
		t.Errorf("items after an embedding with no texts and a dictation with no sound = %q, want the monthly limit still", texts)
	}
}

func TestThePausedFreeUseIsNotTheMonthlyLimit(t *testing.T) {
	w := newWorld(t, "session-1")
	w.stand.SetLimitCode(fakecompute.FreePoolExhausted)

	if err := askHello(t, w); err == nil {
		t.Fatal("a chat over the free use was answered")
	}

	if texts := listHealthTexts(w); !slices.Equal(texts, []string{"Free use is paused until 31 December 2026"}) {
		t.Errorf("items = %q, want the paused free use", texts)
	}
}

func TestAReachedLimitOfATranscriptionIsTheSameHealthItem(t *testing.T) {
	w := newTranscription(t, "session-1")
	w.stand.SetLimitCode(fakecompute.LimitReached)

	w.transcribe(t, lecture)
	w.waitUntilNoRun(t, lecture)

	if texts := listHealthTexts(w.world); !slices.Equal(texts, []string{monthlyLimit}) {
		t.Fatalf("items = %q, want the monthly limit until the reset of the server", texts)
	}

	w.stand.SetLimitCode("")
	w.transcribe(t, lecture)
	w.waitUntilNoRun(t, lecture)

	if texts := listHealthTexts(w.world); len(texts) != 0 {
		t.Errorf("items after an answered transcription = %q, want none", texts)
	}
}
