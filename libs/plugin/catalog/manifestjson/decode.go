package manifestjson

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"slices"

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/known/structpb"

	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
)

// Read decodes a manifest from JSON input and returns it only when it breaks no rule; the error of a
// manifest that breaks rules joins one error for each. A help topic that breaks a rule is left out of the
// manifest and listed in its warnings.
func Read(r io.Reader) (manifest.Manifest, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return manifest.Manifest{}, fmt.Errorf("decode manifest: %w", err)
	}
	m, err := decode(data)
	if err != nil {
		return manifest.Manifest{}, fmt.Errorf("decode manifest: %w", err)
	}
	return check(m)
}

// Decode decodes a manifest from JSON and returns it only when it breaks no rule; the error of a
// manifest that breaks rules joins one error for each.
func Decode(data []byte) (manifest.Manifest, error) {
	m, err := decode(data)
	if err != nil {
		return manifest.Manifest{}, err
	}
	return check(m)
}

// ListIssues returns what is wrong with a plugin whose folder is dir and whose manifest.json holds
// data, one text each: every rule the manifest and its help topics break, then what the folder lacks for the manifest.
// The error is that of JSON that is no manifest.
func ListIssues(data []byte, dir string) ([]string, error) {
	m, err := decode(data)
	if err != nil {
		return nil, err
	}
	var issues []string
	_, helpIssues := m.Contributes.Help.Filter(m.Targets)
	for _, issue := range append(listIssues(m), helpIssues...) {
		issues = append(issues, issue.Error())
	}
	return append(issues, listPackageIssues(m, dir)...), nil
}

// DecodeVaultData decodes the vault data of a declaration in the format of a manifest. It checks no rule.
func DecodeVaultData(data []byte) (manifest.VaultDataList, error) {
	m, err := decode(data)
	if err != nil {
		return nil, err
	}
	return m.VaultData, nil
}

// DecodeSettings decodes the settings and the setting groups of a declaration in the format of a
// manifest. It checks no rule: the settings of the application name their keys by dotted paths, which a
// plugin may not.
func DecodeSettings(data []byte) (manifest.Settings, manifest.SettingGroups, error) {
	m, err := decode(data)
	if err != nil {
		return nil, nil, err
	}
	return m.Settings, m.SettingGroups, nil
}

func check(m manifest.Manifest) (manifest.Manifest, error) {
	if err := errors.Join(listIssues(m)...); err != nil {
		return manifest.Manifest{}, err
	}
	var leftOut []error
	m.Contributes.Help, leftOut = m.Contributes.Help.Filter(m.Targets)
	for _, issue := range leftOut {
		m.Warnings = append(m.Warnings, issue.Error())
	}
	return m, nil
}

func decode(data []byte) (manifest.Manifest, error) {
	canonical, unknown, err := normalizeManifest(data)
	if err != nil {
		return manifest.Manifest{}, err
	}
	var wire v1.Manifest
	if err := protojson.Unmarshal(canonical, &wire); err != nil {
		return manifest.Manifest{}, err
	}
	m, err := newManifest(&wire)
	if err != nil {
		return manifest.Manifest{}, err
	}
	for _, path := range unknown {
		m.Warnings = append(m.Warnings, fmt.Sprintf("unknown key %q", path))
	}
	return m, nil
}

var errTrailingData = errors.New("unexpected data after the manifest")

func normalizeManifest(data []byte) (canonical []byte, unknown []string, err error) {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	var value any
	if err := decoder.Decode(&value); err != nil {
		return nil, nil, err
	}
	if err := checkSlotOrders(value); err != nil {
		return nil, nil, err
	}
	unknown = pruneUnknown(value, (&v1.Manifest{}).ProtoReflect().Descriptor(), "", nil)
	var rest json.RawMessage
	if err := decoder.Decode(&rest); !errors.Is(err, io.EOF) {
		return nil, nil, errTrailingData
	}
	canonical, err = json.Marshal(value)
	// gomutants:disable-next-line RETURN_ERROR_NIL reason="value decoded from JSON always marshals back to JSON"
	return canonical, unknown, err
}

var errSlotOrderShape = fmt.Errorf("%w: the order of an entry must be a number, not a string", manifest.ErrInvalidSlotEntry)

