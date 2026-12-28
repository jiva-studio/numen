package convert

import (
	"time"

	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	"github.com/jiva-studio/numen/libs/shared/netaddr/checkedint"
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
			LeaseCount:         checkedint.ClampInt32(status.LeaseCount),
			IsInProcess:        status.IsInProcess,
			IdleStopTimeUnixMs: describeUnixMilli(status.IdleStopTime),
			Health:             describeHealthSeverity(status.Health),
			HealthText:         status.HealthText,
			Params:             status.Params,
			StartedBy:          describeHolder(status.StartedBy),
			Holders:            describeHolders(status.Holders),
			Details:            describeDetails(status.Details),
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
	return &v1.PluginLeaseHolder{Requester: holder.Who, Reason: holder.Why, Params: holder.Params}
}

func describeHolders(holders []plugin.Holder) []*v1.PluginLeaseHolder {
	out := make([]*v1.PluginLeaseHolder, 0, len(holders))
	for _, holder := range holders {
		out = append(out, describeHolder(holder))
	}
	return out
}

func describeDetails(details []plugin.ProcessDetail) []*v1.ProcessDetail {
	out := make([]*v1.ProcessDetail, 0, len(details))
	for _, row := range details {
		out = append(out, &v1.ProcessDetail{Label: row.Label, Value: row.Value})
	}
	return out
}
