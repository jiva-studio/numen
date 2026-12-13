package editor_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"

	"connectrpc.com/connect"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/index"
	"github.com/jiva-studio/numen/libs/core/kernel/adapter/window/editor"
	"github.com/jiva-studio/numen/libs/core/kernel/container"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/naming"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/vault"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultconfig"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultreader"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaulttest"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
	"github.com/jiva-studio/numen/libs/core/kernel/port/vaultport"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/note"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
	"github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1/numenv1connect"
)

func openVault(t *testing.T, notes map[string]string) (questions, string) {
	t.Helper()
	opened := openVaultWithWindow(t, notes)
	return opened.client, opened.root
}

// openedWindow is a vault opened in a window: the client of its questions and of its window service, the
// directory of the vault and the installation that serves them.
type openedWindow struct {
	client       questions
	window       numenv1connect.WindowServiceClient
	root         string
	installation *editor.Installation
}

func openVaultWithWindow(t *testing.T, notes map[string]string) openedWindow {
	t.Helper()
	root := t.TempDir()
	for name, body := range notes {
		path := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := vaultconfig.Initialize(root, vaultconfig.DefaultServiceDir, testsupport.GetEpoch()); err != nil {
		t.Fatal(err)
	}

	settings := newTestInstallation(container.Config{
		Paths: container.Paths{
			IndexPath:    filepath.Join(t.TempDir(), "index.db"),
			RegistryPath: filepath.Join(t.TempDir(), "vaults.json"),
		},
	})
	settings.Resources.TextReaders = testsupport.Texts{Readers: vaultreader.Readers{}}
	ensure, err := settings.OpenEnsureRegistered(settings.Resources)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ensure.Execute(root, "watched", false); err != nil {
		t.Fatal(err)
	}

	installation, err := openRegisteredWindow(settings, t.Context(), "", os.Stderr)
	if err != nil {
		t.Fatal(err)
	}
	testsupport.CloseAfter(t, installation)

	rendered, itself := numenv1connect.NewWindowServiceHandler(editor.PagesOf(installation).Window)
	mux := http.NewServeMux()
	mountQuestionsServices(mux, installation)
	mux.Handle(rendered, itself)
	server := httptest.NewUnstartedServer(mux)
	server.EnableHTTP2 = true
	server.StartTLS()
	t.Cleanup(server.CloseClientConnections)
	t.Cleanup(server.Close)

	client := newQuestionsClient(server.Client(), server.URL)
	watching := numenv1connect.NewWindowServiceClient(server.Client(), server.URL)

	// The window opens on what the first scan stored; the watcher reports only
	// what happens after it.
	testsupport.WaitFor(t, func() bool {
		state, err := client.GetVaultState(t.Context(), connect.NewRequest(&v1.GetVaultStateRequest{}))
		if err != nil {
			t.Fatal(err)
		}
		if reason := state.Msg.GetScan().GetError(); reason != "" {
			t.Fatalf("the first scan failed: %s", reason)
		}
		return state.Msg.GetScan().GetIsReady()
	})
	return openedWindow{client: client, window: watching, root: root, installation: installation}
}

// TestAnEditReachesAListener covers the whole path: a file on disk, the
// watcher, the index, and the stream a window subscribes to.
func TestAnEditReachesAListener(t *testing.T) {
	client, root := openVault(t, map[string]string{
		"Note.md":  "---\ntitle: Note\n---\n\n# Note\n",
		"Other.md": "---\ntitle: Other\n---\n\n# Other\n",
	})

	changes := openChanges(t, client)

	// The first message reports that the stream is open and that nothing has
	// changed.
	if paths := changes.Msg().GetPaths(); len(paths) != 0 {
		t.Fatalf("the stream opened by reporting %v", paths)
	}

	reported := getReportedPaths(changes)

	if err := os.WriteFile(filepath.Join(root, "Note.md"),
		[]byte("---\ntitle: Renamed\n---\n\n# Renamed\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	select {
	case paths := <-reported:
		// The operating system may replay the creation of Other.md, written just before the watch began,
		// in the same batch.
		if !slices.Contains(paths, "Note.md") {
			t.Errorf("reported %v", paths)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the edit never reached the listener")
	}

	// And the index matches the disk by the time it is announced.
	displayed, err := client.ListRelatedNotes(t.Context(),
		connect.NewRequest(&v1.ListRelatedNotesRequest{Paths: []string{"Note.md"}}))
	if err != nil {
		t.Fatal(err)
	}
	if title := graphOf(t, displayed.Msg).GetFocus().GetTitle(); title != "Renamed" {
		t.Errorf("the index still says %q", title)
	}
}

// TestABookDroppedInReachesAListener. A client draws every file the vault
// holds, and a book is one of them.
func TestABookDroppedInReachesAListener(t *testing.T) {
	client, root := openVault(t, map[string]string{
		"library/Note.md": "---\ntitle: Note\n---\n\n# Note\n",
	})

	changes := openChanges(t, client)

	reported := getReportedPaths(changes)

	vaulttest.WriteBook(t, root, "library/A Book.epub")

	select {
	case paths := <-reported:
		if !slices.Contains(paths, "library/A Book.epub") {
			t.Errorf("reported %v", paths)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the book never reached the listener")
	}
}

// questions bundles the service clients a window uses to query the vault it
// shows, so a test calls each query by its own name.
type questions struct {
	numenv1connect.VaultServiceClient
	numenv1connect.WorkspaceServiceClient
	numenv1connect.FileServiceClient
	numenv1connect.NoteServiceClient
	numenv1connect.SearchServiceClient
}

func openChanges(t *testing.T, client numenv1connect.VaultServiceClient) *connect.ServerStreamForClient[v1.WatchVaultChangesResponse] {
	t.Helper()
	listening, hangUp := context.WithCancel(t.Context())
	changes, err := client.WatchVaultChanges(listening, connect.NewRequest(&v1.WatchVaultChangesRequest{}))
	if err != nil {
		hangUp()
		t.Fatal(err)
	}
	t.Cleanup(func() {
		testsupport.Close(t, changes)
		hangUp()
	})
	if !changes.Receive() {
		t.Fatalf("the stream never opened: %v", changes.Err())
	}
	return changes
}

func getReportedPaths(changes *connect.ServerStreamForClient[v1.WatchVaultChangesResponse]) <-chan []string {
	reported := make(chan []string, 1)
	go func() {
		for changes.Receive() {
			if paths := changes.Msg().GetPaths(); len(paths) > 0 {
				reported <- paths
				return
			}
		}
	}()
	return reported
}

func newQuestionsClient(client connect.HTTPClient, pos string) questions {
	return questions{
		VaultServiceClient:     numenv1connect.NewVaultServiceClient(client, pos),
		WorkspaceServiceClient: numenv1connect.NewWorkspaceServiceClient(client, pos),
		FileServiceClient:      numenv1connect.NewFileServiceClient(client, pos),
		NoteServiceClient:      numenv1connect.NewNoteServiceClient(client, pos),
		SearchServiceClient:    numenv1connect.NewSearchServiceClient(client, pos),
	}
}

func mountQuestionsServices(mux *http.ServeMux, installation *editor.Installation) {
	services := []string{
		numenv1connect.VaultServiceName, numenv1connect.WorkspaceServiceName, numenv1connect.FileServiceName,
		numenv1connect.NoteServiceName, numenv1connect.SearchServiceName,
	}
	pages := installation.NewHandler(http.NotFoundHandler(), services...)
	for _, name := range services {
		mux.Handle("/"+name+"/", pages)
	}
}

// going is one vault with everything a window has behind it, and a client
// talking to it the way the window does.
type going struct {
	client       questions
	configuring  numenv1connect.SettingsServiceClient
	canvas       numenv1connect.WindowServiceClient
	installation *editor.Installation
	write        *note.Write
	mux          *http.ServeMux
	root         string
	settings     string
	order        *order
	cfg          testInstallation
	index        *index.DB
	// closesServed receives once the window has served a stream of WatchWindowClose to its end.
	closesServed <-chan struct{}
}

// order is a record of the moments a test is asking about the sequence of.
type order struct {
	mu     sync.Mutex
	outMsg []string
}

func (o *order) record(what string) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.outMsg = append(o.outMsg, what)
}

func (o *order) getAll() []string {
	o.mu.Lock()
	defer o.mu.Unlock()
	return append([]string(nil), o.outMsg...)
}

func openWindow(t *testing.T, hold *held, notes map[string]string) *going {
	t.Helper()
	return opening(t, hold, notes, true)
}

func writeNamingSettings(t *testing.T, registry string, sync naming.FollowTitle) {
	t.Helper()
	body := fmt.Sprintf(`{"app":{"naming":{"syncTitleAndFilename":%v}}}`, bool(sync))
	if err := os.WriteFile(
		filepath.Join(filepath.Dir(registry), "numen.json"), []byte(body), 0o644,
	); err != nil {
		t.Fatal(err)
	}
}

func opening(t *testing.T, hold *held, notes map[string]string, sync naming.FollowTitle) *going {
	t.Helper()

	root := t.TempDir()
	for name, body := range notes {
		path := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := vaultconfig.Initialize(root, vaultconfig.DefaultServiceDir, testsupport.GetEpoch()); err != nil {
		t.Fatal(err)
	}

	cfg := newTestInstallation(container.Config{
		Paths: container.Paths{
			IndexPath:       filepath.Join(t.TempDir(), "index.db"),
			RegistryPath:    filepath.Join(t.TempDir(), "vaults.json"),
			PluginCachePath: filepath.Join(t.TempDir(), "plugins"),
		},
	})
	writeNamingSettings(t, cfg.RegistryPath, sync)
	ensure, err := cfg.OpenEnsureRegistered(cfg.Resources)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ensure.Execute(root, "quitting", false); err != nil {
		t.Fatal(err)
	}

	index := openWindowIndex(t, cfg)
	installation, err := openRegisteredWindow(cfg, t.Context(), "", os.Stderr)
	if err != nil {
		t.Fatal(err)
	}
	// Closing joins the passes still running and releases the index, and the
	// folder the index is in is taken away after this.
	testsupport.CloseAfter(t, installation)

	recorded := &order{}
	// What this watches is the order the writes and the closing land in, so
	// nothing is updated behind them.
	noIndex := func(context.Context, domain.Vault, []string) error { return nil }
	writers := newVaultWriters()
	writing := note.NewWrite(
		vaultreader.Readers{},
		recording{NoteWriters: writers, VaultLocks: writers, order: recorded, hold: hold},
		noIndex,
		testsupport.NewClock(),
		testsupport.NewEntropy(),
		editor.PagesOf(installation).Writes.AdmitWrite,
	)

	rendered, itself := numenv1connect.NewWindowServiceHandler(editor.PagesOf(installation).Window)
	mux := http.NewServeMux()
	mux.Handle("/"+numenv1connect.SettingsServiceName+"/", installation.NewHandler(http.NotFoundHandler(), numenv1connect.SettingsServiceName))
	mountQuestionsServices(mux, installation)
	mountNoteEdit(t, mux, installation, numenv1connect.NoteServiceWriteNoteProcedure, &writing, nil, nil)
	closesServed := make(chan struct{}, 64)
	mux.Handle(rendered, tellWindowClosesServed(itself, closesServed))
	server := httptest.NewUnstartedServer(mux)
	server.EnableHTTP2 = true
	server.StartTLS()
	t.Cleanup(server.CloseClientConnections)
	t.Cleanup(server.Close)

	return &going{
		client:       newQuestionsClient(server.Client(), server.URL),
		configuring:  numenv1connect.NewSettingsServiceClient(server.Client(), server.URL),
		canvas:       numenv1connect.NewWindowServiceClient(server.Client(), server.URL),
		installation: installation,
		root:         root,
		settings:     cfg.RegistryPath,
		order:        recorded,
		cfg:          cfg,
		index:        index,
		closesServed: closesServed,
		write:        &writing, mux: mux,
	}
}

func (f *going) read(t *testing.T) {
	t.Helper()

	testsupport.WaitFor(t, func() bool {
		if why := editor.SessionOf(t, f.installation).Runtime.GetError(); why != "" {
			t.Fatalf("the vault could not be read: %v", why)
		}
		return editor.SessionOf(t, f.installation).Runtime.IsReady()
	})
}

// held is a writer that blocks until a test releases it, which simulates a
// write in progress.
type held struct {
	begun chan struct{}
	until chan struct{}
	once  sync.Once
}

func newBlockedWriter() *held {
	return &held{begun: make(chan struct{}, 1), until: make(chan struct{})}
}

func (h *held) release() { h.once.Do(func() { close(h.until) }) }

// recording wraps the vault's writers, records the time of each write, and
// holds the write where a test requests it.
type recording struct {
	note.NoteWriters
	vaultport.VaultLocks
	order *order
	hold  *held
}

func (r recording) OpenNoteWriter(v domain.Vault) (vaultport.NoteWriter, error) {
	writer, err := r.NoteWriters.OpenNoteWriter(v)
	if err != nil {
		return nil, err
	}
	return records{NoteWriter: writer, order: r.order, hold: r.hold}, nil
}

type records struct {
	vaultport.NoteWriter
	order *order
	hold  *held
}

func (w records) Write(
	ctx context.Context, path string, content []byte, ref domain.FileStat,
) (vault.WriteResult, error) {
	if w.hold != nil {
		select {
		case w.hold.begun <- struct{}{}:
		default:
		}
		select {
		case <-w.hold.until:
		case <-ctx.Done():
			return vault.WriteResult{}, ctx.Err()
		}
	}
	contentVal, err := w.NoteWriter.Write(ctx, path, content, ref)
	w.order.record("wrote " + path)
	return contentVal, err
}

// tellWindowClosesServed passes the requests on to next and tells served once a stream of WatchWindowClose has been
// served to its end, when the window has done what it does with a page that went.
func tellWindowClosesServed(next http.Handler, served chan<- struct{}) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		next.ServeHTTP(w, r)
		if r.URL.Path == numenv1connect.WindowServiceWatchWindowCloseProcedure {
			select {
			case served <- struct{}{}:
			default:
			}
		}
	})
}
