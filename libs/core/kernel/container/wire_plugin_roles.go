package container

import (
	"net/http"

	machineadapter "github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/machine"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/devicelink"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/identity"
)

// PluginManagement provides discovery, activation and settings for installed plugins.
type PluginManagement struct {
	roles *plugin.Management
}

// PluginSupervision owns the process, storage and service dependencies of the plugin runtime.
type PluginSupervision struct {
	roles       *plugin.Supervision
	account     *identity.Account
	accountLink *devicelink.AccountLink
	presence    *identity.PublishPresence
}

// NewPluginRoles shares one supervisor set and activation mode across discovery, execution and teardown.
func NewPluginRoles(clock plugin.Clock, target string, dirs ...string) (*PluginManagement, *PluginSupervision) {
	return NewPluginRolesFrom(plugin.NewRoles(clock, machineadapter.GetStore(), target, dirs...))
}

// NewPluginRolesFrom returns the roles of a plugin host the plugin adapter assembled.
func NewPluginRolesFrom(management *plugin.Management, supervision *plugin.Supervision) (*PluginManagement, *PluginSupervision) {
	return &PluginManagement{roles: management}, &PluginSupervision{roles: supervision}
}

// RegisterBuiltIn adds a plugin that runs inside this process: manifestJSON describes it and serve returns the
// handler of its backend for the variables of a call.
func (m *PluginManagement) RegisterBuiltIn(manifestJSON []byte, serve func(vars map[string]string) (http.Handler, error)) error {
	return m.roles.Discovery.RegisterBuiltIn(manifestJSON, serve)
}

// SetRevocations makes list the source of the plugin versions the host treats as revoked.
func (m *PluginManagement) SetRevocations(list plugin.RevocationList) {
	m.roles.Revocations.Replace(list)
}

func setPluginStorage(roles *plugin.Supervision, cacheRoot, dataRoot string) {
	roles.Storage.SetStorageRoots(cacheRoot, dataRoot)
	// gomutants:disable-next-line reason="a window started without a models directory gets no dependency registry, which only an installation with downloaded models exercises"
	if models := roles.Storage.GetModelsDir(); models != "" {
		// gomutants:disable-next-line reason="the registry is built from the models directory of an installation, which a test does not have"
		roles.Dependencies.Replace(newDependencyRegistry(roles.Clock, roles.Services.Observe, roles.Services.GetRunMode(), models))
	}
}
