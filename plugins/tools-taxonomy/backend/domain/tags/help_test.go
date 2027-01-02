package tags_test

import (
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/markdown"
	"github.com/jiva-studio/numen/plugins/tools-taxonomy/backend/domain/tags"
)

func readTags(text string) []string {
	note := markdown.Parse(domain.FileStat{Path: "Note.md"}, []byte(text))
	return tags.Parse(note.Frontmatter[tags.FrontmatterKey])
}

func TestTheExamplesOfTheHelpOfTags(t *testing.T) {
	raw, err := os.ReadFile("../../../help/tags.md")
	if err != nil {
		t.Fatalf("read help: %v", err)
	}
	var got [][]string
	for _, part := range strings.Split(string(raw), "```markdown\n")[1:] {
		example, _, _ := strings.Cut(part, "```")
		got = append(got, readTags(example))
	}
	want := [][]string{{"Projects/Web", "River"}, {"River"}}
	if !slices.EqualFunc(got, want, slices.Equal[[]string]) {
		t.Errorf("tags = %q, want %q", got, want)
	}
}

func TestATagInTheTextIsNotATagOfTheNote(t *testing.T) {
	if got := readTags("A #River in the text.\n"); len(got) != 0 {
		t.Errorf("tags = %q, want none", got)
	}
}
