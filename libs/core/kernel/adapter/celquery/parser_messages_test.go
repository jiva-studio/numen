package celquery

import (
	"strings"
	"testing"

	"cel.dev/cel-go/common"
	"cel.dev/cel-go/parser"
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
			for _, message := range messages {
				if test.matches(message) {
					return
				}
			}
			t.Errorf("%q gave %q, none of the wording the diagnostics match", test.text, messages)
		})
	}
}
