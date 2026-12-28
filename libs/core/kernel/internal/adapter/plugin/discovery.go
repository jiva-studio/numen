package plugin

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"slices"
	"sync/atomic"

	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/storage"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/supervision"
	"github.com/jiva-studio/numen/libs/core/kernel/port/pluginport"
	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
	"github.com/jiva-studio/numen/libs/plugin/catalog/manifestjson"
)

var (
	errNotForTarget      = errors.New("the plugin does not target this host")
	errBuiltInRegistered = errors.New("a built-in plugin of this id is registered")
)

// cacheRemover removes the files a plugin cached.
type cacheRemover interface {
	RemoveCacheDir(pluginID string)
}

// discoveredPlugins is what a discovery reads and writes of the set of plugins.
type discoveredPlugins interface {
	refuseConflicts(discovered []manifest.DiscoveredPlugin, problems []manifestjson.DiscoveryProblem) ([]manifest.DiscoveredPlugin, []manifestjson.DiscoveryProblem)
	replaceDiscovered(discovered []manifest.DiscoveredPlugin, problems []manifestjson.DiscoveryProblem) []string
	isOnDisk(pluginID string) bool
	isRegistered(pluginID string) bool
}

// pluginRegistrar adds a plugin to the set.
type pluginRegistrar interface {
	addBuiltIn(p manifest.DiscoveredPlugin, serve func(vars map[string]string) (http.Handler, error)) error
}

// scanHold holds the set of plugins against the start of a plugin while a scan of the folders runs.
type scanHold interface {
	holdScan()
	releaseScan()
}

// Discovery finds the plugins in the folders it is given, registers them, and retires the ones that left the
// disk with their cache and their health items.
type Discovery struct {
	set       discoveredPlugins
	registrar pluginRegistrar
	scan      scanHold
	mode      hostState
	sups      *supervision.Supervisors
	stopper   pluginStopper
	listeners listenerControl
	storage   cacheRemover
	health    pluginport.HealthSink
	report    func(error)
	dirs      []string
	target    string
	others    atomic.Pointer[[]string]
}

// DiscoveryDeps are what a Discovery registers plugins with and retires them through, and the folders and the target it
// scans for.
type DiscoveryDeps struct {
	Set         discoveredPlugins
	Registrar   pluginRegistrar
	Scan        scanHold
	Mode        hostState
	Supervisors *supervision.Supervisors
	Stopper     *supervision.Stopper
	Listeners   listenerControl
	Storage     *storage.Storage
	Health      pluginport.HealthSink
	Report      func(error)
	Dirs        []string
	Target      string
}

// NewDiscovery creates the discovery of the plugins in d.Dirs that target d.Target.
func NewDiscovery(d DiscoveryDeps) *Discovery {
	return &Discovery{
		set: d.Set, registrar: d.Registrar, scan: d.Scan, mode: d.Mode, sups: d.Supervisors, stopper: d.Stopper, listeners: d.Listeners,
		storage: d.Storage, health: d.Health, report: d.Report, dirs: d.Dirs, target: d.Target,
	}
}

// Discover scans the configured directories and synchronizes the registered plugins, and the ports bound
// for their listeners, with what is on disk. A plugin whose directory could not be read stays
// registered.
func (d *Discovery) Discover() error {
	if err := d.discoverPlugins(); err != nil {
		return err
	}
	d.listeners.syncAll(context.Background())
	return nil
}

func (d *Discovery) discoverPlugins() error {
	d.scan.holdScan()
	defer d.scan.releaseScan()

	all, problems := manifestjson.Discover(d.dirs)
	discovered := manifest.FilterByTarget(all, d.target)
	discovered, problems = d.set.refuseConflicts(discovered, problems)

	if d.mode.IsClosed() {
		return errHostClosed
	}
	if d.mode.IsSafeMode() {
		return nil
	}
	stalePlugins := d.set.replaceDiscovered(discovered, problems)
	d.others.Store(listOtherTargets(all, d.target))

	for _, problem := range problems {
		d.report(problem.Err)
	}
	for _, id := range stalePlugins {
		d.retirePlugin(id)
		if !d.set.isOnDisk(id) {
			d.storage.RemoveCacheDir(id)
			d.health.RemovePlugin(id)
		}
	}
	return nil
}

// ListPluginsOfOtherTargets returns the ids of the plugins the last scan met that do not run in the target of the host.
func (d *Discovery) ListPluginsOfOtherTargets() []string {
	ids := d.others.Load()
	if ids == nil {
		return nil
	}
	return slices.Clone(*ids)
}

func listOtherTargets(all []manifest.DiscoveredPlugin, target string) *[]string {
	var ids []string
	for _, p := range all {
		if !p.Manifest.Targets.CanRunIn(target) {
			ids = append(ids, p.Manifest.ID)
		}
	}
	return &ids
}

func (d *Discovery) retirePlugin(pluginID string) {
	if err := d.stopper.StopPlugin(context.Background(), pluginID); err != nil {
		d.report(err)
	}
	if !d.set.isRegistered(pluginID) {
		d.sups.Forget(pluginID)
	}
}

// BuiltInServer makes the handler of the backend of a plugin linked into this binary from the variables a
// launched process of the plugin is given.
type BuiltInServer func(vars map[string]string) (http.Handler, error)

// RegisterBuiltIn registers a plugin linked into this binary from its manifest.json and what
// makes the handler of its backend. serve is called at each activation with the variables a
// launched process of the plugin is given: the host variables a process is launched with and the
// launch variables; a nil serve registers a plugin without a backend. files are the files the plugin carries,
// nil for none. A plugin of the same id found on disk is registered
// over it, and the built-in takes its place again when that one leaves the disk.
func (d *Discovery) RegisterBuiltIn(manifestJSON []byte, serve BuiltInServer, files fs.FS) error {
	parsed, err := manifestjson.Read(bytes.NewReader(manifestJSON))
	if err != nil {
		return fmt.Errorf("register built-in plugin: %w", err)
	}
	if !slices.Contains(parsed.Targets, d.target) {
		return fmt.Errorf("register built-in plugin %s: %w: %s", parsed.ID, errNotForTarget, d.target)
	}
	var locales map[string]string
	if files != nil {
		if locales, err = manifestjson.ReadLocales(files); err != nil {
			return fmt.Errorf("register built-in plugin %s: %w", parsed.ID, err)
		}
	}
	if err := d.registrar.addBuiltIn(manifest.DiscoveredPlugin{Dir: "", Manifest: parsed, Locales: locales}, serve); err != nil {
		return fmt.Errorf("register built-in plugin %s: %w", parsed.ID, err)
	}
	return nil
}
