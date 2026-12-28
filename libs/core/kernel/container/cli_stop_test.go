package container_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"connectrpc.com/connect"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/cli"
	"github.com/jiva-studio/numen/libs/core/kernel/container"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport/pluginhost"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
	"github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1/numenv1connect"
)

var errNoteNotIndexed = errors.New("the index does not hold the note")

// indexReader is a plugin that reads a note from the index of the vault on each event it is delivered.
type indexReader struct {
	numenv1connect.UnimplementedPluginEventServiceHandler
	host  *pluginhost.Host
	mu    sync.Mutex
	token string
	reads []error
	// readSignal is filled after a read is recorded.
	readSignal chan struct{}
}

func (p *indexReader) setToken(token string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.token = token
}

func (p *indexReader) DeliverEvent(
	ctx context.Context, _ *connect.Request[v1.DeliverEventRequest],
) (*connect.Response[v1.DeliverEventResponse], error) {
	err := p.readNote(ctx)
	p.mu.Lock()
	defer p.mu.Unlock()
	p.reads = append(p.reads, err)
	select {
	case p.readSignal <- struct{}{}:
	default:
	}
	return connect.NewResponse(&v1.DeliverEventResponse{}), nil
}

func (p *indexReader) readNote(ctx context.Context) error {
	port, err := p.host.Supervision.Services.OpenHostEndpoint(ctx)
	if err != nil {
		return err
	}
	p.mu.Lock()
	token := p.token
	p.mu.Unlock()
	request := connect.NewRequest(&v1.ListNoteRefsRequest{Paths: []string{"apple.md"}})
	request.Header().Set("Authorization", "Bearer "+token)
	client := numenv1connect.NewHostNoteServiceClient(http.DefaultClient, fmt.Sprintf("http://127.0.0.1:%d", port))
	answer, err := client.ListNoteRefs(ctx, request)
	if err != nil {
		return err
	}
	if len(answer.Msg.GetNotes()) != 1 {
		return fmt.Errorf("%w: %v", errNoteNotIndexed, answer.Msg)
	}
	return nil
}

func (p *indexReader) takeReads() []error {
	p.mu.Lock()
	defer p.mu.Unlock()
	reads := p.reads
	p.reads = nil
	return reads
}

// cliOrchard is a vault of nine notes registered in an installation whose one plugin reads the index on each event.
type cliOrchard struct {
	cfg    container.TestInstallation
	host   *pluginhost.Host
	plugin *indexReader
	vault  domain.Vault
}

func openCLIOrchard(t *testing.T) cliOrchard {
	t.Helper()
	plugin := &indexReader{readSignal: make(chan struct{}, 1)}
	pluginDir, port := serveOutlinePlugin(t, plugin)
	plugin.host = openOutlineHost(t, pluginDir, port, &applicationLog{}, plugin.setToken)
	return registerCLIOrchard(t, plugin)
}

func registerCLIOrchard(t *testing.T, plugin *indexReader) cliOrchard {
	t.Helper()
	// The path of a socket is limited to about 100 bytes, which a test folder can pass, so it is relative.
	t.Chdir(t.TempDir())
	cfg := container.NewTestInstallation(container.Config{
		Paths: container.Paths{
			IndexPath:    filepath.Join(t.TempDir(), "index.db"),
			RegistryPath: filepath.Join(t.TempDir(), "vaults.json"),
			SocketPath:   "serve.sock",
		},
	}, container.AdaptTestPlugins(plugin.host.Management, plugin.host.Supervision))
	ensure, err := cfg.OpenEnsureRegistered(cfg.Resources)
	if err != nil {
		t.Fatal(err)
	}
	v, err := ensure.Execute(writeNineNotes(t), "orchard", false)
	if err != nil {
		t.Fatal(err)
	}
	return cliOrchard{cfg: cfg, host: plugin.host, plugin: plugin, vault: v}
}

