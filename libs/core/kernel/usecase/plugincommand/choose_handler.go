package plugincommand

import (
	"context"
	"slices"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

func listAvailable(ctx context.Context, run Runner, v domain.Vault, handlers []plugin.CommandEntry, path string) []plugin.CommandEntry {
	return slices.DeleteFunc(slices.Clone(handlers), func(one plugin.CommandEntry) bool { return !run.IsAvailable(ctx, v, one, path) })
}

func putChosenFirst(run Runner, available []plugin.CommandEntry) []plugin.CommandEntry {
	chosen := filterByProvider(run, available)
	others := slices.DeleteFunc(slices.Clone(available), func(one plugin.CommandEntry) bool {
		return slices.ContainsFunc(chosen, func(other plugin.CommandEntry) bool { return other.PluginID == one.PluginID })
	})
	return append(chosen, others...)
}

func filterByProvider(run Runner, available []plugin.CommandEntry) []plugin.CommandEntry {
	return slices.DeleteFunc(slices.Clone(available), func(one plugin.CommandEntry) bool {
		return slices.ContainsFunc(one.Contracts, func(contract string) bool {
			provider := run.GetProvider(contract)
			return provider != one.PluginID && slices.ContainsFunc(available, func(other plugin.CommandEntry) bool {
				return other.PluginID == provider && slices.Contains(other.Contracts, contract)
			})
		})
	})
}
