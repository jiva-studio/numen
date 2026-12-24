package index

import (
	"errors"
	"testing"

	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/domain/conversation"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/ports"
)

func TestChatGroupsRequireOneRunPerTurn(t *testing.T) {
	const (
		run      = "00000000-0000-4000-8000-000000000001"
		other    = "00000000-0000-4000-8000-000000000002"
		question = "00000000-0000-4000-8000-000000000003"
		answer   = "00000000-0000-4000-8000-000000000004"
	)
	first := ports.Fragment{RunID: run, Selector: question, Turn: 2}
	if err := validateGroups([]ports.Fragment{{Turn: -1}, first, {RunID: run, Selector: answer, Turn: 2}}); err != nil {
		t.Fatal(err)
	}
	for _, part := range []ports.Fragment{
		{Turn: 0}, {RunID: run, Turn: -1}, {Selector: answer, Turn: 2},
		{RunID: run, Selector: answer, Turn: -1}, {RunID: other, Selector: answer, Turn: 2},
		{RunID: run, Selector: answer, Turn: 3},
	} {
		if err := validateGroups([]ports.Fragment{first, part}); !errors.Is(err, conversation.ErrInvalid) {
			t.Fatalf("accepted %+v: %v", part, err)
		}
	}
}
