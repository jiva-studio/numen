package toolstest_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/tools"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/tools/toolstest"
)

type toolLister struct {
	tools []*tools.ToolInfo
	err   error
}

func (l toolLister) ListTools(context.Context) (tools.ToolList, error) {
	return tools.ToolList{Tools: l.tools}, l.err
}

// errorRecorder records the errors of a check instead of failing the test.
type errorRecorder struct {
	testing.TB
	errors []string
}

func (r *errorRecorder) Errorf(format string, args ...any) {
	r.errors = append(r.errors, fmt.Sprintf(format, args...))
}

func listTextErrors(t *testing.T, lister toolstest.ToolLister) []string {
	t.Helper()
	recorder := &errorRecorder{TB: t}
	toolstest.CheckTexts(recorder, lister)
	return recorder.errors
}

func newGuestTools() []*tools.ToolInfo {
	return []*tools.ToolInfo{
		{
			Name: "guest_add", Description: "Add a guest to the list that guest_list returns.",
			InputSchema:  []byte(`{"type":"object","properties":{"fullName":{"type":"string","description":"the name of the guest"}}}`),
			OutputSchema: []byte(`{"type":"object","properties":{"guestId":{"type":"string","description":"the id for guest_list"}}}`),
			Instructions: []string{"Call guest_add once per guest, for example \"Ada\".", "Use the name of the invitation."},
		},
		{Name: "guest_list", Description: "List the guests.", InputSchema: []byte(`{"type":"object"}`)},
	}
}

func requireOneError(t *testing.T, got []string, want string) {
	t.Helper()
	if len(got) != 1 || !strings.Contains(got[0], want) {
		t.Errorf("errors = %q, want one with %q", got, want)
	}
}

func TestCheckTextsAcceptsToolsThatFollowTheRules(t *testing.T) {
	if got := listTextErrors(t, toolLister{tools: newGuestTools()}); len(got) != 0 {
		t.Errorf("errors = %q, want none", got)
	}
}

func TestCheckTextsReportsATextThatBreaksARule(t *testing.T) {
	setInstruction := func(sentence string) func(*tools.ToolInfo) {
		return func(tool *tools.ToolInfo) { tool.Instructions = []string{sentence} }
	}
	setDescription := func(text string) func(*tools.ToolInfo) {
		return func(tool *tools.ToolInfo) { tool.Description = text }
	}
	setInput := func(schema string) func(*tools.ToolInfo) {
		return func(tool *tools.ToolInfo) { tool.InputSchema = []byte(schema) }
	}
	setOutput := func(schema string) func(*tools.ToolInfo) {
		return func(tool *tools.ToolInfo) { tool.OutputSchema = []byte(schema) }
	}
	for _, tt := range []struct {
		name   string
		change func(tool *tools.ToolInfo)
		want   string
	}{
		{"narrative word in the description", setDescription("Add a person."), `the description has the narrative words "person"`},
		{"narrative word in an instruction", setInstruction("guest_add refuses a second guest."), `an instruction has the narrative words "refuses"`},
		{"tool of another plugin in the description", setDescription("Add the guests of note_read."), "the description names note_read"},
		{"tool of another plugin in an instruction", setInstruction("Call guest_add after `note_read`."), "an instruction names note_read"},
		{"longer name that starts with a tool name", setDescription("See guest_list_all."), "the description names guest_list_all"},
		{"two sentences in an instruction", setInstruction("Call guest_add once. List the guests first."), "an instruction is not one sentence"},
		{"line break in an instruction", setInstruction("Call guest_add\nonce."), "an instruction is not one sentence"},
		{"instruction without a full stop", setInstruction("Call guest_add once"), "an instruction is not one sentence"},
		{"space before an instruction", setInstruction(" Call guest_add once."), "an instruction is not one sentence"},
		{"instructions without the tool name", setInstruction("Call guest_list first."), "no instruction names the tool"},
		{"input schema that is not JSON", setInput(`{`), "a schema is not JSON"},
		{"snake_case property", setInput(`{"properties":{"full_name":{}}}`), `the property "full_name" of a schema is not lowerCamelCase`},
		{"PascalCase property of the result", setOutput(`{"properties":{"GuestId":{}}}`), `the property "GuestId" of a schema is not lowerCamelCase`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			listed := newGuestTools()
			tt.change(listed[0])
			requireOneError(t, listTextErrors(t, toolLister{tools: listed}), "guest_add: "+tt.want)
		})
	}
}

func TestCheckTextsReadsEachSchemaInsideASchema(t *testing.T) {
	const inner = `{"description":"the guest of note_read"}`
	for _, schema := range []string{
		inner,
		`{"properties":{"guest":` + inner + `}}`,
		`{"items":` + inner + `}`,
		`{"additionalProperties":` + inner + `}`,
		`{"$defs":{"guest":` + inner + `}}`,
		`{"definitions":{"guest":` + inner + `}}`,
		`{"anyOf":[{"type":"null"},` + inner + `]}`,
		`{"oneOf":[{"type":"null"},` + inner + `]}`,
		`{"allOf":[{"type":"object"},` + inner + `]}`,
		`{"properties":{"guests":{"type":["null","array"],"items":{"properties":{"host":` + inner + `}}}}}`,
	} {
		t.Run(schema, func(t *testing.T) {
			listed := newGuestTools()
			listed[0].OutputSchema = []byte(schema)
			requireOneError(t, listTextErrors(t, toolLister{tools: listed}), "guest_add: a description in a schema names note_read")
		})
	}
}

func TestCheckTextsReportsEachNarrativeWord(t *testing.T) {
	for _, words := range []string{
		"person", "in front of", "stand", "stands", "standing", "cut by", "light", "lights", "is called", "you did not see",
		"hand this", "say back", "files it under", "speak", "hold", "holds", "holding", "reach", "reaches", "reaching",
		"carry", "carries", "carried", "carrying", "refuse", "refuses", "refused", "refusing", "lies inside", "goes to", "lit",
		"take the coat off", "takes a hat off", "taking it off", "Holds",
	} {
		t.Run(words, func(t *testing.T) {
			listed := newGuestTools()
			listed[1].Description = "The guest " + words + " the door."
			requireOneError(t, listTextErrors(t, toolLister{tools: listed}), fmt.Sprintf("guest_list: the description has the narrative words %q", words))
		})
	}
}

func TestCheckTextsReportsAPluginWithoutTools(t *testing.T) {
	requireOneError(t, listTextErrors(t, toolLister{}), "the plugin lists no tools")
}

func TestCheckTextsReportsAFailedListing(t *testing.T) {
	requireOneError(t, listTextErrors(t, toolLister{err: errors.New("no connection")}), "no connection")
}
