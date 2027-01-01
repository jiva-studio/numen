package recognition

import (
	"context"
	"errors"
	"fmt"
	"sync"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/engines-ocr/backend/domain/settings"
)

// The states a start reports.
const (
	StateStarted = "started"
	StateRunning = "running"
	StateDone    = "done"
)

var (
	errNoVault  = errors.New("the call names no vault")
	errNotFound = errors.New("the file is not found")
)

// Outcome is what a call to Create did for a file.
type Outcome struct {
	TaskID  string
	Path    string
	State   string
	Version string
}

// Launcher starts recognitions that run until they end or Close.
type Launcher struct {
	recognitions recognitions
	pluginID     string
	notifyRunEnd func(ctx context.Context, vault domain.VaultID, path string)

	wg sync.WaitGroup

	mu       sync.Mutex
	isClosed bool
	running  map[string]context.CancelFunc
}

// recognitions runs the recognition of a file and answers what is known of it: whether the file exists,
// whether a run holds it and whether a recognition of it is live.
type recognitions interface {
	Start(ctx context.Context, req Request) (<-chan struct{}, bool, error)
	IsRunning(ctx context.Context, vault domain.VaultID, filePath string) (bool, error)
	GetVaultID(ctx context.Context, vault domain.VaultID) (domain.VaultID, error)
	StatFile(ctx context.Context, vault domain.VaultID, filePath string) (domain.FileStat, error)
	FindLiveDerivedVersion(ctx context.Context, vault domain.VaultID, filePath, pluginID string) (domain.TextVersion, bool, error)
}

// NewLauncher returns a launcher of the recognitions. pluginID names the plugin whose text versions count as
// the recognition of a file. notifyRunEnd is called in the goroutine of each run after another run can claim the
// file, and Close waits for it.
func NewLauncher(
	runs recognitions, pluginID string, notifyRunEnd func(ctx context.Context, vault domain.VaultID, path string),
) *Launcher {
	return &Launcher{
		recognitions: runs,
		pluginID:     pluginID,
		notifyRunEnd: notifyRunEnd,
		wg:           sync.WaitGroup{},
		mu:           sync.Mutex{},
		isClosed:     false,
		running:      map[string]context.CancelFunc{},
	}
}

// Close cancels the recognitions the launcher started and waits for them to end.
func (l *Launcher) Close() {
	l.mu.Lock()
	l.isClosed = true
	for _, cancel := range l.running {
		cancel()
	}
	l.mu.Unlock()
	l.wg.Wait()
}

// Create starts the recognition of a file of the vault that a person or an agent asked for, unless one
// runs or the file is recognized.
func (l *Launcher) Create(ctx context.Context, vault domain.VaultID, path string) (Outcome, error) {
	return l.create(ctx, Request{Vault: vault, Path: path, IsUserStarted: true, Mode: settings.ModeAlways})
}

// CreateInBackground starts the recognition of a file of the vault as Create does, as work the plugin
// started on its own, which waits behind the work people asked for.
func (l *Launcher) CreateInBackground(ctx context.Context, vault domain.VaultID, path string, mode settings.RecognizeMode) (Outcome, error) {
	return l.create(ctx, Request{Vault: vault, Path: path, IsUserStarted: false, Mode: mode})
}

func (l *Launcher) create(ctx context.Context, req Request) (Outcome, error) {
	vault, path := req.Vault, req.Path
	if vault == "" {
		return Outcome{}, errNoVault
	}
	if path == "" {
		return Outcome{}, errors.New("path required")
	}
	if _, err := l.recognitions.StatFile(ctx, vault, path); err != nil {
		if errors.Is(err, host.ErrNotExist) {
			return Outcome{}, fmt.Errorf("%s: %w", path, errNotFound)
		}
		return Outcome{}, fmt.Errorf("find %s: %w", path, err)
	}
	out := Outcome{TaskID: GetTaskID(vault, path), Path: path, State: StateRunning, Version: ""}
	isRunning, err := l.recognitions.IsRunning(ctx, vault, path)
	if err != nil {
		return Outcome{}, err
	}
	if isRunning {
		return out, nil
	}
	version, isFound, err := l.recognitions.FindLiveDerivedVersion(ctx, vault, path, l.pluginID)
	if err != nil {
		return Outcome{}, err
	}
	if isFound {
		out.State, out.Version = StateDone, string(version.GetID())
		return out, nil
	}
	out.State, err = l.start(ctx, req)
	if err != nil {
		return Outcome{}, err
	}
	return out, nil
}

// IsRunning reports whether a recognition of the file of the vault runs.
func (l *Launcher) IsRunning(ctx context.Context, vault domain.VaultID, path string) (bool, error) {
	return l.recognitions.IsRunning(ctx, vault, path)
}

// Cancel stops the recognition of the file of the vault if one runs.
func (l *Launcher) Cancel(vault domain.VaultID, path string) {
	key := getRunKey(vault, path)
	l.mu.Lock()
	cancel := l.running[key]
	l.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

// GetShownVaultID asks the host which vault its window has open.
func (l *Launcher) GetShownVaultID(ctx context.Context) (domain.VaultID, error) {
	return l.recognitions.GetVaultID(ctx, "")
}

// StartFile starts the recognition of a file of the shown vault and fails when one already runs.
func (l *Launcher) StartFile(ctx context.Context, path string) error {
	vault, err := l.recognitions.GetVaultID(ctx, "")
	if err != nil {
		return err
	}
	if _, err := l.recognitions.StatFile(ctx, vault, path); err != nil {
		return err
	}
	state, err := l.start(ctx, Request{Vault: vault, Path: path, IsUserStarted: true, Mode: settings.ModeAlways})
	if err != nil {
		return err
	}
	if state == StateRunning {
		return fmt.Errorf("%s: %w", path, ErrAlreadyRecognizing)
	}
	return nil
}

func (l *Launcher) start(ctx context.Context, req Request) (string, error) {
	vault, path := req.Vault, req.Path
	key := string(vault) + "\x00" + path
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.isClosed {
		return "", errors.New("the plugin is stopping")
	}
	runCtx, cancel := context.WithCancel(context.WithoutCancel(ctx))
	runEnd, isStarted, err := l.recognitions.Start(runCtx, req)
	if err != nil || !isStarted {
		cancel()
		if err != nil {
			return "", err
		}
		return StateRunning, nil
	}
	l.running[key] = cancel
	l.wg.Go(func() {
		<-runEnd
		cancel()
		l.clearRunning(key)
		l.notifyRunEnd(context.WithoutCancel(ctx), vault, path)
	})
	return StateStarted, nil
}

func (l *Launcher) clearRunning(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.running, key)
}
