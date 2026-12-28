package settings

import (
	"cmp"
	"slices"
	"strings"

	"golang.org/x/text/language"
	"golang.org/x/text/language/display"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/connection"
	settingsdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/settings"
	"github.com/jiva-studio/numen/libs/core/kernel/port/connectionport"
	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
)

// BuildProviderRegistry answers settingsdomain.RegistryProviders with the plugins whose connection types serve the
// operation, each by its id and the title of the type, and settingsdomain.RegistryLanguages with the languages those
// types declare. A registry without an option is unknown, as is every other name.
func BuildProviderRegistry(types connectionport.Types) RegistryOptions {
	return func(name string) (manifest.SettingOptions, bool) {
		if types == nil {
			return nil, false
		}
		var options manifest.SettingOptions
		if operation, isProviders := strings.CutPrefix(name, settingsdomain.RegistryProviders); isProviders {
			options = listProviderOptions(listServingTypes(types, operation))
		}
		if operation, isLanguages := strings.CutPrefix(name, settingsdomain.RegistryLanguages); isLanguages {
			options = listLanguageOptions(listServingTypes(types, operation))
		}
		return options, len(options) > 0
	}
}

// AddFallback returns the registry that answers what r does not know from next.
func (r RegistryOptions) AddFallback(next RegistryOptions) RegistryOptions {
	return func(name string) (manifest.SettingOptions, bool) {
		if options, found := r(name); found {
			return options, true
		}
		return next(name)
	}
}

func listServingTypes(types connectionport.Types, operation string) []connection.Type {
	return slices.DeleteFunc(slices.Clone(types.ListTypes()), func(one connection.Type) bool { return !one.Declaration.HasOperation(operation) })
}

func listProviderOptions(types []connection.Type) manifest.SettingOptions {
	var options manifest.SettingOptions
	for _, one := range types {
		if _, isListed := options.Find(one.PluginID); !isListed {
			options = append(options, manifest.SettingOption{Value: one.PluginID, Title: one.Declaration.Title})
		}
	}
	return options
}

func listLanguageOptions(types []connection.Type) manifest.SettingOptions {
	var options manifest.SettingOptions
	for _, one := range types {
		for _, tag := range one.Declaration.Languages {
			if _, isListed := options.Find(tag); !isListed {
				options = append(options, manifest.SettingOption{Value: tag, Title: getLanguageTitle(tag)})
			}
		}
	}
	slices.SortFunc(options, func(a, b manifest.SettingOption) int { return cmp.Compare(a.Title, b.Title) })
	return options
}

func getLanguageTitle(tag string) string {
	return cmp.Or(display.English.Tags().Name(language.Make(tag)), tag)
}
