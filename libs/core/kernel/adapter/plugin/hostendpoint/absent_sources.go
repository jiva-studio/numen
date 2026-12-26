package hostendpoint

import (
	"context"

	"github.com/jiva-studio/numen/libs/core/kernel/usecase/pluginindex"
)

// RemoveAbsentSources removes from the indexes what absent plugins published, as a window starts.
func RemoveAbsentSources(ctx context.Context, removal *pluginindex.Removal, plugins pluginindex.InstalledPlugins, isSafeMode bool, report func(error)) {
	removal.RemoveAbsent(ctx, plugins, isSafeMode, report)
}