func (o cliOrchard) run(ctx context.Context, out io.Writer, args ...string) error {
	return cli.Run(ctx, out, io.Discard, args, func(cli.Locations) cli.Session {
		return container.OpenCLI(o.cfg.Config, o.cfg.Execution, o.cfg.Preferences, o.cfg.Endpoints, o.cfg.Resources, cli.Chat{})
	})
}

func (o cliOrchard) emitFilesChanged() {
	o.host.Management.Events.EmitFilesChanged(string(o.vault.ID), []domain.FileType{{Content: "text/markdown"}})
}

func (o cliOrchard) requireReads(t *testing.T) {
	t.Helper()
	reads := o.plugin.takeReads()
	if len(reads) == 0 {
		t.Fatal("the command ended before the plugin was delivered its last event")
	}
	if err := errors.Join(reads...); err != nil {
		t.Errorf("the plugin could not read the index on its last event: %v", err)
	}
}

func TestServeDeliversTheLastEventsToThePluginsWhileTheIndexIsOpen(t *testing.T) {
	o := openCLIOrchard(t)
	ctx, stop := context.WithCancel(t.Context())
	defer stop()
	done := make(chan error, 1)
	go func() { done <- o.run(ctx, io.Discard, "serve", "orchard") }()
	select {
	case <-o.plugin.readSignal:
	case err := <-done:
		t.Fatalf("serve ended before the first indexing reached the plugin: %v", err)
	}
	o.plugin.takeReads()

	o.emitFilesChanged()
	stop()

	if err := <-done; err != nil {
		t.Fatalf("serve: %v", err)
	}
	o.requireReads(t)
}

func TestACommandSucceedsAndReportsAPluginThatCannotStartOnItsLastEvent(t *testing.T) {
	pluginDir, _ := serveOutlinePlugin(t, &indexReader{})
	host := pluginhost.New(t, testsupport.GetMachine(), "desktop.notes", pluginDir)
	var reported []error
	host.Supervision.Failures.SetErrorHandler(func(err error) { reported = append(reported, err) })
	o := registerCLIOrchard(t, &indexReader{host: host})

	if err := o.run(t.Context(), &lineHook{text: "index now holds", run: o.emitFilesChanged}, "scan", "orchard"); err != nil {
		t.Errorf("scan: %v, want nil: every plugin stopped", err)
	}
	if len(reported) != 1 || !strings.Contains(reported[0].Error(), "activate plugin "+outlinePluginID) {
		t.Errorf("reported %v, want the failed start of the plugin once", reported)
	}
}

// stuckPipe is the input of a plugin process that cannot be closed.
type stuckPipe struct{ err error }

func (p stuckPipe) Close() error { return p.err }

func TestACommandFailsWhereAPluginDoesNotStop(t *testing.T) {
	o := openCLIOrchard(t)
	stuck := errors.New("the pipe of the plugin did not close")
	o.host.Supervision.Processes.HoldStdin("md.test.stuck", 1, stuckPipe{err: stuck})

	if err := o.run(t.Context(), io.Discard, "scan", "orchard"); !errors.Is(err, stuck) {
		t.Errorf("scan: %v, want %v", err, stuck)
	}
}

// lineHook runs a function once, when the command prints a line that holds the text.
type lineHook struct {
	text string
	run  func()
	once sync.Once
}

func (h *lineHook) Write(p []byte) (int, error) {
	if strings.Contains(string(p), h.text) {
		h.once.Do(h.run)
	}
	return len(p), nil
}

func TestScanDeliversTheLastEventsToThePluginsWhileTheIndexIsOpen(t *testing.T) {
	o := openCLIOrchard(t)

	if err := o.run(t.Context(), &lineHook{text: "index now holds", run: o.emitFilesChanged}, "scan", "orchard"); err != nil {
		t.Fatalf("scan: %v", err)
	}
	o.requireReads(t)
}
