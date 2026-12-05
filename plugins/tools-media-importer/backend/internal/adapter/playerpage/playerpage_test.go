package playerpage_test

import (
	"strings"
	"testing"

	"github.com/jiva-studio/numen/plugins/tools-media-importer/backend/internal/adapter/playerpage"
)

func TestRenderPlayerPageFramesThePlayerAndEscapesTheLink(t *testing.T) {
	got, err := playerpage.Renderer{}.RenderPlayerPage(`https://example.com/watch?v=a&t="1"`, "https://player.example.com/embed/a")
	if err != nil {
		t.Fatal(err)
	}
	page := string(got)
	for _, want := range []string{
		`<iframe src="https://player.example.com/embed/a"`,
		`title="https://example.com/watch?v=a&amp;t=&#34;1&#34;"`,
		`sandbox="allow-scripts allow-same-origin allow-popups allow-presentation"`,
		`referrerpolicy="strict-origin-when-cross-origin"`,
	} {
		if !strings.Contains(page, want) {
			t.Errorf("the page lacks %q:\n%s", want, page)
		}
	}
}
