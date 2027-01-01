package service

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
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

type testVault struct {
	*testsupport.Vault
	isUnlisted bool
	hasListed  bool
}

func (v *testVault) ListFileChanges(ctx context.Context, _ host.FileChangeQuery) (host.FileChangePage, error) {
	return host.FileChangePage{}, ctx.Err()
}

func (v *testVault) ListPathsOfType(ctx context.Context, noteType domain.NoteType) ([]string, error) {
	if v.isUnlisted {
		v.hasListed = true
		return nil, nil
	}
	return v.Vault.ListPathsOfType(ctx, noteType)
}

func newAppForTest(window *testsupport.Window, files *testVault, searches *testsupport.Searches) *App {
	store := testsupport.NewFolder()
	return NewAppOver(Hosts{
		Open: func(domain.VaultID) refresh.Vault {
			return refresh.Vault{Feed: files, IndexStates: recordjson.IndexCodec{}, Notes: files, Lookup: files, Search: searches, Store: store, Records: recordjson.Codec{}}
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
	if err := app.HandleEvent(t.Context(), "onFilesChanged:harbor"); !errors.Is(err, hostcall.ErrNoHost) {
		t.Errorf("HandleEvent = %v, want the missing host error", err)
	}
}

func TestMountRegistersThePluginServices(t *testing.T) {
	t.Setenv(hostcall.HostPortEnv, "1")
	app := NewApp()
	handler, err := server.NewLinkedHandler(map[string]string{hostcall.PluginTokenEnv: "test"}, app.Mount)
	if err != nil {
		t.Fatal(err)
	}
	if app.parts == nil || app.parts.hosts.Open == nil || app.parts.hosts.Window == nil || app.parts.hosts.Tasks == nil {
		t.Fatal("mounting did not connect the plugin to the host")
	}
	vault := app.parts.hosts.Open("harbor")
	if vault.Notes == nil || vault.Lookup == nil || vault.Search == nil || vault.Store == nil || vault.Records == nil {
		t.Fatal("the plugin cannot read, search or cache the vault")
	}
	for _, path := range []string{"/numen.v1.PluginCommandService/RunCommand", "/numen.v1.PluginToolService/ListTools"} {
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, httptest.NewRequestWithContext(t.Context(), http.MethodPost, path, nil))
		if response.Code != http.StatusUnauthorized {
			t.Errorf("%s returned %d, want the authentication check of the mounted service", path, response.Code)
		}
	}
}

func TestTheFirstCallOpensTheSameClientsThatLaterCallsUse(t *testing.T) {
	t.Setenv(hostcall.HostPortEnv, "1")
	app := NewApp()
	first, err := app.getParts()
	if err != nil || first == nil {
		t.Fatalf("the first call returned %v, %v", first, err)
	}
	second, err := app.getParts()
	if err != nil || first != second {
		t.Errorf("the second call returned %v, %v, want the original clients", second, err)
	}
}

func TestCloseWaitsForAnInteractiveSearch(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		files, searches := testsupport.NewVault(), testsupport.NewSearches()
		files.WriteFile(testPath, testBody)
		release := searches.HoldSearch(`words("tide")`)
		app := newAppForTest(&testsupport.Window{Vault: domain.Vault{ID: "harbor"}}, &testVault{Vault: files}, searches)
		s := server.New()
		if err := app.Mount(s); err != nil {
			t.Fatal(err)
		}
		app.parts.interactive.StartRunNow(t.Context(), "harbor", testPath)
		synctest.Wait()
		closed := make(chan error, 1)
		go func() { closed <- s.Close() }()
		synctest.Wait()
		if len(closed) != 0 {
			t.Error("the plugin closed while the interactive search was running")
		}
		release()
		if err := <-closed; err != nil {
			t.Fatal(err)
		}
		app.Wait()
	})
}

func TestIndexChangesReportAReadFailure(t *testing.T) {
	app := newAppForTest(&testsupport.Window{}, &testVault{Vault: testsupport.NewVault()}, testsupport.NewSearches())
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := app.HandleEvent(ctx, "onFilesChanged:harbor"); !errors.Is(err, context.Canceled) {
		t.Errorf("HandleEvent = %v, want the canceled read", err)
	}
	app.Wait()
}

func TestCommandsAndResultsRequireTheShownVault(t *testing.T) {
	failure := errors.New("the window is closed")
	app := newAppForTest(&testsupport.Window{Err: failure}, &testVault{Vault: testsupport.NewVault()}, testsupport.NewSearches())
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
	app := newAppForTest(&testsupport.Window{Vault: domain.Vault{ID: "harbor"}}, &testVault{Vault: files}, searches)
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
		vault := &testVault{Vault: files, isUnlisted: true}
		app := newAppForTest(&testsupport.Window{Vault: domain.Vault{ID: "harbor"}}, vault, searches)
		failure := errors.New("the tab closed")
		count := 0
		ctx, cancel := context.WithCancel(t.Context())
		done := make(chan error, 1)
		go func() {
			done <- watchResults(ctx, app.parts, api.WatchResultsRequest{Path: testPath}, func(api.ResultsChange) error {
				count++
				if count > 1 {
					return failure
				}
				return nil
			})
		}()
		synctest.Wait()
		cancel()
		err := <-done
		app.Wait()
		if !errors.Is(err, failure) || count != 2 {
			t.Errorf("watch = %v after %d sends, want the second send to fail", err, count)
		}
		if !vault.hasListed {
			t.Error("opening the tab did not start a refresh of the vault")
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
