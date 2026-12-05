package permission_test

import (
	"testing"

	"github.com/jiva-studio/numen/plugins/agents-acp/backend/domain/permission"
)

func TestChooseOption(t *testing.T) {
	offered := []permission.Option{
		{ID: "reject-always", Kind: "reject_always"},
		{ID: "allow-1", Kind: "allow_once"},
		{ID: "allow-2", Kind: "allow_once"},
		{ID: "reject-1", Kind: "reject_once"},
	}
	cases := map[string]struct {
		isAllowed bool
		options   []permission.Option
		want      string
		isChosen  bool
	}{
		"an allowed tool takes the first allow-once option": {true, offered, "allow-1", true},
		"a tool that is not allowed takes reject-once":      {false, offered, "reject-1", true},
		"reject-always answers where reject-once is absent": {false, offered[:2], "reject-always", true},
		"an allowed tool is rejected where allow is absent": {true, []permission.Option{{ID: "r", Kind: "reject_once"}}, "r", true},
		"a request with no fitting option has no answer":    {true, []permission.Option{{ID: "x", Kind: "allow_always"}}, "", false},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			got, isChosen := permission.ChooseOption(tc.isAllowed, tc.options)
			if got != tc.want || isChosen != tc.isChosen {
				t.Fatalf("ChooseOption = %q, %v, want %q, %v", got, isChosen, tc.want, tc.isChosen)
			}
		})
	}
}
