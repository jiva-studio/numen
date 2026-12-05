package convert

import (
	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
)

// ConvertIndexStatsToWire returns the answer of SearchService.GetIndexStats for what the index holds.
func ConvertIndexStatsToWire(stats plugin.IndexStats) *v1.GetIndexStatsResponse {
	extensions := make([]*v1.ExtensionStats, len(stats.Extensions))
	for i, one := range stats.Extensions {
		extensions[i] = &v1.ExtensionStats{Extension: one.Extension, SourceCount: one.Sources, ChunkCount: one.Chunks}
	}
	return &v1.GetIndexStatsResponse{
		Recipe:        stats.Recipe,
		Model:         stats.Model,
		Dimensions:    stats.Dimensions,
		ChunkCount:    stats.Chunks,
		VectorCount:   stats.Vectors,
		SourceCount:   stats.Sources,
		Extensions:    extensions,
		DatabaseBytes: stats.DatabaseBytes,
		VectorBytes:   stats.VectorBytes,
	}
}
