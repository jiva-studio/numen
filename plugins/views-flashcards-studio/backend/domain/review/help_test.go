package review_test

import (
	"os"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/markdown"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/domain/review"
)

func TestTheExampleOfTheHelpOfPresets(t *testing.T) {
	raw, err := os.ReadFile("../../../help/presets.md")
	if err != nil {
		t.Fatalf("read help: %v", err)
	}
	_, after, _ := strings.Cut(string(raw), "```markdown\n")
	example, _, _ := strings.Cut(after, "```")
	front := markdown.Parse(domain.FileStat{Path: "Sanskrit.md"}, []byte(example)).Frontmatter

	preset, problems := review.ReadPreset(front)
	if len(problems) != 0 || preset.NewADay != 8 || preset.Retention != 0.87 || len(preset.Load) != 2 {
		t.Errorf("preset = %+v, problems %v", preset, problems)
	}
}

func TestAValueOutsideItsRangeReturnsTheDefault(t *testing.T) {
	preset, problems := review.ReadPreset(map[string]any{"retention": 0.5, "new_a_day": 10000})
	defaults := review.NewDefaultPreset()
	if len(problems) != 2 || preset.Retention != defaults.Retention || preset.NewADay != defaults.NewADay {
		t.Errorf("preset = %+v, problems %v", preset, problems)
	}
}
