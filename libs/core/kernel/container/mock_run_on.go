//go:build numen_debug

package container

import (
	plugindomain "github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/provision"
	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
)

// RunModeMock is the run mode in which the plugins run on mock engines and every dependency they declare is an
// empty placeholder file.
const RunModeMock = "mock"

func newMockRegistry(
	runMode string, observe func(manifest.DependencyRequirement, plugindomain.DependencyStatus),
) (*provision.Registry, bool) {
	if runMode != RunModeMock {
		return nil, false
	}
	return provision.NewObservedRegistry(observe, provision.NewPlaceholderProvisioner(provision.GetPlaceholderDir())), true
}
