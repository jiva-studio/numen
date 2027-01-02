package service_test

import (
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/tools"
)

const mathID = "org.example.math/math"

func TestHelpSearchNeedsNoVault(t *testing.T) {
	h := newToolHost(t)

	for arguments, want := range map[string]string{
		`{"query":"equation"}`: `{"topics":[{"id":"org.example.math/math","pluginName":"Math","title":"Math",` +
			`"description":"Write a formula or an equation.","isEnabled":false}]}`,
		`{"id":"` + mathID + `"}`: `{"topic":{"id":"org.example.math/math","pluginName":"Math","title":"Math",` +
			`"description":"Write a formula or an equation.","isEnabled":false},"text":"Write $x$."}`,
	} {
		answer, failure := h.call(t, tools.Call{Name: "help_search", Arguments: []byte(arguments)})

		if failure != "" || string(answer) != want {
			t.Errorf("%s gave %s and %q, want %s", arguments, answer, failure, want)
		}
	}
}

func TestHelpSearchReportsThatNothingMatches(t *testing.T) {
	answer, failure := newToolHost(t).call(t, tools.Call{Name: "help_search", Arguments: []byte(`{"query":"volcano"}`)})

	if failure != "" || !strings.Contains(string(answer), "No topic matches") || !strings.Contains(string(answer), mathID) {
		t.Errorf("gave %s and %q", answer, failure)
	}
}

func TestHelpSearchRejectsAQueryWithAnIDAndAnUnknownID(t *testing.T) {
	h := newToolHost(t)

	for arguments, want := range map[string]string{
		`{"query":"math","id":"` + mathID + `"}`: "help_search: give query or id, not both",
		`{"id":"org.example.math/tables"}`:       "no help topic",
	} {
		if failure := h.getRejection(t, "help_search", arguments); !strings.Contains(failure, want) {
			t.Errorf("%s gave %q, want %q", arguments, failure, want)
		}
	}
}

func TestTheToolsThatWriteANoteNameTheHelp(t *testing.T) {
	for _, tool := range listVaultTools(t).Tools {
		isWriting := tool.Name == "note_create" || tool.Name == "note_write" || tool.Name == "note_edit"
		if isWriting && !hasToolName(tool.Description, "help_search") {
			t.Errorf("the description of %s does not name help_search: %s", tool.Name, tool.Description)
		}
	}
}
