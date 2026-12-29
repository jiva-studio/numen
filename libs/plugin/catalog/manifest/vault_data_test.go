package manifest_test

import (
	"errors"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
)

func TestVaultDataWithACleanLowercaseMaskIsTaken(t *testing.T) {
	declared := manifest.VaultDataList{
		{ID: "history", Files: "history/*.db", Title: "data.history", Description: "data.history.description"},
		{ID: "state", Files: "state.json", Title: "data.state", Description: "data.state.description"},
	}

	if issues := declared.ListIssues(); len(issues) != 0 {
		t.Errorf("the issues were %v", issues)
	}
}

func TestVaultDataDeclaredWronglyIsRefused(t *testing.T) {
	good := manifest.VaultData{ID: "history", Files: "history/*.db", Title: "data.history", Description: "data.history.description"}
	cases := map[string]manifest.VaultDataList{
		"no id":                  {{Files: good.Files, Title: good.Title, Description: good.Description}},
		"no title":               {{ID: good.ID, Files: good.Files, Description: good.Description}},
		"no description":         {{ID: good.ID, Files: good.Files, Title: good.Title}},
		"an id twice":            {good, good},
		"no mask":                {{ID: "a", Title: "a", Description: "a"}},
		"a mask out of folder":   {{ID: "a", Title: "a", Description: "a", Files: "../*.db"}},
		"an absolute mask":       {{ID: "a", Title: "a", Description: "a", Files: "/history/*.db"}},
		"a hidden element":       {{ID: "a", Title: "a", Description: "a", Files: ".history/*.db"}},
		"an upper case letter":   {{ID: "a", Title: "a", Description: "a", Files: "History/*.db"}},
		"a wildcard in a folder": {{ID: "a", Title: "a", Description: "a", Files: "*/a.db"}},
		"a broken pattern":       {{ID: "a", Title: "a", Description: "a", Files: "history/[.db"}},
		"a backslash":            {{ID: "a", Title: "a", Description: "a", Files: `history\a.db`}},
	}

	for name, declared := range cases {
		issues := declared.ListIssues()
		if len(issues) == 0 || !errors.Is(issues[0], manifest.ErrInvalidVaultData) {
			t.Errorf("%s: the issues were %v", name, issues)
		}
	}
}
