package settings

import (
	_ "embed"
	"encoding/json"
	"slices"

	settingsdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/settings"
	themedomain "github.com/jiva-studio/numen/libs/core/kernel/domain/theme"
	"github.com/jiva-studio/numen/libs/core/kernel/port/connectionport"
	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
	"github.com/jiva-studio/numen/libs/plugin/catalog/manifestjson"
)

// appDeclaration is the settings of the owner app in the format of the settings of a manifest.
//
//go:embed app.json
var appDeclaration []byte

// The keys of the declaration that code reads by name. The declaration holds each one's type,
// bounds and default.
const (
	keyTheme                 = "appearance.theme"
	keyMode                  = "appearance.mode"
	keyLanguage              = "appearance.language"
	keyTabsPosition          = "appearance.tabsPosition"
	keyInterfaceScale        = "appearance.interfaceScale"
	keyTextScale             = "appearance.textScale"
	keySyncNaming            = "naming.syncTitleAndFilename"
	keyProfile               = "performance.profile"
	keyDevice                = "compute.device"
	keyDisableDmabufRenderer = "performance.disableDmabufRenderer"
	keyLogLevel              = "logging.level"
	keyCredentialsFile       = "keys.credentialsFile"
	keyVaultsFolder          = "vaults.folder"
	keyLaunchRules           = "launch.rules"
)

func listDetectedConnectionIDs(detected connectionport.DetectedConnections) []string {
	if detected == nil {
		return nil
	}
	var ids []string
	for _, one := range detected.ListDetected() {
		ids = append(ids, one.ID)
	}
	return ids
}

func listPendingDetections(types connectionport.Types, detected connectionport.DetectedConnections) []string {
	if types == nil || detected == nil {
		return nil
	}
	var ids []string
	for _, one := range types.ListTypes() {
		if detected.IsPending(one.GetID()) {
			ids = append(ids, one.GetID())
		}
	}
	return ids
}

// AddDetectedRegistries answers settingsdomain.RegistryDetectedConnections and settingsdomain.RegistryPendingDetections from the detection, and
// every other name from registries. A nil detection lists none.
func AddDetectedRegistries(registries settingsdomain.Registries, types connectionport.Types, detected connectionport.DetectedConnections) settingsdomain.Registries {
	return func(name string) ([]string, bool) {
		switch name {
		case settingsdomain.RegistryDetectedConnections:
			return listDetectedConnectionIDs(detected), true
		case settingsdomain.RegistryPendingDetections:
			return listPendingDetections(types, detected), true
		}
		return registries(name)
	}
}

// AddOtherTargetsRegistry answers settingsdomain.RegistryPluginsOfOtherTargets from list, and every other name from
// registries.
func AddOtherTargetsRegistry(registries settingsdomain.Registries, list func() []string) settingsdomain.Registries {
	return func(name string) ([]string, bool) {
		if name == settingsdomain.RegistryPluginsOfOtherTargets {
			return list(), true
		}
		return registries(name)
	}
}

// AddDetectedConnectionIDs adds to the values a window follows the ids of the connections the providers detected,
// under settingsdomain.DetectedConnectionsKey, so that the window reads the connections again when they change.
func AddDetectedConnectionIDs(values settingsdomain.Values, detected connectionport.DetectedConnections) {
	ids := listDetectedConnectionIDs(detected)
	if values == nil || len(ids) == 0 {
		return
	}
	if encoded, err := json.Marshal(ids); err == nil {
		values[settingsdomain.JoinPath([]string{settingsdomain.DetectedConnectionsKey})] = string(encoded)
	}
}

// AppDeclaration is the settings of the owner app as this build declares them, decoded once by NewAppDeclaration. It
// never changes, and what it returns is a copy.
type AppDeclaration struct {
	manifest manifest.Manifest
}

