package history_test

import (
	"slices"
	"testing"
	"time"

	historydomain "github.com/jiva-studio/numen/libs/core/kernel/domain/history"
	vaultdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/vault"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/history"
)

const agentsPlugin = "md.numen.agents.tools.vault"

func getPluginName(pluginID string) string {
	if pluginID == agentsPlugin {
		return "Vault tools"
	}
	return pluginID
}

func TestListChangesReturnsTheWritesOfTheVaultNewestFirstAPageAtATime(t *testing.T) {
	f := openHistoryFixture(t, map[string]string{"Heat.md": "# Heat\n", "Cold.md": "# Cold\n"})
	f.write(t.Context(), t, "Heat.md", "# Heat\nHeat flows from the warmer body.\n")
	f.clock.Advance(time.Minute)
	agent := vaultdomain.WithChangeSet(vaultdomain.WithCaller(t.Context(), agentsPlugin), "01JRUNHEAT0000000000000000")
	f.write(agent, t, "Cold.md", "# Cold\nCold is the absence of heat.\n")
	list := history.NewListChanges(f.db.Vaults().History(), getPluginName)

	first, err := list.Execute(t.Context(), f.vault.ID, historydomain.Query{Limit: 1})
	if err != nil {
		t.Fatal(err)
	}
	second, err := list.Execute(t.Context(), f.vault.ID, historydomain.Query{Limit: 1, Before: first[0].Entry.ID})
	if err != nil {
		t.Fatal(err)
	}

	got := slices.Concat(first, second)
	if len(got) != 2 || got[0].Entry.Path != "Cold.md" || got[1].Entry.Path != "Heat.md" {
		t.Fatalf("two pages listed %+v, want Cold.md then Heat.md", got)
	}
	if got[0].CallerName != "Vault tools" || got[0].Entry.ChangeSet == "" {
		t.Errorf("the write of the agent was listed as %+v", got[0])
	}
	if got[1].CallerName != "" || got[1].Entry.Caller != "" {
		t.Errorf("the write of the person was listed as %+v", got[1])
	}
}
