package editor

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"connectrpc.com/connect"

	windowvault "github.com/jiva-studio/numen/libs/core/kernel/adapter/window/vault"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapterlib/wire/windowlifecycle"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapterlib/wire/wiretest"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/run"
	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
	"github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1/numenv1connect"
)

// TestAStreamWhoseClientWentAwayEnds. The window roots every request at the
// process, so a handler is not notified when its page disconnects: the editor
// reloads on a vault swap and leaves one stream of each kind behind. A failed
// write is the only disconnect signal, so each stream writes.
func TestAStreamWhoseClientWentAwayEnds(t *testing.T) {
	t.Parallel()
	streams := map[string]func(context.Context, connect.HTTPClient, string) error{
		"changes": func(ctx context.Context, http connect.HTTPClient, pos string) error {
			_, err := numenv1connect.NewVaultServiceClient(http, pos).
				WatchVaultChanges(ctx, connect.NewRequest(&v1.WatchVaultChangesRequest{}))
			return err
		},
		"editing": func(ctx context.Context, http connect.HTTPClient, offset string) error {
			_, err := numenv1connect.NewNoteServiceClient(http, offset).
				WatchEdits(ctx, connect.NewRequest(&v1.WatchEditsRequest{}))
			return err
		},
		"focus": func(ctx context.Context, http connect.HTTPClient, index string) error {
			_, err := numenv1connect.NewWorkspaceServiceClient(http, index).
				WatchFocus(ctx, connect.NewRequest(&v1.WatchFocusRequest{}))
			return err
		},
		"tab links": func(ctx context.Context, http connect.HTTPClient, linksPath string) error {
			_, err := numenv1connect.NewWorkspaceServiceClient(http, linksPath).
				WatchTabLinks(ctx, connect.NewRequest(&v1.WatchTabLinksRequest{WindowId: "window-a"}))
			return err
		},
		"quitting": func(ctx context.Context, http connect.HTTPClient, targetPath string) error {
			_, err := numenv1connect.NewWindowServiceClient(http, targetPath).
				WatchWindowClose(ctx, connect.NewRequest(&v1.WatchWindowCloseRequest{WindowId: windowlifecycle.Editor}))
			return err
		},
		"tasks": func(ctx context.Context, http connect.HTTPClient, targetOffset string) error {
			_, err := numenv1connect.NewWindowServiceClient(http, targetOffset).
				WatchTasks(ctx, connect.NewRequest(&v1.WatchTasksRequest{WindowId: windowlifecycle.Editor}))
			return err
		},
	}

	for name, open := range streams {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			state := newTestWindow(run.NewTasks(), nil, nil)
			services := createServices(state)

			entered, returned := make(chan struct{}, 1), make(chan struct{}, 1)
			mux := http.NewServeMux()
			vault, vaults := numenv1connect.NewVaultServiceHandler(windowvault.NewHandler(state, state.Notices))
			mux.Handle(vault, wiretest.NewRootedHandler(vaults, entered, returned))
			standing, workspace := numenv1connect.NewWorkspaceServiceHandler(newWorkspace(t, state))
			mux.Handle(standing, wiretest.NewRootedHandler(workspace, entered, returned))
			filed, notes := numenv1connect.NewNoteServiceHandler(services.Note)
			mux.Handle(filed, wiretest.NewRootedHandler(notes, entered, returned))
			rendered, itself := numenv1connect.NewWindowServiceHandler(state.Window)
			mux.Handle(rendered, wiretest.NewRootedHandler(itself, entered, returned))
			server := httptest.NewServer(mux)
			t.Cleanup(server.Close)

			if err := open(t.Context(), server.Client(), server.URL); err != nil {
				t.Fatal(err)
			}

			select {
			case <-entered:
			case <-time.After(testsupport.Patience):
				t.Fatal("the stream never reached the handler")
			}

			// The page is gone: the editor reloaded, and nothing canceled the
			// context the handler holds.
			server.CloseClientConnections()

			select {
			case <-returned:
			case <-time.After(testsupport.Patience):
				t.Fatal("the client went away and the stream is still standing")
			}
		})
	}
}
