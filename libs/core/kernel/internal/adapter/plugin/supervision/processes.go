package supervision

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"runtime"
	"strings"
	"sync"
	"time"

	domainlogs "github.com/jiva-studio/numen/libs/core/kernel/domain/logs"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/lifecycle"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/process"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/security"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/storage"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/transport"
	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
)

// Launcher is a function that spawns a plugin process and provides its stdout stream.
type Launcher func(ctx context.Context, p manifest.DiscoveredPlugin, port int, token string) (*os.Process, io.ReadCloser, error)

// BuiltIn is what serves the backend of a plugin linked into the binary, from the variables a launched
// process of it is given.
type BuiltIn struct {
	Serve func(vars map[string]string) (http.Handler, error)
}

// Launch is what a start of a plugin needs to know of it, the first lease on it and the signal of the start, as
// SetActivating returned it.
type Launch struct {
	Plugin       manifest.DiscoveredPlugin
	BuiltIn      *BuiltIn
	Requirements []manifest.DependencyRequirement
	VaultPath    string
	Lease        lifecycle.Lease
	Start        <-chan struct{}
}

type stdinKey struct {
	pluginID string
	pid      int
}

// Clock is the time source of the processes: the time now and a signal after a delay.
type Clock interface {
	Now() time.Time
	StartTimer(d time.Duration) <-chan time.Time
}

// processTable is what a start of a process reads and writes of the supervisors.
type processTable interface {
	Clients() *transport.Clients
	RegisterStart(pluginID, token string, sup *lifecycle.Supervisor, start <-chan struct{}) (end func())
	AttachProcess(ctx context.Context, attach ProcessAttachment) error
	AttachInProcess(pluginID string, sup *lifecycle.Supervisor, start <-chan struct{}, endpoint transport.Endpoint, lease lifecycle.Lease, now time.Time) error
}

// launchServices is what a start of a process reads of the services the host gives the plugins.
type launchServices interface {
	GetDependencies() Dependencies
	GetRunMode() string
	GetStore() string
	OpenHostEndpoint(ctx context.Context) (int, error)
}

// Processes starts the process of a plugin, or the handler of a built-in one, and holds the pipes it
// opened for the process until the process exits.
type Processes struct {
	Output OutputLog

	sups     processTable
	clock    Clock
	report   func(error)
	services launchServices
	storage  *storage.Storage
	starter  *process.Starter
	getNice  func() int

	mu       sync.RWMutex
	launcher Launcher
	limits   process.Limits
	policy   lifecycle.ActivationPolicy

	stdinsMu sync.Mutex
	stdins   map[stdinKey]io.Closer
}

// NewProcesses returns the starter of the processes the supervisors track.
func NewProcesses(sups processTable, clock Clock, report func(error), services launchServices, files *storage.Storage, getNice func() int) *Processes {
	return &Processes{
		sups: sups, clock: clock, report: report, services: services, storage: files,
		starter: process.NewStarter(), getNice: getNice,
		limits: process.DefaultLimits(), policy: lifecycle.DefaultActivationPolicy(),
		stdins: make(map[stdinKey]io.Closer),
	}
}

// SetProcessLimits sets execution limits for launched plugin processes.
func (p *Processes) SetProcessLimits(limits process.Limits) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.limits = limits
}

// GetProcessLimits returns the execution limits for launched plugin processes.
func (p *Processes) GetProcessLimits() process.Limits {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.limits
}

// SetLauncher overrides the process launcher for testing.
func (p *Processes) SetLauncher(l Launcher) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.launcher = l
}

func (p *Processes) getLauncher() Launcher {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.launcher
}

// Start starts the plugin, in a process of its own or, for a built-in plugin, in this one, and
// returns its endpoint. The token the plugin is given names it to the host from before the launch, and no longer once
// the start has failed.
func (p *Processes) Start(ctx context.Context, launch Launch, sup *lifecycle.Supervisor) (transport.Endpoint, error) {
	start := p.startBuiltIn
	if p.getLauncher() != nil || launch.BuiltIn == nil {
		start = p.startPluginProcess
	}
	began := p.clock.Now()
	token, err := transport.GenerateAuthToken()
	if err != nil {
		return CreateNoEndpoint(), fmt.Errorf("generate token: %w", err)
	}
	if token == "" {
		return CreateNoEndpoint(), errors.New("empty auth token")
	}
	defer p.sups.RegisterStart(launch.Plugin.Manifest.ID, token, sup, launch.Start)()
	endpoint, err := start(ctx, launch, sup, token)
	if err == nil {
		RecordPluginStart(p.Output.Record, launch.Plugin.Manifest.ID, launch.Lease.Holder, p.clock.Now().Sub(began))
	}
	return endpoint, err
}

func (p *Processes) cleanupAbortedProcess(group *lifecycle.Group, stdout io.Closer, pluginID string) {
	if err := group.Kill(); err != nil {
		p.report(fmt.Errorf("kill plugin %s: %w", pluginID, err))
	}
	if _, err := group.Wait(); err != nil && !errors.Is(err, os.ErrProcessDone) {
		p.report(fmt.Errorf("wait for plugin %s: %w", pluginID, err))
	}
	closeResource(p.report, "stdout of plugin "+pluginID, stdout)
	p.CloseStdin(pluginID, group.GetProcess().Pid)
}

