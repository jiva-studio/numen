package container

import (
	"context"
	"errors"

	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin"
)

// PluginHostRequest is what an application starts its plugin host with.
type PluginHostRequest struct {
	// Target is the window the plugins are discovered for, and Dirs the folders they are discovered in.
	Target string
	Dirs   []string
	// IndexPath is the index beside which the host writes its log, or empty for none.
	IndexPath string
	// Report receives the problems the host meets outside a call, such as a failed shutdown of a plugin.
	Report func(error)
	// OnAccount, when set, gives the plugin processes the account of the installation and receives, before the
	// discovery, what follows the presence of its identity for them.
	OnAccount func(follow func(ctx context.Context))
	// BuiltIn are the plugins linked into the application, registered after the discovery.
	BuiltIn []BuiltInPlugin
	// Revocations lists the plugin versions the host treats as revoked, or nil for none.
	Revocations plugin.RevocationList
	// Storage is where the plugins keep their files, or nil to leave it unset.
	Storage *PluginStorage
}

// PluginStorage is the folder of the cached files of the plugins and the folder of their data.
type PluginStorage struct {
	CacheRoot, DataRoot string
}

// BuiltInPlugin is a plugin linked into the application: its manifest.json and what makes the handler of its backend.
type BuiltInPlugin struct {
	Manifest []byte
	Serve    plugin.BuiltInServer
}

// PluginHost is the plugin host of an application. StopRevoked stops every running plugin whose version the
// Revocations of its request revoke.
type PluginHost struct {
	Execution   *PluginExecution
	Preferences *PluginPreferences
	Endpoints   *PluginEndpoints
	StopRevoked func(ctx context.Context) error
}

// OpenPluginHost builds the plugin host of req, discovers its plugins and registers the built-in ones. It returns the
// failure of the discovery beside the host, which is usable after it.
func OpenPluginHost(res *Resources, req PluginHostRequest) (PluginHost, error) {
	management, supervision := NewPluginRoles(GetClock(res), req.Target, req.Dirs...)
	management.Revocations.Replace(req.Revocations)
	openRequestedAccount(res, management, supervision, req.OnAccount)
	discoverErr := InitializePluginRoles(req.IndexPath, res, management, supervision, req.Report)
	if err := registerBuiltIn(management, req.BuiltIn); err != nil {
		return PluginHost{}, errors.Join(discoverErr, err)
	}
	execution, preferences, endpoints := CreatePluginHost(management, supervision)
	setRequestedStorage(preferences, req.Storage)
	return PluginHost{
		Execution: execution, Preferences: preferences, Endpoints: endpoints,
		StopRevoked: func(ctx context.Context) error { return StopRevokedPlugins(ctx, management) },
	}, discoverErr
}

func openRequestedAccount(res *Resources, management *PluginManagement, supervision *PluginSupervision, onAccount func(func(context.Context))) {
	if onAccount == nil {
		return
	}
	onAccount(openPluginAccount(res, management, supervision).Follow)
}

func registerBuiltIn(management *PluginManagement, builtIn []BuiltInPlugin) error {
	for _, one := range builtIn {
		if err := management.Discovery.RegisterBuiltIn(one.Manifest, one.Serve); err != nil {
			return err
		}
	}
	return nil
}

func setRequestedStorage(preferences *PluginPreferences, storage *PluginStorage) {
	if storage != nil {
		preferences.SetStorage(storage.CacheRoot, storage.DataRoot)
	}
}
