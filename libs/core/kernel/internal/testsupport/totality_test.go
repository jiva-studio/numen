package testsupport

import (
	"testing"

	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/reflect/protoregistry"

	_ "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
)

func getWalkedMessages() map[protoreflect.FullName]string {
	return map[protoreflect.FullName]string{
		"numen.v1.CatalogIncompatibility": "adapter/window/catalog: written by newWireIncompatibility",
		"numen.v1.CatalogState":           "adapter/window/catalog: written by newWireState",
		"numen.v1.DependencyFailure":      "internal/adapterlib/wire/convert: written by ConvertDependencyFailureToWire, plugin/sdk-go/host: read by getDependencyError",
		"numen.v1.DeviceRemoval":          "adapter/window/identity: written by getRemovalCode",
		"numen.v1.ErrorCode":              "unified error code across all services; walked by wire and adapter tests",
		"numen.v1.FlushResult":            "internal/adapterlib/wire: read by left",
		"numen.v1.HealthSeverity":         "internal/adapterlib/wire: walked by TestEverySeverityOfAnItemRoundTripsTheWire",
		"numen.v1.HistorySource":          "adapter/window/history: walked by TestListChangesReadsEverySourceOfTheWire",
		"numen.v1.HostIndexState":         "plugin/sdk-go/host: read by EnsureIndexed",
		"numen.v1.LinkDirection":          "adapter/window/editor: written by convertDirectionToWire",
		"numen.v1.LinkMode":               "adapter/window/identity: written by writeLinkMode",
		"numen.v1.LinkPhase":              "adapter/window/identity: written by writeLinkPhase",
		"numen.v1.LinkReason":             "adapter/window/identity: written by writeLinkReason",
		"numen.v1.LinkRole":               "adapter/window/identity: written by writeLinkRole",
		"numen.v1.KeyFileMode":            "adapter/window/keyfile: written by writeMode",
		"numen.v1.LogLevel":               "internal/adapterlib/wire: round trip through ReadLogEntry and DescribeLogEntries",
		"numen.v1.LicenseStatus":          "adapter/window/license: written by toWireStatus",
		"numen.v1.Mode":                   "internal/adapterlib/wire: round trip through ConvertModeFromWire and ConvertModeToWire",
		"numen.v1.NameSource":             "adapter/window/editor: written by newWireNameSource",
		"numen.v1.Priority":               "adapter/plugin/hostendpoint: read by readPriority, plugin/sdk-go/connection: written by writePriority",
		"numen.v1.FailureKind":            "internal/adapter/plugin/providerbridge: read by readFailure, plugin/sdk-go/connection: written by writeFailure",
		"numen.v1.FailureReason":          "internal/adapter/plugin/providerbridge: read by readReason, plugin/sdk-go/connection: written by writeReason",
		"numen.v1.PluginContributionKind": "adapter/window/settings: written by convertContributionKind",
		"numen.v1.Role":                   "internal/adapterlib/wire: round trip through ConvertRoleFromWire and ConvertRoleToWire",
		"numen.v1.Marker":                 "internal/adapterlib/wire: round trip through ConvertMarkerFromWire and ConvertMarkerToWire",
		"numen.v1.SearchMode":             "adapter/window/editor: read by modeOf",
		"numen.v1.SearchFloorSource":      "plugin/sdk-go/host: read by readFloorSource",
		"numen.v1.RevokeProgress":         "adapter/plugin/hostendpoint: read by readRevokeProgress, plugin/sdk-go/account: written by getRevokeProgressCode",
		"numen.v1.Relation":               "adapter/window/editor: written by convertRelationToWire",
		"numen.v1.Origin":                 "adapter/window/theme: written by encodeOrigin",
		"numen.v1.TaskKind":               "internal/adapterlib/wire: written by convertKind",
		"numen.v1.ToolEffect":             "plugin/sdk-go/tools: written by writeEffect",
		"numen.v1.Unit":                   "internal/adapterlib/wire: written by unitOf",
		"numen.v1.WorkState":              "plugin/sdk-go/host: read by EnqueueWork",
	}
}

// TestEveryEnumOfTheSchemaIsWalked. An enum nothing walks is an enum whose next
// value can be added, generated, carried and read without anything anywhere
// acting on it.
func TestEveryEnumOfTheSchemaIsWalked(t *testing.T) {
	target := map[protoreflect.FullName]bool{}
	protoregistry.GlobalFiles.RangeFiles(func(file protoreflect.FileDescriptor) bool {
		if file.Package() != "numen.v1" {
			return true
		}
		for _, name := range enumsOf(file) {
			target[name] = true
			if _, ok := getWalkedMessages()[name]; !ok {
				t.Errorf("%s is in the schema and nothing walks its values", name)
			}
		}
		return true
	})
	for name := range getWalkedMessages() {
		if !target[name] {
			t.Errorf("%s is walked here and is not in the schema", name)
		}
	}
}

func enumsOf(file protoreflect.FileDescriptor) []protoreflect.FullName {
	var out []protoreflect.FullName
	for i := range file.Enums().Len() {
		out = append(out, file.Enums().Get(i).FullName())
	}
	var walk func(protoreflect.MessageDescriptors)
	walk = func(messages protoreflect.MessageDescriptors) {
		for i := range messages.Len() {
			message := messages.Get(i)
			for j := range message.Enums().Len() {
				out = append(out, message.Enums().Get(j).FullName())
			}
			walk(message.Messages())
		}
	}
	walk(file.Messages())
	return out
}
