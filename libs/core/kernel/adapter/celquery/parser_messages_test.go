package celquery

import (
	"slices"
	"strings"
	"testing"

	"cel.dev/cel-go/common"
	"cel.dev/cel-go/parser"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/searchquery"
	"github.com/jiva-studio/numen/libs/shared/protocol/texts"
)

func readParserMessages(t *testing.T, text string) []string {
	t.Helper()
	recovering, err := parser.NewParser(parser.Macros())
	if err != nil {
		t.Fatalf("NewParser() error = %v", err)
	}
	_, errs := recovering.Parse(common.NewTextSource(text))
	var messages []string
	for _, one := range errs.GetErrors() {
		messages = append(messages, one.Message)
	}
	return messages
}

func TestTheParserMessagesTheDiagnosticsMatchAreStillWorded(t *testing.T) {
	tests := []struct {
		name    string
		text    string
		matches func(message string) bool
	}{
		{"a character the lexer rejects", `tag == "a" # b`, func(m string) bool { return strings.Contains(m, lexerErrorMessagePart) }},
		{"a parenthesis never closed", `(tag == "a"`, func(m string) bool { return strings.Contains(m, messageMissingParen) }},
		{"a second condition with no join", `tag == "a" name == "b"`, func(m string) bool {
			return strings.Contains(m, messageExpectingEnd) && offendingInput.MatchString(m)
		}},
		{"a name the grammar does not expect", `tag == == "a"`, func(m string) bool { return offendingInput.MatchString(m) }},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			messages := readParserMessages(t, test.text)
			if !slices.ContainsFunc(messages, test.matches) {
				t.Errorf("%q gave %q, none of the wording the diagnostics match", test.text, messages)
			}
		})
	}
}

func TestACheckMessageNamesTheOperatorOrTheArguments(t *testing.T) {
	catalog := searchquery.Catalog{Functions: []searchquery.Function{
		{Name: "noArgs"},
		{Name: "oneArg", Args: []searchquery.ValueType{searchquery.TypeString}},
	}}
	for message, want := range map[string]string{
		"something completely unrelated":                                  "This part of the query does not fit here",
		"found no matching overload for '_+_' applied to '(string, int)'": "The values on both sides of + do not fit together",
		"found no matching overload for 'unknownFn' applied to '(int)'":   "This part of the query does not fit here",
		"found no matching overload for 'noArgs' applied to '(int)'":      "noArgs takes nothing in its parentheses",
		"found no matching overload for 'oneArg' applied to '(int)'":      "oneArg takes one text in quotes",
	} {
		if got := texts.GetSearchProblemText(getCheckMessage(message, catalog)); got != want {
			t.Errorf("getCheckMessage(%q) = %q, want %q", message, got, want)
		}
	}
}
