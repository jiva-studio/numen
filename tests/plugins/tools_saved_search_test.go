package plugins

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
)

const savedSearchPlugin = "tools-saved-search"

func TestSavedSearchFindsANoteAfterItChanges(t *testing.T) {
	c := startCore(t, map[string]string{
		"Beans.md": "---\ntype: search\n---\n```numen-query\nwords(\"beans\")\n```\n",
		"Beds.md":  "Sow the beans in the raised beds.\n",
		"Pots.md":  "Grow the tomatoes in the pots.\n",
	}, map[string]map[string]any{savedSearchPlugin: {"refreshMinutes": 0}})
	c.waitForSavedResults(t, "Beds.md")

	c.writeFile(t, "Pots.md", "Grow the beans in the pots.\n")

	c.waitForSavedResults(t, "Beds.md", "Pots.md")
}

func (c *core) waitForSavedResults(t *testing.T, want ...string) {
	t.Helper()
	waitFor(t, "the saved results "+strings.Join(want, ", "), func(ctx context.Context) error {
		var saved struct {
			ComputedAt string `json:"computedAt"`
			Failure    string `json:"failure"`
			Results    []struct {
				Path string `json:"path"`
			} `json:"results"`
		}
		if err := c.call(ctx, "md.numen.tools.saved.search/GetResults", map[string]any{"path": "Beans.md"}, &saved); err != nil {
			return err
		}
		var paths []string
		for _, one := range saved.Results {
			paths = append(paths, one.Path)
		}
		slices.Sort(paths)
		if !slices.Equal(paths, want) {
			return fmt.Errorf("the saved search returned %+v", saved)
		}
		return nil
	})
}
