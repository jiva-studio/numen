package service

import (
	"testing"

	"github.com/jiva-studio/numen/plugins/connections-llm/backend/fakeopenai"
)

func TestTheSourceOfAProfileNamesTheTypeAndTheAddressAndNeverTheKey(t *testing.T) {
	_, address := startFakeServer(t, fakeopenai.Config{})
	call := newCall("openai-compatible", address+"?token=abc#frag", testKey, "text-embedding-3-small")
	profile, err := newTestService(t).GetProfile(newContext(t), call)
	if err != nil {
		t.Fatal(err)
	}
	want := "md.numen.connections.llm/openai-compatible " + address
	if profile.GetSource() != want {
		t.Errorf("source = %q, want %q", profile.GetSource(), want)
	}
}
