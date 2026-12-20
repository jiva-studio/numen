package updates

import (
	"context"
	"errors"
	"strings"
	"sync"

	"github.com/jiva-studio/numen/plugins/tools-updater/backend/domain/release"
)

// ErrNotConfigured is a check before the host supplied the settings.
var ErrNotConfigured = errors.New("the plugin is not configured")

// ErrUnknownVersion is a running build that names no version or a negative build.
var ErrUnknownVersion = errors.New("the running version is unknown")

// PlatformError is a running build on a platform the plugin does not know.
type PlatformError struct {
	Platform string
}

func (e *PlatformError) Error() string { return "unknown platform " + e.Platform }

// State is what the last check found.
type State string

// The states of the last check.
const (
	StateUnchecked   State = "unchecked"
	StateCurrent     State = "current"
	StateAvailable   State = "available"
	StateUnreachable State = "unreachable"
	StateManaged     State = "managed"
)

// App is the running build.
type App struct {
	Version  string
	Build    int64
	Platform string
}

// Status is the result of the last check. Update is set in the available state.
type Status struct {
	State  State
	Update *release.Update
}

// Caller is the running build as it names itself to the endpoint: its version, its system and machine, and the
// channel whose feed it asks.
type Caller struct {
	Version  string
	Platform string
	Arch     string
	Channel  string
}

// Fetcher requests the release manifest from an endpoint on behalf of the running build.
type Fetcher interface {
	Fetch(ctx context.Context, endpoint string, caller Caller) (release.Manifest, error)
}

// Installation is how the running build was installed: the store that updates it, empty for none, the
// architecture it was built for, and the Linux package it runs from, empty for none.
type Installation struct {
	Store   string
	Arch    string
	Package string
}

// Checker holds the endpoint the host configured and the result of the last check. A store install is
// updated by its store, so its checks request nothing.
type Checker struct {
	fetcher      Fetcher
	installation Installation

	mu           sync.Mutex
	isConfigured bool
	selection    selection
	status       Status
}

// NewChecker returns a Checker that requests manifests with fetcher for the application installation
// describes.
func NewChecker(fetcher Fetcher, installation Installation) *Checker {
	return &Checker{
		fetcher: fetcher, installation: installation, mu: sync.Mutex{}, isConfigured: false, selection: selection{channel: "", endpoint: ""},
		status: Status{State: StateUnchecked, Update: nil},
	}
}

// Configure takes the channel and the address the settings name. A change of either discards the last
// result. The feed is chosen at each check, because an unset channel follows the running build.
func (c *Checker) Configure(values map[string]string) {
	chosen := newSelection(values)
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.isConfigured && c.selection == chosen {
		return
	}
	c.isConfigured = true
	c.selection = chosen
	c.status = Status{State: StateUnchecked, Update: nil}
}

// GetStatus returns the result of the last check without a request to the endpoint.
func (c *Checker) GetStatus() Status {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.status
}

// Check requests the manifest of the configured endpoint and compares it with the running build. An
// endpoint that does not answer with a manifest, or an empty one, leaves the state unreachable.
func (c *Checker) Check(ctx context.Context, app App) (Status, error) {
	if c.installation.Store != "" {
		return Status{State: StateManaged, Update: nil}, nil
	}
	chosen, ok := c.getConfiguredSelection()
	if !ok {
		return Status{}, ErrNotConfigured
	}
	current, err := newCurrentRelease(app, c.installation)
	if err != nil {
		return Status{}, err
	}
	endpoint := chosen.getEndpoint(app.Version)
	status := Status{State: StateUnreachable, Update: nil}
	if endpoint != "" {
		caller := Caller{Version: app.Version, Platform: app.Platform, Arch: c.installation.Arch, Channel: chosen.getChannel(app.Version)}
		manifest, fetchErr := c.fetcher.Fetch(ctx, endpoint, caller)
		if fetchErr == nil {
			status = newStatus(manifest, current)
		}
	}
	c.setStatus(chosen, status)
	return status, nil
}

func (c *Checker) getConfiguredSelection() (selection, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.selection, c.isConfigured
}

func (c *Checker) setStatus(chosen selection, status Status) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.selection == chosen {
		c.status = status
	}
}

func newCurrentRelease(app App, installation Installation) (release.Current, error) {
	switch app.Platform {
	case release.PlatformDarwin, release.PlatformWindows, release.PlatformLinux:
	default:
		return release.Current{}, &PlatformError{Platform: app.Platform}
	}
	if strings.TrimSpace(app.Version) == "" || app.Build < 0 {
		return release.Current{}, ErrUnknownVersion
	}
	return release.Current{
		Version: app.Version, Build: release.Build(app.Build), Platform: app.Platform,
		Arch: installation.Arch, Package: installation.Package,
	}, nil
}

func newStatus(manifest release.Manifest, current release.Current) Status {
	update, ok := release.Evaluate(manifest, current)
	if !ok {
		return Status{State: StateCurrent, Update: nil}
	}
	return Status{State: StateAvailable, Update: &update}
}
