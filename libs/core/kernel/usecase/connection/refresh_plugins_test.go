package connection_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	connectiondomain "github.com/jiva-studio/numen/libs/core/kernel/domain/connection"
	settingsdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/settings"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/connection"
)

func TestUpdateSendsTheConfigurationAgainToThePluginsThatUseTheConnection(t *testing.T) {
	f := newFixture(t)
	work := f.createOpenRouter(t, "Work")
	f.uses.use(work.ID, embeddings(), proofreading())

	if _, err := f.connection.Update.Execute(t.Context(), connection.UpdateRequest{ID: work.ID, Revision: work.Revision, Name: "Work 2"}); err != nil {
		t.Fatal(err)
	}

	if len(f.configured.refreshed) != 1 || !slices.Equal(f.configured.refreshed[0], []string{embeddings().PluginID, proofreading().PluginID}) {
		t.Errorf("refreshed = %v, want the two plugins in one send", f.configured.refreshed)
	}
}

func TestAnUpdateThatChangesNothingRefreshesNothing(t *testing.T) {
	f := newFixture(t)
	work := f.createOpenRouter(t, "Work")
	f.uses.use(work.ID, proofreading())

	_, err := f.connection.Update.Execute(t.Context(), connection.UpdateRequest{ID: work.ID, Revision: work.Revision + 5, Name: "Work 2"})

	if !errors.Is(err, connectiondomain.ErrStaleRevision) || len(f.configured.refreshed) != 0 {
		t.Errorf("err = %v, refreshed for %v", err, f.configured.refreshed)
	}
}

func TestUpdateSendsTheConfigurationOnceToAPluginWithSeveralRows(t *testing.T) {
	f := newFixture(t)
	work := f.createOpenRouter(t, "Work")
	chat := proofreading()
	chat.Operations = []string{"llm.chat"}
	f.uses.use(work.ID, proofreading(), chat)

	if _, err := f.connection.Update.Execute(t.Context(), connection.UpdateRequest{ID: work.ID, Revision: work.Revision, Name: "Work 2"}); err != nil {
		t.Fatal(err)
	}

	if len(f.configured.refreshed) != 1 || !slices.Equal(f.configured.refreshed[0], []string{proofreading().PluginID}) {
		t.Errorf("refreshed = %v, want proofreading once", f.configured.refreshed)
	}
}

func TestUpdateSendsNothingWhenOnlyTheApplicationNamesTheConnection(t *testing.T) {
	f := newFixture(t)
	work := f.createOpenRouter(t, "Work")
	f.uses.use(work.ID, connectiondomain.Use{PluginID: settingsdomain.AppOwner, PluginName: "Numen"})

	if _, err := f.connection.Update.Execute(t.Context(), connection.UpdateRequest{ID: work.ID, Revision: work.Revision, Name: "Work 2"}); err != nil {
		t.Fatal(err)
	}

	if len(f.configured.refreshed) != 0 {
		t.Errorf("refreshed = %v", f.configured.refreshed)
	}
}

func TestUpdateSendsNothingWhenNoPluginNamesTheConnection(t *testing.T) {
	f := newFixture(t)
	work := f.createOpenRouter(t, "Work")

	if _, err := f.connection.Update.Execute(t.Context(), connection.UpdateRequest{ID: work.ID, Revision: work.Revision, Name: "Work 2"}); err != nil {
		t.Fatal(err)
	}

	if len(f.configured.refreshed) != 0 {
		t.Errorf("refreshed = %v", f.configured.refreshed)
	}
}

func TestUpdateReportsAPluginThatCannotBeConfiguredAndKeepsTheChange(t *testing.T) {
	f := newFixture(t)
	work := f.createOpenRouter(t, "Work")
	f.uses.use(work.ID, embeddings())
	f.configured.fail = errors.New("embeddings did not answer")

	_, err := f.connection.Update.Execute(t.Context(), connection.UpdateRequest{ID: work.ID, Revision: work.Revision, Name: "Work 2"})

	if err != nil {
		t.Errorf("err = %v, want none: the plugin is configured on its next start", err)
	}
	if len(f.configured.reported) != 1 || !errors.Is(f.configured.reported[0], f.configured.fail) ||
		!strings.Contains(f.configured.reported[0].Error(), work.ID) {
		t.Errorf("reported = %v", f.configured.reported)
	}
	if stored := f.listStoredConnections(t); stored[0].Name != "Work 2" {
		t.Errorf("the change was not kept: %+v", stored)
	}
}

func TestRefreshPluginsReturnsErrorsFromListingUsesAndCancellationDuringRefresh(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	work := f.createOpenRouter(t, "Work")
	f.uses.use(work.ID, embeddings())
	deps := connection.NewDeps(f.repository, f.types, f.keys, f.uses, nil).AddPluginConfiguration(f.configured, f.configured.report)
	refresh := connection.NewRefreshPlugins(deps)
	f.uses.failList = errDisk
	if err := refresh.Execute(t.Context(), work.ID); !errors.Is(err, errDisk) || len(f.configured.refreshed) != 0 {
		t.Errorf("failed listing returned %v, refreshed = %v", err, f.configured.refreshed)
	}
	f.uses.failList = nil
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	f.configured.cancel = cancel
	f.configured.fail = errDisk
	if err := refresh.Execute(ctx, work.ID); !errors.Is(err, context.Canceled) || len(f.configured.reported) != 0 {
		t.Errorf("canceled refresh returned %v, reported = %v", err, f.configured.reported)
	}
}

func TestRefreshPluginsStopsWhenTheContextEnds(t *testing.T) {
	f := newFixture(t)
	work := f.createOpenRouter(t, "Work")
	f.uses.use(work.ID, embeddings())
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	deps := connection.NewDeps(f.repository, f.types, f.keys, f.uses, nil).AddPluginConfiguration(f.configured, f.configured.report)

	err := connection.NewRefreshPlugins(deps).Execute(ctx, work.ID)

	if !errors.Is(err, context.Canceled) || len(f.configured.refreshed) != 0 {
		t.Errorf("err = %v, refreshed = %v", err, f.configured.refreshed)
	}
}
