package connection_test

import (
	"errors"
	"testing"

	connectiondomain "github.com/jiva-studio/numen/libs/core/kernel/domain/connection"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"

	"github.com/jiva-studio/numen/libs/core/kernel/usecase/connection"
)

const agentPlugin = "org.example.agent"

func (f *fixture) getGrantRevision(t *testing.T, pluginID string) (string, bool) {
	t.Helper()
	revision, isGranted, err := connection.NewGetGrantRevision(connection.NewDeps(f.repository, f.types, f.keys, f.uses, testsupport.NoDetection{})).Execute(pluginID)
	if err != nil {
		t.Fatal(err)
	}
	return revision, isGranted
}

func TestGrantRevisionIncludesOnlyAvailableTypesServingGrantedOperations(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.uses.grants = []connectiondomain.Grant{{PluginID: agentPlugin, Operations: []string{"llm.complete"}}}
	f.types.types = append(f.types.types,
		agentType("org.example", "inactive", false, "llm.complete"),
		agentType("org.example", "other", true, "llm.embed"),
	)
	f.repository.connections = []connectiondomain.Connection{
		{ID: "c00000001", TypeID: "org.example/inactive", Revision: 2},
		{ID: "c00000002", TypeID: openRouterID, Revision: 3},
		{ID: "c00000003", TypeID: retiredID, Revision: 4},
		{ID: "c00000004", TypeID: "org.example/other", Revision: 5},
		{ID: "c00000005", TypeID: compatibleID, Revision: 6},
	}
	revision, granted := f.getGrantRevision(t, agentPlugin)
	if !granted || revision != "c00000002@3,c00000005@6" {
		t.Errorf("revision = %q, granted = %v", revision, granted)
	}
}

func TestGrantRevisionReturnsReadErrorsForGrantedPlugins(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.uses.grants = []connectiondomain.Grant{{PluginID: agentPlugin, Operations: []string{"llm.complete"}}}
	f.repository.failRead = errDisk
	deps := connection.NewDeps(f.repository, f.types, f.keys, f.uses, testsupport.NoDetection{})
	revision, granted, err := connection.NewGetGrantRevision(deps).Execute(agentPlugin)
	if !granted || revision != "" || !errors.Is(err, errDisk) {
		t.Errorf("revision = %q, granted = %v, err = %v", revision, granted, err)
	}
}

func TestTheGrantRevisionChangesWithTheConnectionsTheGrantReaches(t *testing.T) {
	f := newFixture(t)
	f.uses.grants = []connectiondomain.Grant{{PluginID: agentPlugin, PluginName: "Agent", Operations: []string{"llm.complete"}}}
	work := f.createOpenRouter(t, "Work")
	first, isGranted := f.getGrantRevision(t, agentPlugin)
	if !isGranted || first == "" {
		t.Fatalf("revision = %q, granted %v", first, isGranted)
	}

	if _, err := f.connection.Update.Execute(t.Context(), connection.UpdateRequest{ID: work.ID, Revision: work.Revision, Name: "Work 2"}); err != nil {
		t.Fatal(err)
	}
	updated, _ := f.getGrantRevision(t, agentPlugin)
	f.createCompatible(t, "Ollama", "http://localhost:11434/v1", "")
	added, _ := f.getGrantRevision(t, agentPlugin)

	if updated == first || added == updated {
		t.Errorf("revisions %q, %q, %q, want each change to give another", first, updated, added)
	}
}

func TestAPluginWithoutAGrantHasNoGrantRevision(t *testing.T) {
	f := newFixture(t)
	f.createOpenRouter(t, "Work")

	if revision, isGranted := f.getGrantRevision(t, agentPlugin); isGranted || revision != "" {
		t.Errorf("revision = %q, granted %v, want none", revision, isGranted)
	}
}
