package service

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/clock/clocktest"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/command"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/hostcall"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/server"
	"github.com/jiva-studio/numen/plugins/tools-saved-search/backend/api"
	"github.com/jiva-studio/numen/plugins/tools-saved-search/backend/internal/adapter/recordjson"
	"github.com/jiva-studio/numen/plugins/tools-saved-search/backend/internal/adapter/settings"
	"github.com/jiva-studio/numen/plugins/tools-saved-search/backend/internal/testsupport"
	"github.com/jiva-studio/numen/plugins/tools-saved-search/backend/usecase/refresh"
)

const (
	testPath = "Tides.md"
	testBody = "---\ntype: search\n---\n```numen-query\nwords(\"tide\")\n```\n"
)

func newAppForTest(window *testsupport.Window, files *testsupport.Vault, searches *testsupport.Searches) *App {
	store := testsupport.NewFolder()
	return NewAppOver(Hosts{
		Open: func(domain.VaultID) refresh.Vault {
			return refresh.Vault{Notes: files, Lookup: files, Search: searches, Store: store, Records: recordjson.Codec{}}
		},
		Window: window, Tasks: &testsupport.Tasks{},
	}, settings.NewStore(), &clocktest.Fake{})
}

func TestMountAndIndexChangesReportAMissingHost(t *testing.T) {
	t.Setenv(hostcall.HostPortEnv, "")
	app := NewApp()
	if err := app.Mount(server.New()); !errors.Is(err, hostcall.ErrNoHost) {
		t.Errorf("Mount = %v, want the missing host error", err)
	}
	if err := app.HandleEvent(t.Context(), "onIndexChanged:harbor"); !errors.Is(err, hostcall.ErrNoHost) {
		t.Errorf("HandleEvent = %v, want the missing host error", err)
	}
}

func TestIndexChangesReportAReadFailure(t *testing.T) {
	app := newAppForTest(&testsupport.Window{}, testsupport.NewVault(), testsupport.NewSearches())
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := app.HandleEvent(ctx, "onIndexChanged:harbor"); !errors.Is(err, context.Canceled) {
		t.Errorf("HandleEvent = %v, want the canceled read", err)
	}
	app.Wait()
}

func TestCommandsAndResultsRequireTheShownVault(t *testing.T) {
	failure := errors.New("the window is closed")
	app := newAppForTest(&testsupport.Window{Err: failure}, testsupport.NewVault(), testsupport.NewSearches())
	built := app.parts
	ctx := t.Context()
	if _, err := newCreateCommand(built)(ctx, command.Request{}); !errors.Is(err, failure) {
		t.Errorf("create = %v, want the window error", err)
	}
	if _, err := getResults(ctx, built, api.GetResultsRequest{}); !errors.Is(err, failure) {
		t.Errorf("results = %v, want the window error", err)
	}
	if err := watchResults(ctx, built, api.WatchResultsRequest{}, func(api.ResultsChange) error { return nil }); !errors.Is(err, failure) {
		t.Errorf("watch = %v, want the window error", err)
	}
	if _, err := updateSearch(ctx, built, api.UpdateSearchRequest{}); !errors.Is(err, failure) {
		t.Errorf("update = %v, want the window error", err)
	}
	if _, err := listSearchFunctions(ctx, built); !errors.Is(err, failure) {
		t.Errorf("functions = %v, want the window error", err)
	}
}

func TestWatchReportsTheFirstFailedSendWithoutStartingASearch(t *testing.T) {
	files, searches := testsupport.NewVault(), testsupport.NewSearches()
	files.WriteFile(testPath, testBody)
	app := newAppForTest(&testsupport.Window{Vault: domain.Vault{ID: "harbor"}}, files, searches)
	failure := errors.New("the tab closed")
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	err := watchResults(ctx, app.parts, api.WatchResultsRequest{Path: testPath}, func(api.ResultsChange) error {
		cancel()
		return failure
	})
	app.Wait()
	if !errors.Is(err, failure) || len(searches.ListStarted()) != 0 {
		t.Errorf("watch = %v, searches = %v, want the send failure and no searches", err, searches.ListStarted())
	}
}

func TestWatchReportsTheFailureOfALaterSend(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		files, searches := testsupport.NewVault(), testsupport.NewSearches()
		files.WriteFile(testPath, testBody)
		app := newAppForTest(&testsupport.Window{Vault: domain.Vault{ID: "harbor"}}, files, searches)
		failure := errors.New("the tab closed")
		count := 0
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		err := watchResults(ctx, app.parts, api.WatchResultsRequest{Path: testPath}, func(api.ResultsChange) error {
			count++
			if count > 1 {
				cancel()
				return failure
			}
			return nil
		})
		app.Wait()
		if !errors.Is(err, failure) || count != 2 {
			t.Errorf("watch = %v after %d sends, want the second send to fail", err, count)
		}
	})
}

func TestTheToolOutputDistinguishesMissingProblemsFromAnEmptyList(t *testing.T) {
	if got := writeProblems(nil); got != nil {
		t.Errorf("writeProblems(nil) = %v, want nil", got)
	}
}

func TestMissingVaultReturnsThePreconditionError(t *testing.T) {
	err := convertNoteError(testPath, host.ErrNoVault)
	if failure, ok := errors.AsType[*server.APIError](err); !ok || failure.Code != server.CodeFailedPrecondition || failure.Message != "error.noVault" {
		t.Errorf("error = %v, want the missing vault error", err)
	}
}
