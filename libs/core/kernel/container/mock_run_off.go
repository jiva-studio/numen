//go:build !numen_debug

package container

import (
	plugindomain "github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/provision"
	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
)

func newMockRegistry(string, func(manifest.DependencyRequirement, plugindomain.DependencyStatus)) (*provision.Registry, bool) {
	return nil, false
}
