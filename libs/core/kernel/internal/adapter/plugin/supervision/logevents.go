package supervision

import (
	"os"
	"strconv"
	"time"

	domainlogs "github.com/jiva-studio/numen/libs/core/kernel/domain/logs"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapterlib/locales"
)

func RecordDependencyStatus(record func(domainlogs.Entry), id string, status plugin.DependencyStatus) {
	if record == nil {
		return
	}
	entry := domainlogs.Entry{Source: domainlogs.SourceCore, Properties: map[string]string{"dependency": strconv.Quote(id)}}
	switch status.State {
	case plugin.DependencyStateReady:
		entry.Level, entry.Message = domainlogs.LevelInfo, "Plugin dependency ready"
	case plugin.DependencyStateFailed:
		entry.Level, entry.Message = domainlogs.LevelError, "Plugin dependency failed"
		entry.Properties["error"] = strconv.Quote(status.Error)
	default:
		return
	}
	record(entry)
}

func ReportPluginFailure(record func(domainlogs.Entry)) func(plugin.Failure) {
	return func(failure plugin.Failure) {
		if record == nil {
			return
		}
		record(domainlogs.Entry{
			Level: domainlogs.LevelError, Source: domainlogs.SourceCore, Message: "Plugin failed",
			Properties: map[string]string{pluginProperty: strconv.Quote(failure.PluginID), "reason": strconv.Quote(locales.GetEnglishText(failure.Reason, nil))},
		})
	}
}

// RecordPluginStart records that the plugin started, who started it and why, and how long the start took.
func RecordPluginStart(record func(domainlogs.Entry), pluginID string, starter plugin.Holder, took time.Duration) {
	properties := map[string]string{
		pluginProperty: strconv.Quote(pluginID), "requester": strconv.Quote(locales.GetEnglishText(starter.Who, nil)),
		"reason":         strconv.Quote(locales.GetEnglishText(starter.Why, starter.Params)),
		durationProperty: formatMilliseconds(took),
	}
	if starter.PluginID != "" {
		properties["requester_plugin"] = strconv.Quote(starter.PluginID)
	}
	if starter.ConnectionID != "" {
		properties["requester_connection"] = strconv.Quote(starter.ConnectionID)
	}
	record(domainlogs.Entry{Level: domainlogs.LevelInfo, Source: domainlogs.SourceCore, Message: "Plugin started", Properties: properties})
}

// RecordPluginStop records that the host stopped the process of the plugin, and how long the stop took.
func RecordPluginStop(record func(domainlogs.Entry), pluginID string, took time.Duration) {
	if record == nil {
		return
	}
	record(domainlogs.Entry{
		Level: domainlogs.LevelInfo, Source: domainlogs.SourceCore, Message: "Plugin stopped",
		Properties: map[string]string{pluginProperty: strconv.Quote(pluginID), durationProperty: formatMilliseconds(took)},
	})
}

func formatMilliseconds(took time.Duration) string {
	return strconv.FormatFloat(float64(took.Microseconds())/1000.0, 'f', -1, 64)
}

// RecordPluginExit records that the process of the plugin ended without the host asking it to stop, with the
// exit status or the signal that ended it where the system reported one.
func RecordPluginExit(record func(domainlogs.Entry), pluginID string, state *os.ProcessState) {
	properties := map[string]string{pluginProperty: strconv.Quote(pluginID)}
	if state != nil {
		properties["status"] = strconv.Quote(state.String())
	}
	record(domainlogs.Entry{Level: domainlogs.LevelError, Source: domainlogs.SourceCore, Message: "Plugin exited", Properties: properties})
}

// RecordEventDelivery records that the event was delivered to the plugin, with the vault the event names and
// the failure of the delivery.
func RecordEventDelivery(record func(domainlogs.Entry), pluginID, event, vaultID string, err error) {
	properties := map[string]string{pluginProperty: strconv.Quote(pluginID), "event": strconv.Quote(event)}
	if vaultID != "" {
		properties["vault"] = strconv.Quote(vaultID)
	}
	if err != nil {
		properties["error"] = strconv.Quote(err.Error())
	}
	record(domainlogs.Entry{Level: domainlogs.LevelInfo, Source: domainlogs.SourceCore, Message: "Plugin event delivered", Properties: properties})
}
