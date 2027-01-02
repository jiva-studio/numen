package texttemplate_test

import (
	"os"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/plugins/tools-templates/backend/internal/adapter/texttemplate"
)

func TestTheExamplesOfTheHelpOfTemplates(t *testing.T) {
	raw, err := os.ReadFile("../../../../help/templates.md")
	if err != nil {
		t.Fatalf("read help: %v", err)
	}
	parts := strings.Split(string(raw), "```text\n")[1:]
	if len(parts) != 2 {
		t.Fatalf("examples = %d, want 2", len(parts))
	}
	for _, part := range parts {
		example, _, _ := strings.Cut(part, "```")
		if got := render(t, example); strings.Contains(got, "{{") {
			t.Errorf("rendered %q", got)
		}
	}
}

func TestTheLimitsOfTheHelpOfTemplates(t *testing.T) {
	for _, text := range []string{
		`{{ printf "a" }}`, `{{ print "a" }}`, `{{ println "a" }}`, `{{ html "a" }}`, `{{ js "a" }}`,
		`{{ call .now }}`, `{{ .missing }}`,
	} {
		if _, err := texttemplate.New(nil).Render(t.Context(), "T.md", text, getData()); err == nil {
			t.Errorf("%s rendered", text)
		}
	}
	if got := render(t, `{{ "{{" }}`); got != "{{" {
		t.Errorf("literal braces = %q", got)
	}
}
