package searchnote_test

import (
	"os"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/tools-saved-search/backend/searchnote"
)

func TestTheExamplesOfTheHelpOfSavedSearches(t *testing.T) {
	raw, err := os.ReadFile("../../help/saved-searches.md")
	if err != nil {
		t.Fatalf("read help: %v", err)
	}
	parts := strings.Split(string(raw), "````markdown\n")[1:]
	if len(parts) != 2 {
		t.Fatalf("examples = %d, want 2", len(parts))
	}
	for _, part := range parts {
		example, _, _ := strings.Cut(part, "\n````")
		definition, problems := searchnote.Read(domain.FileStat{Path: "Rivers.md"}, []byte(example+"\n"))
		if len(problems) != 0 || definition.Query == "" {
			t.Errorf("%q: query %q, problems %v", example, definition.Query, problems)
		}
	}
}

func TestTheLimitsOfTheHelpOfSavedSearches(t *testing.T) {
	const head = "---\ntype: search\n---\n\n"
	const block = "```numen-query\nwords(\"tide\")\n```\n"
	for name, body := range map[string]string{
		"no block":       "Text only.\n",
		"two blocks":     block + block,
		"an empty block": "```numen-query\n```\n",
	} {
		_, problems := searchnote.Read(domain.FileStat{Path: "Tide.md"}, []byte(head+body))
		if len(problems) != 1 {
			t.Errorf("%s: problems %v, want one", name, problems)
		}
	}
}