func killProcess(report func(error), proc *os.Process, pluginID string) {
	if err := process.KillGroup(proc); err != nil {
		report(fmt.Errorf("kill plugin %s: %w", pluginID, err))
	}
	if _, err := proc.Wait(); err != nil && !errors.Is(err, os.ErrProcessDone) {
		report(fmt.Errorf("wait for plugin %s: %w", pluginID, err))
	}
}

func closeResource(report func(error), name string, c io.Closer) {
	if err := c.Close(); err != nil && !errors.Is(err, os.ErrClosed) {
		report(fmt.Errorf("close %s: %w", name, err))
	}
}

// HoldStdin keeps the pipe to the stdin of the process until the process exits, which keeps the
// process from reading end of input.
func (p *Processes) HoldStdin(pluginID string, pid int, stdin io.Closer) {
	p.stdinsMu.Lock()
	defer p.stdinsMu.Unlock()
	if p.stdins == nil {
		p.stdins = make(map[stdinKey]io.Closer)
	}
	p.stdins[stdinKey{pluginID: pluginID, pid: pid}] = stdin
}

// CountStdins returns the number of pipes held.
func (p *Processes) CountStdins() int {
	p.stdinsMu.Lock()
	defer p.stdinsMu.Unlock()
	return len(p.stdins)
}

// CloseStdin closes the pipe held for the process and forgets it.
func (p *Processes) CloseStdin(pluginID string, pid int) {
	key := stdinKey{pluginID: pluginID, pid: pid}
	p.stdinsMu.Lock()
	c, ok := p.stdins[key]
	delete(p.stdins, key)
	p.stdinsMu.Unlock()
	if ok {
		closeResource(p.report, "stdin of plugin "+pluginID, c)
	}
}

// CloseAllStdins closes every pipe held and returns the failures.
func (p *Processes) CloseAllStdins() error {
	p.stdinsMu.Lock()
	stdins := p.stdins
	p.stdins = nil
	p.stdinsMu.Unlock()
	var failed []error
	for key, c := range stdins {
		if err := c.Close(); err != nil && !errors.Is(err, os.ErrClosed) {
			failed = append(failed, fmt.Errorf("close stdin of plugin %s: %w", key.pluginID, err))
		}
	}
	return errors.Join(failed...)
}

// SetActivationPolicy sets the deadline of the start of a plugin.
func (p *Processes) SetActivationPolicy(policy lifecycle.ActivationPolicy) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.policy = policy
}

// GetActivationTimeout returns the deadline of the start of a plugin; zero sets none.
func (p *Processes) GetActivationTimeout() time.Duration {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.policy.Timeout
}

func (p *Processes) waitForReady(ctx context.Context, stdout *bufio.Reader) (transport.Handshake, error) {
	if timeout := p.GetActivationTimeout(); timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, timeout)
		defer cancel()
	}
	return transport.WaitForHandshake(ctx, stdout)
}

func (p *Processes) startPluginProcess(ctx context.Context, launch Launch, sup *lifecycle.Supervisor, token string) (transport.Endpoint, error) {
	plug := launch.Plugin
	launcher := p.getLauncher()
	var tail *stderrTail
	if launcher == nil {
		tail = newStderrTail(stderrTailLines, p.clock.StartTimer)
		launcher = func(ctx context.Context, _ manifest.DiscoveredPlugin, port int, token string) (*os.Process, io.ReadCloser, error) {
			return p.launchDefault(ctx, launch, port, token, tail)
		}
	}

	proc, stdout, err := launcher(ctx, plug, 0, token)
	if err != nil {
		return CreateNoEndpoint(), fmt.Errorf("launch plugin %s: %w", plug.Manifest.ID, err)
	}
	group, err := lifecycle.NewGroup(proc)
	if err != nil {
		p.cleanupAbortedProcess(group, stdout, plug.Manifest.ID)
		return CreateNoEndpoint(), fmt.Errorf("create the process group of plugin %s: %w", plug.Manifest.ID, err)
	}

	output := bufio.NewReaderSize(stdout, maxOutputLineBytes)
	handshake, err := p.waitForReady(ctx, output)
	if err == nil {
		err = checkReportedListeners(plug.Manifest, handshake.Listeners)
	}
	if err != nil {
		p.cleanupAbortedProcess(group, stdout, plug.Manifest.ID)
		return CreateNoEndpoint(), addStderrLines(fmt.Errorf("handshake plugin %s: %w", plug.Manifest.ID, err), tail.getLines(stderrDrainWait))
	}

	go func() {
		forwardOutput(output, p.Output.get(), plug.Manifest.ID, domainlogs.LevelInfo, nil)
		closeResource(p.report, "stdout of plugin "+plug.Manifest.ID, stdout)
	}()

	endpoint := transport.Endpoint{Host: "127.0.0.1", Port: handshake.Port, Token: token}
	p.sups.Clients().Add(token, transport.NewNetworkTransport())
	if err := transport.CheckPluginProtocol(ctx, p.sups.Clients().Get(endpoint), plug.Manifest, endpoint); err != nil {
		p.sups.Clients().Remove(token)
		p.cleanupAbortedProcess(group, stdout, plug.Manifest.ID)
		return CreateNoEndpoint(), addStderrLines(err, tail.getLines(stderrDrainWait))
	}

	err = p.sups.AttachProcess(ctx, ProcessAttachment{
		PluginID: plug.Manifest.ID, Supervisor: sup, Start: launch.Start, Group: group, Endpoint: endpoint,
		Listeners: handshake.Listeners, Now: p.clock.Now(),
		HandleExit: func(exit lifecycle.Exit) {
			p.CloseStdin(plug.Manifest.ID, proc.Pid)
			if !exit.IsRequested {
				RecordPluginExit(p.Output.Record, plug.Manifest.ID, exit.State)
			}
		},
		Lease: launch.Lease,
	})
	if err != nil {
		p.sups.Clients().Remove(token)
		p.cleanupAbortedProcess(group, stdout, plug.Manifest.ID)
		return CreateNoEndpoint(), addStderrLines(err, tail.getLines(stderrDrainWait))
	}
	return endpoint, nil
}