func checkSlotOrders(root any) error {
	object, isObject := root.(map[string]any)
	if !isObject {
		return nil
	}
	contributes, isObject := object["contributes"].(map[string]any)
	if !isObject {
		return nil
	}
	entries, isList := contributes["slots"].([]any)
	if !isList {
		return nil
	}
	for _, entry := range entries {
		fields, isObject := entry.(map[string]any)
		if !isObject {
			continue
		}
		if text, isText := fields["order"].(string); isText {
			return fmt.Errorf("%w: %q", errSlotOrderShape, text)
		}
	}
	return nil
}

func newManifest(wire *v1.Manifest) (manifest.Manifest, error) {
	settings, err := newSettings(wire.GetSettings())
	if err != nil {
		return manifest.Manifest{}, err
	}
	contributes, err := newContributes(wire.GetContributes())
	if err != nil {
		return manifest.Manifest{}, err
	}
	return manifest.Manifest{
		ID:               wire.GetId(),
		Name:             wire.GetName(),
		Version:          wire.GetVersion(),
		Protocol:         manifest.Protocol(wire.GetProtocol()),
		Description:      wire.GetDescription(),
		Capabilities:     wire.GetCapabilities(),
		Targets:          wire.GetTargets(),
		ActivationEvents: newActivationEvents(wire.GetActivationEvents()),
		Permissions:      wire.GetPermissions(),
		Dependencies:     newDependencies(wire.GetDependencies()),
		Backend:          newBackend(wire.GetBackend()),
		Frontend:         newFrontend(wire.GetFrontend()),
		Settings:         settings,
		Services:         wire.GetServices(),
		SettingsViews:    newSettingsViews(wire.GetSettingsViews()),
		SettingsTabs:     newSettingsTabs(wire.GetSettingsTabs()),
		SettingGroups:    newSettingGroups(wire.GetSettingGroups()),
		Contributes:      contributes,
		IsOffByDefault:   wire.GetIsOffByDefault(),
		IsPublic:         wire.IsPublic == nil || wire.GetIsPublic(),
		Compute:          newCompute(wire.GetCompute()),
		Legal:            newLegalDocuments(wire.GetLegal()),
		VaultData:        newVaultData(wire.GetVaultData()),
	}, nil
}

func newLegalDocuments(wire []*v1.ManifestLegalDocument) []manifest.LegalDocument {
	var out []manifest.LegalDocument
	for _, one := range wire {
		out = append(out, manifest.LegalDocument{ID: one.GetId(), Title: one.GetTitle(), URL: one.GetUrl()})
	}
	return out
}

func newVaultData(wire []*v1.ManifestVaultData) manifest.VaultDataList {
	var out manifest.VaultDataList
	for _, one := range wire {
		out = append(out, manifest.VaultData{ID: one.GetId(), Files: one.GetFiles(), Title: one.GetTitle(), Description: one.GetDescription()})
	}
	return out
}

func newCompute(wire *v1.ManifestCompute) *manifest.Compute {
	if wire == nil {
		return nil
	}
	return &manifest.Compute{Accelerator: wire.GetAccelerator(), Threads: wire.GetThreads()}
}

func newBackend(wire *v1.ManifestBackend) manifest.Backend {
	var requires []manifest.BackendRequirement
	for _, one := range wire.GetRequires() {
		requires = append(requires, manifest.BackendRequirement{Name: one.GetName(), When: one.GetWhen()})
	}
	return manifest.Backend{Entrypoint: wire.GetEntrypoint(), IdleStopSeconds: int(wire.GetIdleStopSeconds()), Lifecycle: wire.GetLifecycle(), Requires: requires}
}

func newFrontend(wire *v1.ManifestFrontend) *manifest.Frontend {
	if wire == nil {
		return nil
	}
	return &manifest.Frontend{}
}

