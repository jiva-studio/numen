package settings

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	settingsdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/settings"
	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
)

// Values reads the values of a settings file by owner and path.
type Values struct {
	file *File
}

func NewValues(file *File) Values { return Values{file: file} }

// GetOwner returns the values stored under an owner, the plugin id or OwnerApp.
func (v Values) GetOwner(owner string) map[string]any {
	if owner != settingsdomain.AppOwner {
		return maps.Clone(v.file.Plugins[owner])
	}
	content, err := v.file.MarshalJSON()
	if err != nil {
		return nil
	}
	var root map[string]any
	if err := json.Unmarshal(content, &root); err != nil {
		return nil
	}
	if app, isObject := root[settingsdomain.AppOwner].(map[string]any); isObject {
		return app
	}
	return nil
}

// GetValue returns the value in force at a path: the stored value, else the default its owner
// declares. The first element of the path is the owner.
func (v Values) GetValue(path ...string) (any, bool) {
	if len(path) < 2 {
		return nil, false
	}
	if value, found := lookupPath(v.GetOwner(path[0]), path[1:]); found && value != nil {
		return value, true
	}
	if path[0] == settingsdomain.AppOwner {
		if value := v.file.getDeclaration().getDefault(strings.Join(path[1:], ".")); value != nil {
			return value, true
		}
	}
	return nil, false
}

// GetConnectionsJSON is the connections section as JSON, and empty where the file holds no connection.
func (v Values) GetConnectionsJSON() (string, error) {
	if len(v.file.Connections) == 0 {
		return "", nil
	}
	return writeConnectionsJSON(v.file.Connections)
}

// Check leaves out of force what the declarations of the app and the plugins refuse. The bytes of the file on disk
// are not touched.
type Check struct {
	declared   settingsdomain.Declarations
	registries settingsdomain.Registries
}

// NewCheck checks against the declarations given. declared is nil where no plugin host runs: every value but an
// invalid connection then stands.
func NewCheck(declared settingsdomain.Declarations, registries settingsdomain.Registries) Check {
	return Check{declared: declared, registries: registries}
}

// DropInvalid leaves out of force each connection that connection.FilterValid rejects, and every stored value that
// settingsdomain.CheckValue refuses for the declarations: an undeclared key, a value of the wrong type or outside its
// bounds, a value that is no option, and an object of an owner that has no declaration. In a setting of type
// connections only the rows that fail are left out, and the rows beyond max, each with a notice. Each one adds a
// notice to the file and is applied nowhere. The settings of a plugin of another target are left out without a notice.
func (c Check) DropInvalid(f *File) {
	f.dropInvalidConnections()
	if c.declared == nil {
		return
	}
	declared := c.declared
	registries := withConnectionIDs(f.Connections, c.registries)
	dropInvalidAppRows(f, registries)
	f.dropInvalidApp(declared, registries)
	otherTargets, _ := registries(settingsdomain.RegistryPluginsOfOtherTargets)
	for _, id := range slices.Sorted(maps.Keys(f.Plugins)) {
		settings, found := declared(id)
		if !found {
			delete(f.Plugins, id)
			if slices.Contains(otherTargets, id) {
				continue
			}
			f.AddNotice("settings.pluginMissing", map[string]string{paramOwner: id}, nil)
			continue
		}
		f.dropInvalidRows(id, settings, registries)
		for _, key := range slices.Sorted(maps.Keys(f.Plugins[id])) {
			if err := settingsdomain.CheckValue(declared, registries, []string{id, key}, f.Plugins[id][key]); err != nil {
				delete(f.Plugins[id], key)
				f.addValueNotice(id+"."+key, err)
			}
		}
	}
}

func (f *File) dropInvalidApp(declared settingsdomain.Declarations, registries settingsdomain.Registries) {
	for _, one := range f.getDeclaration().manifest.Settings {
		path := settingsdomain.GetAppPath(one.Key)
		value, found := NewValues(f).GetValue(path...)
		if !found {
			continue
		}
		fallback := getFallback(one, registries)
		if value == one.Default {
			resetToFallback(f, one, fallback)
			continue
		}
		if err := settingsdomain.CheckValue(declared, registries, path, value); err != nil {
			f.resetApp(one)
			resetToFallback(f, one, fallback)
			option, isOption := errors.AsType[*settingsdomain.OptionError](err)
			if !isOption || one.Default == nil {
				f.addValueNotice(strings.Join(path, "."), err)
				continue
			}
			f.AddNotice("settings.defaultApplied", map[string]string{
				paramPath: strings.Join(path, "."), paramValue: option.Value, "registry": option.Registry, "default": fmt.Sprint(fallback),
			}, nil)
		}
	}
}

func resetToFallback(f *File, declared manifest.Setting, fallback any) {
	if fallback != declared.Default {
		f.Sections.reset(declared.Key, fallback)
	}
}

func getFallback(declared manifest.Setting, registries settingsdomain.Registries) any {
	fallback, isText := declared.Default.(string)
	if !isText || declared.OptionsFrom == "" || registries == nil {
		return declared.Default
	}
	options, _ := registries(declared.OptionsFrom)
	if len(options) == 0 || slices.Contains(options, fallback) {
		return declared.Default
	}
	return options[0]
}

func (f *File) resetApp(declared manifest.Setting) {
	declaration := f.getDeclaration()
	switch declared.Key {
	case keyTheme:
		f.Appearance.Theme = declaration.getString(keyTheme)
	case keyMode:
		f.Appearance.Mode = declaration.getString(keyMode)
	case keyLanguage:
		f.Texts.set(keyLanguage, declaration.getString(keyLanguage))
	case keyTabsPosition:
		f.Appearance.TabsPosition = declaration.getString(keyTabsPosition)
	case keyInterfaceScale:
		f.Appearance.InterfaceScale = declaration.getNumber(keyInterfaceScale)
	case keyTextScale:
		f.Appearance.TextScale = declaration.getNumber(keyTextScale)
	case keySyncNaming:
		f.Titles = declaration.createTitles()
	case keyProfile:
		f.Performance.Profile = declaration.getString(keyProfile)
	case keyDevice:
		f.Texts.set(keyDevice, declaration.getString(keyDevice))
	default:
		f.Sections.reset(declared.Key, declaration.getDefault(declared.Key))
		f.Search.reset(declared.Key, declaration.getNumber(declared.Key))
	}
}

// RegistryOptions lists the options a registry offers to the settings that draw on it, and false for
// a registry that is not known.
type RegistryOptions func(name string) (manifest.SettingOptions, bool)

func (r RegistryOptions) ListRegistryOptions(name string) (manifest.SettingOptions, bool) {
	return r(name)
}

// GetProviderSettings returns the sections of the app that choose a provider, with their values in force.
func (v Values) GetProviderSettings() settingsdomain.ProviderSettings {
	declared := v.file.getDeclaration().manifest.Settings
	providers := settingsdomain.ProviderSettings{}
	for _, one := range declared {
		if section, name, _ := strings.Cut(one.Key, "."); name == settingsdomain.ProviderName {
			providers[section] = map[string]any{}
		}
	}
	for _, one := range declared {
		section, name, _ := strings.Cut(one.Key, ".")
		values, isProvider := providers[section]
		if value, found := v.GetValue(settingsdomain.GetAppPath(one.Key)...); isProvider && found {
			values[name] = value
		}
	}
	return providers
}
