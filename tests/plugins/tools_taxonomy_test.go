package plugins

import (
	"context"
	"fmt"
	"maps"
	"testing"
)

const taxonomyPlugin = "tools-taxonomy"

func TestTagRenameWritesTheFrontmatterOfTheNotes(t *testing.T) {
	c, a := startAgent(t, taxonomyPlugin, map[string]string{
		"Beds.md":  "---\nid: 01KR6T0B2C3D4E5F6G7H8J9K0M\ntags:\n  - veg\n---\nRows of beans.\n",
		"Pots.md":  "---\nid: 01KR6T0B2C3D4E5F6G7H8J9K0N\ntags:\n  - veg/spring\n---\nPots of peas.\n",
		"Coast.md": "---\ntags:\n  - sea\n---\nThe tide.\n",
	})

	var renamed struct {
		ChangedCount int `json:"changedCount"`
	}
	a.callTool(t, "tag_rename", arguments{"from": "veg", "to": "vegetables"}, &renamed)

	if renamed.ChangedCount != 2 {
		t.Errorf("tag_rename changed %d notes, want 2", renamed.ChangedCount)
	}
	for path, want := range map[string]string{
		"Beds.md":  "---\nid: 01KR6T0B2C3D4E5F6G7H8J9K0M\ntags:\n  - vegetables\n---\nRows of beans.\n",
		"Pots.md":  "---\nid: 01KR6T0B2C3D4E5F6G7H8J9K0N\ntags:\n  - vegetables/spring\n---\nPots of peas.\n",
		"Coast.md": "---\ntags:\n  - sea\n---\nThe tide.\n",
	} {
		if got := readNote(t, c, path); got != want {
			t.Errorf("%s holds %q, want %q", path, got, want)
		}
	}
}

func TestNoteEditedOutsideChangesTheListOfTags(t *testing.T) {
	c := startCore(t, map[string]string{"Beds.md": "---\ntags: [beans]\n---\nRows of beans.\n"}, map[string]map[string]any{taxonomyPlugin: nil})
	c.waitForTags(t, map[string]int{"beans": 1})

	c.writeFile(t, "Beds.md", "---\ntags: [peas]\n---\nRows of peas.\n")

	c.waitForTags(t, map[string]int{"peas": 1})
}

func (c *core) waitForTags(t *testing.T, want map[string]int) {
	t.Helper()
	waitFor(t, fmt.Sprintf("the tags %v", want), func(ctx context.Context) error {
		var list struct {
			Tags []struct {
				Tag   string `json:"tag"`
				Count int    `json:"count"`
			} `json:"tags"`
		}
		if err := c.call(ctx, "md.numen.tools.taxonomy/GetTags", struct{}{}, &list); err != nil {
			return err
		}
		counts := make(map[string]int, len(list.Tags))
		for _, one := range list.Tags {
			counts[one.Tag] = one.Count
		}
		if !maps.Equal(counts, want) {
			return fmt.Errorf("the tags are %v", counts)
		}
		return nil
	})
}
