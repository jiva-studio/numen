package container

import (
	machineadapter "github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/machine"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/hostroles"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/devicelink"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/identity"
)

// PluginManagement provides discovery, activation and settings for installed plugins.
type PluginManagement struct {
	roles *hostroles.Management
}

// PluginSupervision owns the process, storage and service dependencies of the plugin runtime.
type PluginSupervision struct {
	roles       *hostroles.Supervision
	account     *identity.Account
	accountLink *devicelink.AccountLink
	presence    *identity.PublishPresence
}

// NewPluginRoles shares one supervisor set and activation mode across discovery, execution and teardown.
func NewPluginRoles(clock hostroles.Clock, target string, dirs ...string) (*PluginManagement, *PluginSupervision) {
	return NewPluginRolesFrom(hostroles.New(clock, machineadapter.GetStore(), target, dirs...))
}

// NewPluginRolesFrom returns the roles of a plugin host the plugin adapter assembled.
func NewPluginRolesFrom(management *hostroles.Management, supervision *hostroles.Supervision) (*PluginManagement, *PluginSupervision) {
	return &PluginManagement{roles: management}, &PluginSupervision{roles: supervision}
}

// RegisterBuiltInPlugin adds a plugin that runs inside this process: manifestJSON describes it and serve returns the
// handler of its backend.
func RegisterBuiltInPlugin(management *PluginManagement, manifestJSON []byte, serve hostroles.BuiltInServer) error {
	return management.roles.Discovery.RegisterBuiltIn(manifestJSON, serve)
}

// SetPluginRevocations makes list the source of the plugin versions the host treats as revoked.
func SetPluginRevocations(management *PluginManagement, list plugin.RevocationList) {
	management.roles.Revocations.Replace(list)
}

func setPluginStorage(roles *hostroles.Supervision, cacheRoot, dataRoot string) {
	roles.Storage.SetStorageRoots(cacheRoot, dataRoot)
	// gomutants:disable-next-line reason="a window started without a models directory gets no dependency registry, which only an installation with downloaded models exercises"
	if models := roles.Storage.GetModelsDir(); models != "" {
		// gomutants:disable-next-line reason="the registry is built from the models directory of an installation, which a test does not have"
		roles.Dependencies.Replace(newDependencyRegistry(roles.Clock, roles.Services.Observe, roles.Services.GetRunMode(), models))
	}
}
