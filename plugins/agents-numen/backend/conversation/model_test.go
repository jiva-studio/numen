package conversation_test

import (
	"testing"

	"github.com/jiva-studio/numen/plugins/agents-numen/backend/conversation"
)

func TestWriteAndParseChoice(t *testing.T) {
	want := conversation.Choice{ConnectionID: "conn|1%raw", ModelID: "model|a"}
	encoded := conversation.WriteChoice(want)

	got, ok := conversation.ParseChoice(encoded)
	if !ok || got != want {
		t.Fatalf("ParseChoice(%q) = (%+v, %v), want (%+v, true)", encoded, got, ok, want)
	}
}

func TestParseChoiceRejectsMalformed(t *testing.T) {
	cases := []string{
		"",
		"no-separator",
		"|model",
		"conn|",
		"|",
	}
	for _, input := range cases {
		got, ok := conversation.ParseChoice(input)
		if ok || got != (conversation.Choice{}) {
			t.Errorf("ParseChoice(%q) = (%+v, %v), want empty, false", input, got, ok)
		}
	}
}