func resolvePluginBinary(plug manifest.DiscoveredPlugin) (string, error) {
	if plug.Manifest.Backend.Entrypoint == "" {
		return "", security.ErrEmptyEntrypoint
	}

	entrypoint := plug.Manifest.Backend.Entrypoint
	if runtime.GOOS == "windows" && !strings.HasSuffix(strings.ToLower(entrypoint), ".exe") {
		entrypoint += ".exe"
	}

	binPath, err := security.ValidateExecutablePath(plug.Dir, entrypoint)
	if err != nil {
		return "", fmt.Errorf("validate plugin binary: %w", err)
	}
	return binPath, nil
}

func (p *Processes) launchDefault(ctx context.Context, launch Launch, port int, token string, tail *stderrTail) (*os.Process, io.ReadCloser, error) {
	plug := launch.Plugin
	binPath, err := resolvePluginBinary(plug)
	if err != nil {
		return nil, nil, err
	}

	workDir, err := process.ValidateWorkingDirectory(plug.Dir, plug.Dir, launch.VaultPath)
	if err != nil {
		return nil, nil, fmt.Errorf("validate plugin working directory: %w", err)
	}

	cmd := process.NewCommand(context.WithoutCancel(ctx), binPath, port)
	cmd.Dir = workDir

	pluginVars, err := p.GetLaunchVars(ctx, plug.Manifest.ID, launch.Requirements, launch.VaultPath, port, token)
	if err != nil {
		return nil, nil, err
	}
	cmd.Env = process.SanitizeEnvironment(os.Environ(), pluginVars, plug.Manifest.Dependencies.GetEnvironment())

	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, nil, fmt.Errorf("pipe stdin: %w", err)
	}

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, nil, errors.Join(fmt.Errorf("pipe stdout: %w", err), stdin.Close())
	}

	stderr, err := cmd.StderrPipe()
	if err != nil {
		return nil, nil, errors.Join(fmt.Errorf("pipe stderr: %w", err), stdin.Close(), stdout.Close())
	}

	if err := process.HideInheritedFiles(); err != nil {
		return nil, nil, errors.Join(fmt.Errorf("hide inherited files: %w", err), stdin.Close(), stdout.Close(), stderr.Close())
	}
	// A failed Start has closed both pipes already.
	if err := p.starter.Start(cmd); err != nil {
		return nil, nil, fmt.Errorf("start %s: %w", binPath, err)
	}

	if err := process.SetNice(cmd.Process.Pid, p.getNice()); err != nil && !errors.Is(err, process.ErrNiceDenied) {
		p.report(fmt.Errorf("set priority of %s: %w", plug.Manifest.ID, err))
	}
	if err := process.ApplyLimits(cmd.Process.Pid, p.GetProcessLimits()); err != nil {
		killProcess(p.report, cmd.Process, plug.Manifest.ID)
		return nil, nil, errors.Join(fmt.Errorf("apply process limits: %w", err), stdin.Close(), stdout.Close())
	}

	go forwardOutput(stderr, p.Output.get(), plug.Manifest.ID, domainlogs.LevelWarning, tail)
	p.HoldStdin(plug.Manifest.ID, cmd.Process.Pid, stdin)
	return cmd.Process, stdout, nil
}

func checkReportedListeners(m manifest.Manifest, reported map[string]int) error {
	for _, declared := range m.Contributes.Listeners {
		if _, ok := reported[declared.Name]; !ok {
			return fmt.Errorf("listener %s: %w", declared.Name, ErrListenerNotReported)
		}
	}
	return nil
}

// ErrListenerNotReported marks a ready line that does not report a listener the plugin declares.
var ErrListenerNotReported = errors.New("the ready line does not report the listener")