func newDependencies(wire []*v1.ManifestDependency) []manifest.DependencyRequirement {
	var out []manifest.DependencyRequirement
	for _, one := range wire {
		out = append(out, manifest.DependencyRequirement{
			ID:             one.GetId(),
			Kind:           manifest.DependencyKind(one.GetKind()),
			Version:        one.GetVersion(),
			SourceURL:      one.GetSourceUrl(),
			SourceURLs:     one.GetSourceUrls(),
			ChecksumSHA256: one.GetChecksumSha256(),
			Metadata:       one.GetMetadata(),
			Sources:        newDependencySources(one.GetSources()),
			Environment:    one.GetEnvironment(),
			Search:         one.GetSearch(),
			SizeBytes:      one.GetSizeBytes(),
			PluginDir:      "",
		})
	}
	return out
}

func newDependencySources(wire []*v1.ManifestDependencySource) []manifest.DependencySource {
	if len(wire) == 0 {
		return nil
	}
	out := make([]manifest.DependencySource, 0, len(wire))
	for _, one := range wire {
		out = append(out, manifest.DependencySource{
			Platform:       one.GetPlatform(),
			SourceURL:      one.GetSourceUrl(),
			SourceURLs:     one.GetSourceUrls(),
			ChecksumSHA256: one.GetChecksumSha256(),
			ArchiveMember:  one.GetArchiveMember(),
			MemberSHA256:   one.GetMemberSha256(),
		})
	}
	return out
}

func newCondition(wire *v1.ManifestCondition) *manifest.Condition {
	if wire == nil {
		return nil
	}
	return &manifest.Condition{Setting: wire.GetSetting(), Is: wire.GetIs()}
}

func newSettings(wire []*v1.ManifestSetting) ([]manifest.Setting, error) {
	var out []manifest.Setting
	for _, one := range wire {
		options, err := newSettingOptions(one.GetOptions())
		if err != nil {
			return nil, fmt.Errorf("setting %q: %w", one.GetKey(), err)
		}
		optionsBy, err := newOptionsBy(one.GetOptionsBy())
		if err != nil {
			return nil, fmt.Errorf("setting %q: %w", one.GetKey(), err)
		}
		out = append(out, manifest.Setting{
			Key:         one.GetKey(),
			Type:        one.GetType(),
			Title:       one.GetTitle(),
			Description: one.GetDescription(),
			Details:     one.GetDetails(),
			Group:       one.GetGroup(),
			Default:     one.GetDefault().AsInterface(),
			Palette:     one.GetIsPalette(),
			Icon:        one.GetIcon(),
			Options:     options,
			Min:         one.Min,
			Max:         one.Max,
			Step:        one.Step,
			OptionsBy:   optionsBy,
			When:        newCondition(one.GetWhen()),
			Accept:      one.GetAccept(),
			Multiple:    one.GetIsMultiple(),
			Preview:     one.GetIsPreview(),
			OptionsFrom: one.GetOptionsFrom(),
			Generate:    one.GetGenerate(),
			Operations:  one.GetOperations(),
			Discover:    one.GetIsDiscover(),
		})
	}
	return out, nil
}

var errOptionShape = errors.New("options must be a list of values or of objects with a value")

func newSettingOptions(list *structpb.ListValue) (manifest.SettingOptions, error) {
	var options manifest.SettingOptions
	for _, item := range list.GetValues() {
		switch kind := item.GetKind().(type) {
		case *structpb.Value_StringValue:
			options = append(options, manifest.SettingOption{Value: kind.StringValue, Title: "", Detail: "", Dependencies: nil, When: ""})
		case *structpb.Value_StructValue:
			option, err := newSettingOption(kind.StructValue)
			if err != nil {
				return nil, err
			}
			options = append(options, option)
		default:
			return nil, errOptionShape
		}
	}
	return options, nil
}

func newSettingOption(object *structpb.Struct) (manifest.SettingOption, error) {
	data, err := json.Marshal(object.AsMap())
	// gomutants:disable-next-line BRANCH_IF reason="structpb.Struct map always marshals to JSON"
	if err != nil {
		return manifest.SettingOption{}, fmt.Errorf("%w: %w", errOptionShape, err)
	}
	var wire v1.ManifestSettingOption
	if err := protojson.Unmarshal(data, &wire); err != nil {
		return manifest.SettingOption{}, fmt.Errorf("%w: %w", errOptionShape, err)
	}
	return manifest.SettingOption{
		Value:        wire.GetValue(),
		Title:        wire.GetTitle(),
		Detail:       wire.GetDetail(),
		Dependencies: wire.GetDependencies(),
		When:         wire.GetWhen(),
	}, nil
}

