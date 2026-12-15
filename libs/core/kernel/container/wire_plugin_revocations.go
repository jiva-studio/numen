package container

import (
	"context"
	"errors"
)

// StopRevokedPlugins stops every running plugin whose installed version the public registry revokes.
// The host starts none of them again while the revocation holds.
func StopRevokedPlugins(ctx context.Context, management *PluginManagement) error {
	var failures []error
	for _, id := range management.roles.Registry.ListRevokedPlugins() {
		failures = append(failures, management.roles.Teardown.StopPlugin(ctx, id))
	}
	return errors.Join(failures...)
}