// NewAppDeclaration decodes the declaration. A composition root decodes it once, with its Files.
func NewAppDeclaration() *AppDeclaration {
	settings, groups, err := manifestjson.DecodeSettings(appDeclaration)
	if err != nil {
		return &AppDeclaration{}
	}
	data, err := manifestjson.DecodeVaultData(appDeclaration)
	if err != nil {
		return &AppDeclaration{}
	}
	return &AppDeclaration{manifest: manifest.Manifest{Settings: settings, SettingGroups: groups, VaultData: data}}
}

func replaceDefaults(d *AppDeclaration, defaults map[string]string) *AppDeclaration {
	declared := d.manifest.Settings.Clone()
	for i := range declared {
		if value := defaults[declared[i].Key]; value != "" {
			declared[i].Default = value
		}
	}
	return &AppDeclaration{manifest: manifest.Manifest{Settings: declared, SettingGroups: d.manifest.SettingGroups, VaultData: d.manifest.VaultData}}
}

// GetAppDeclaration returns the settings of the owner app, declared in the format of a manifest
// setting. A key is the path under the owner, joined by dots.
func (d *AppDeclaration) GetAppDeclaration() []manifest.Setting { return d.manifest.Settings.Clone() }

// GetAppSettingGroups returns the groups the settings of the owner app name, in the order their islands are drawn.
func (d *AppDeclaration) GetAppSettingGroups() []manifest.SettingGroup {
	return slices.Clone(d.manifest.SettingGroups)
}

// GetVaultData returns the data of a vault that the owner app declares.
func GetVaultData(d *AppDeclaration) manifest.VaultDataList {
	return slices.Clone(d.manifest.VaultData)
}

// GetInterfaceScaleBounds returns the allowed range of the scale of the interface.
func (d *AppDeclaration) GetInterfaceScaleBounds() settingsdomain.Bounds {
	return d.getBounds(keyInterfaceScale)
}

// GetTextScaleBounds returns the allowed range of the scale of the text.
func (d *AppDeclaration) GetTextScaleBounds() settingsdomain.Bounds { return d.getBounds(keyTextScale) }

func (d *AppDeclaration) find(key string) manifest.Setting {
	declared, _ := d.manifest.Settings.Get(key)
	return declared
}

func (d *AppDeclaration) getDefault(key string) any {
	return manifest.CloneSettingValue(d.find(key).Default)
}

func (d *AppDeclaration) getString(key string) string {
	if text, isText := d.find(key).Default.(string); isText {
		return text
	}
	return ""
}

func (d *AppDeclaration) getNumber(key string) float64 {
	if number, isNumber := d.find(key).Default.(float64); isNumber {
		return number
	}
	return 0
}

func (d *AppDeclaration) getBool(key string) bool {
	if isOn, isBool := d.find(key).Default.(bool); isBool {
		return isOn
	}
	return false
}

func (d *AppDeclaration) getBounds(key string) settingsdomain.Bounds {
	declared := d.find(key)
	var bounds settingsdomain.Bounds
	if declared.Min != nil {
		bounds.Min = *declared.Min
	}
	if declared.Max != nil {
		bounds.Max = *declared.Max
	}
	return bounds
}

// BuildThemeRegistry answers the registry of themes with the themes list returns, and every other registry
// as unknown.
func BuildThemeRegistry(list func() []themedomain.Theme) RegistryOptions {
	return func(name string) (manifest.SettingOptions, bool) {
		if name != settingsdomain.RegistryThemes {
			return nil, false
		}
		var options manifest.SettingOptions
		for _, one := range list() {
			options = append(options, manifest.SettingOption{Value: one.Name, Title: one.Title})
		}
		return options, true
	}
}

// GetNames returns the registries by the values their options hold.
func (r RegistryOptions) GetNames() settingsdomain.Registries {
	return func(name string) ([]string, bool) {
		options, found := r(name)
		names := make([]string, 0, len(options))
		for _, one := range options {
			names = append(names, one.Value)
		}
		return names, found
	}
}