func newOptionsBy(wire *v1.ManifestOptionsBy) (*manifest.OptionsBy, error) {
	if wire == nil {
		return nil, nil
	}
	options := make(map[string]manifest.SettingOptions, len(wire.GetOptions()))
	for value, list := range wire.GetOptions() {
		parsed, err := newSettingOptions(list)
		if err != nil {
			return nil, fmt.Errorf("options under %q: %w", value, err)
		}
		options[value] = parsed
	}
	return &manifest.OptionsBy{Setting: wire.GetSetting(), Options: options}, nil
}

func newSettingsViews(wire []*v1.ManifestSettingsView) []manifest.SettingsView {
	var out []manifest.SettingsView
	for _, one := range wire {
		out = append(out, manifest.SettingsView{ID: one.GetId(), Title: one.GetTitle(), Page: one.GetPage(), Tab: one.GetTab()})
	}
	return out
}

func newSettingsTabs(wire []*v1.ManifestSettingsTab) []manifest.SettingsTab {
	var out []manifest.SettingsTab
	for _, one := range wire {
		out = append(out, manifest.SettingsTab{ID: one.GetId(), Title: one.GetTitle()})
	}
	return out
}

func newSettingGroups(wire []*v1.ManifestSettingGroup) []manifest.SettingGroup {
	var out []manifest.SettingGroup
	for _, one := range wire {
		out = append(out, manifest.SettingGroup{ID: one.GetId(), Title: one.GetTitle()})
	}
	return out
}

func pruneUnknown(value any, message protoreflect.MessageDescriptor, path string, unknown []string) []string {
	object, ok := value.(map[string]any)
	if !ok {
		return unknown
	}
	for _, key := range slices.Sorted(maps.Keys(object)) {
		field := message.Fields().ByJSONName(key)
		if field == nil {
			delete(object, key)
			unknown = append(unknown, joinPath(path, key))
			continue
		}
		unknown = pruneField(object[key], field, joinPath(path, key), unknown)
	}
	return unknown
}

func joinPath(path, key string) string {
	if path == "" {
		return key
	}
	return path + "." + key
}

func pruneField(value any, field protoreflect.FieldDescriptor, path string, unknown []string) []string {
	switch {
	case field.IsMap():
		entries, ok := value.(map[string]any)
		if !ok {
			return unknown
		}
		for _, name := range slices.Sorted(maps.Keys(entries)) {
			unknown = pruneEntry(entries[name], field.MapValue(), joinPath(path, name), unknown)
		}
	case field.IsList():
		items, ok := value.([]any)
		if !ok {
			return unknown
		}
		for index, item := range items {
			unknown = pruneEntry(item, field, fmt.Sprintf("%s[%d]", path, index), unknown)
		}
	default:
		return pruneEntry(value, field, path, unknown)
	}
	return unknown
}

func pruneEntry(value any, field protoreflect.FieldDescriptor, path string, unknown []string) []string {
	message := field.Message()
	if message == nil {
		return unknown
	}
	if message.FullName() == listValueName {
		return pruneOptionList(value, path, unknown)
	}
	if message.ParentFile().Package() != "numen.v1" {
		return unknown
	}
	return pruneUnknown(value, message, path, unknown)
}

const listValueName protoreflect.FullName = "google.protobuf.ListValue"

func pruneOptionList(value any, path string, unknown []string) []string {
	items, ok := value.([]any)
	if !ok {
		return unknown
	}
	descriptor := (&v1.ManifestSettingOption{}).ProtoReflect().Descriptor()
	for index, item := range items {
		unknown = pruneUnknown(item, descriptor, fmt.Sprintf("%s[%d]", path, index), unknown)
	}
	return unknown
}

func newActivationEvents(wire []*v1.ManifestActivationEvent) []manifest.ActivationEvent {
	var out []manifest.ActivationEvent
	for _, one := range wire {
		out = append(out, manifest.ActivationEvent{Event: one.GetEvent(), When: one.GetWhen()})
	}
	return out
}
