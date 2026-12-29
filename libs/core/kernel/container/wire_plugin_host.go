package container

import (
	"context"

	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/themefiles"
)

// PluginHostRequest is what an application starts its plugin host with: the window the plugins are discovered for,
// the folders they are discovered in and the index beside which the host writes its log, or none. Report receives
// the problems the host meets outside a call, such as a failed shutdown of a plugin. OnAccount, when set, gives the
// plugin processes the account of the installation and receives, before the discovery, what follows the presence of
// its identity for them. RegisterBuiltIn, when set, registers the plugins linked into the application after the discovery.
// Revocations lists the plugin versions the host treats as revoked, or is nil. Clock, when set, is the clock of the
// host in place of the clock of res. Build names the build of the application, so that what the host keeps of the
// answers of the plugins across processes is asked again after an update; an empty Build names none. Libraries names,
// by dependency id, the runtime libraries the application ships.
type PluginHostRequest struct {
	Target          string
	Dirs            []string
	IndexPath       string
	Report          func(error)
	OnAccount       func(follow func(ctx context.Context))
	RegisterBuiltIn func(registrar BuiltInRegistrar) error
	Revocations     plugin.RevocationList
	Clock           PluginClock
	Build           string
	Libraries       map[string]string
}

// BuiltInRegistrar registers a plugin linked into the application from its manifest.json, what makes the handler
// of its backend, nil for a plugin without one, and the files it carries rooted at its folder, nil for none.
type BuiltInRegistrar interface {
	RegisterBuiltIn(manifestJSON []byte, serve plugin.BuiltInServer, files themefiles.PluginFiles) error
}

// OpenPluginRoles builds the roles of the plugin host of req, discovers its plugins and registers the built-in ones.
// It returns the failure of the discovery beside the roles, which are usable after it.
func OpenPluginRoles(res *Resources, req PluginHostRequest) (*PluginManagement, *PluginSupervision, error) {
	management, supervision := newPluginRoles(getPluginClock(res, req.Clock), req.Target, req.Build, req.Dirs...)
	management.Revocations.Replace(req.Revocations)
	supervision.libraries = req.Libraries
	openRequestedAccount(res, management, supervision, req.OnAccount)
	if err := initializePluginRoles(req.IndexPath, res, management, supervision, req.Report); err != nil {
		return management, supervision, err
	}
	return management, supervision, registerBuiltIn(management, req.RegisterBuiltIn)
}

func getPluginClock(res *Resources, clock PluginClock) PluginClock {
	if clock != nil {
		return clock
	}
	return GetClock(res)
}

func openRequestedAccount(res *Resources, management *PluginManagement, supervision *PluginSupervision, onAccount func(func(context.Context))) {
	if onAccount == nil {
		return
	}
	onAccount(openPluginAccount(res, management, supervision).Follow)
}

func registerBuiltIn(management *PluginManagement, builtIn func(BuiltInRegistrar) error) error {
	if builtIn == nil {
		return nil
	}
	return builtIn(themefiles.LinkedRegistrar[plugin.BuiltInServer]{Register: management.Discovery.RegisterBuiltIn, Files: management.linkedFiles})
}
