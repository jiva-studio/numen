package wire

import (
	"time"

	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
)

// DescribePluginProcesses returns the plugins that run as the schema sends them. A zero time is sent
// as zero.
func DescribePluginProcesses(statuses []plugin.ProcessStatus) []*v1.PluginProcess {
	out := make([]*v1.PluginProcess, 0, len(statuses))
	for _, status := range statuses {
		out = append(out, &v1.PluginProcess{
			PluginId:           status.PluginID,
			PluginName:         status.PluginName,
			StartTimeUnixMs:    describeUnixMilli(status.StartTime),
			LastUseTimeUnixMs:  describeUnixMilli(status.LastUseTime),
			LeaseCount:         int32(status.LeaseCount),
			IsInProcess:        status.IsInProcess,
			IdleStopTimeUnixMs: describeUnixMilli(status.IdleStopTime),
			Health:             describeHealthSeverity(status.Health),
			HealthText:         status.HealthText,
			StartedBy:          describeHolder(status.StartedBy),
			Holders:            describeHolders(status.Holders),
			ModelProviders:     describeModelProviders(status.ModelProviders),
		})
	}
	return out
}

func describeUnixMilli(instant time.Time) int64 {
	if instant.IsZero() {
		return 0
	}
	return instant.UnixMilli()
}

func describeHolder(holder plugin.Holder) *v1.PluginLeaseHolder {
	return &v1.PluginLeaseHolder{Requester: holder.Who, Reason: holder.Why}
}

func describeHolders(holders []plugin.Holder) []*v1.PluginLeaseHolder {
	out := make([]*v1.PluginLeaseHolder, 0, len(holders))
	for _, holder := range holders {
		out = append(out, describeHolder(holder))
	}
	return out
}

func describeModelProviders(providers []plugin.ModelProvider) []*v1.ModelProvider {
	out := make([]*v1.ModelProvider, 0, len(providers))
	for _, row := range providers {
		out = append(out, &v1.ModelProvider{Stage: row.Stage, Provider: row.Provider})
	}
	return out
}
