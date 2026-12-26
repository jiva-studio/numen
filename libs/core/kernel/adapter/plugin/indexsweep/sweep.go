// Package indexsweep removes from the indexes what absent plugins published.
package indexsweep

import (
	"context"

	"github.com/jiva-studio/numen/libs/core/kernel/usecase/pluginindex"
)

// RemoveAbsentSources runs the removal as a window starts.
func RemoveAbsentSources(ctx context.Context, removal *pluginindex.Removal, plugins pluginindex.InstalledPlugins, isSafeMode bool, report func(error)) {
	removal.RemoveAbsent(ctx, plugins, isSafeMode, report)
}
