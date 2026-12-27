package manifest

import (
	"fmt"
	"maps"
	"runtime"
	"slices"
	"strconv"
)

// SettingOption is one value an enum setting can hold. Its When is a condition over the variables of
// when.json that the window evaluates; empty offers the option always.
type SettingOption struct {
	Value        string
	Title        string
	Detail       string
	Dependencies []string
	When         string
}

// GetTitle returns the title of the option, or its value where it has none.
func (o SettingOption) GetTitle() string {
	if o.Title != "" {
		return o.Title
	}
	return o.Value
}

// SettingOptions are the values an enum setting can hold, in the order they are offered.
type SettingOptions []SettingOption

func (o SettingOptions) Find(value string) (SettingOption, bool) {
	for _, one := range o {
		if one.Value == value {
			return one, true
		}
	}
	return SettingOption{}, false
}

// OptionsBy gives a setting its options from the value of another setting.
type OptionsBy struct {
	Setting string
	Options map[string]SettingOptions
}

// ListOptions returns the lists of options under each value of the other setting, in the order of the
// values. A nil OptionsBy lists none.
func (o *OptionsBy) ListOptions() []SettingOptions {
	if o == nil {
		return nil
	}
	lists := make([]SettingOptions, 0, len(o.Options))
	for _, key := range slices.Sorted(maps.Keys(o.Options)) {
		lists = append(lists, o.Options[key])
	}
	return lists
}

// HasOption reports whether an option of the value is listed under any value of the other setting.
func (o *OptionsBy) HasOption(value string) bool {
	// gomutants:disable-next-line BRANCH_IF reason="caller checks OptionsBy != nil"
	if o == nil {
		return false
	}
	for _, list := range o.Options {
		if _, ok := list.Find(value); ok {
			return true
		}
	}
	return false
}

// FactPlatform is the operating system of the host, darwin, linux or windows, which a condition may
// name in place of a setting, as the `app.platform` of the conditions of the window does.
const FactPlatform = "app.platform"

// GetFacts returns the names a condition may name in place of a setting, each with the values it holds.
func GetFacts() map[string][]string {
	return map[string][]string{FactPlatform: {"darwin", "linux", "windows"}}
}

// Condition holds while a setting, or a fact of Facts, holds one of the values listed.
type Condition struct {
	Setting string
	Is      []string
}

// Settings are the settings a plugin declares, in the order they are declared.
type Settings []Setting

// Get returns the setting of the key, and false where none is declared.
func (s Settings) Get(key string) (Setting, bool) {
	for _, one := range s {
		if one.Key == key {
			return one, true
		}
	}
	return Setting{}, false
}

// Clone returns a copy of the settings that shares nothing with them.
func (s Settings) Clone() Settings {
	cloned := slices.Clone(s)
	for i := range cloned {
		one := &cloned[i]
		one.Default = CloneSettingValue(one.Default)
		one.Options = one.Options.clone()
		one.Min, one.Max, one.Step = clonePointer(one.Min), clonePointer(one.Max), clonePointer(one.Step)
		if one.OptionsBy = clonePointer(one.OptionsBy); one.OptionsBy != nil {
			one.OptionsBy.Options = maps.Clone(one.OptionsBy.Options)
			for value, options := range one.OptionsBy.Options {
				one.OptionsBy.Options[value] = options.clone()
			}
		}
		if one.When = clonePointer(one.When); one.When != nil {
			one.When.Is = slices.Clone(one.When.Is)
		}
		one.Accept, one.Operations = slices.Clone(one.Accept), slices.Clone(one.Operations)
	}
	return cloned
}

func (o SettingOptions) clone() SettingOptions {
	cloned := slices.Clone(o)
	for i := range cloned {
		cloned[i].Dependencies = slices.Clone(cloned[i].Dependencies)
	}
	return cloned
}

func clonePointer[T any](value *T) *T {
	if value == nil {
		return nil
	}
	return new(*value)
}

// CloneSettingValue returns a copy of a value of a setting, with the lists and objects inside it.
func CloneSettingValue(value any) any {
	switch v := value.(type) {
	case []any:
		cloned := slices.Clone(v)
		for i := range cloned {
			cloned[i] = CloneSettingValue(cloned[i])
		}
		return cloned
	case map[string]any:
		cloned := maps.Clone(v)
		for key := range cloned {
			cloned[key] = CloneSettingValue(cloned[key])
		}
		return cloned
	}
	return value
}

// FormatSettingValue is the value as a condition and a list of options compare it.
func FormatSettingValue(value any) string {
	switch v := value.(type) {
	case nil:
		return ""
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64)
	}
	return fmt.Sprint(value)
}

// GetOptions returns the options of the setting under the values given.
func (s Settings) GetOptions(setting Setting, values map[string]any) SettingOptions {
	if setting.OptionsBy == nil {
		return setting.Options
	}
	return setting.OptionsBy.Options[FormatSettingValue(values[setting.OptionsBy.Setting])]
}

// Resolve returns the values in force from the values stored: each setting holds its stored value,
// else its default; a setting whose options follow another holds the first of its options where its
// value is not among them; a setting whose condition fails is left out. Values of keys the manifest
// does not declare are kept.
func (s Settings) Resolve(stored map[string]any) map[string]any {
	return s.ResolveOn(stored, runtime.GOOS)
}

// ResolveOn is Resolve on the platform given, which the conditions that name FactPlatform read.
func (s Settings) ResolveOn(stored map[string]any, platform string) map[string]any {
	values := maps.Clone(stored)
	if values == nil {
		values = map[string]any{}
	}
	for _, one := range s {
		if value, ok := s.resolveValue(one, values); ok {
			values[one.Key] = value
		} else {
			delete(values, one.Key)
		}
	}
	for _, one := range s {
		// gomutants:disable-next-line INTEGER_DECREMENT,INTEGER_INCREMENT reason="cycle detection bound exceeds any valid setting chain"
		if !s.isActive(one.When, values, platform, 0) {
			delete(values, one.Key)
		}
	}
	return values
}

func (s Settings) resolveValue(setting Setting, values map[string]any) (any, bool) {
	value, ok := values[setting.Key]
	if setting.OptionsBy == nil {
		if !ok && setting.Default != nil {
			return setting.Default, true
		}
		return value, ok
	}
	options := s.GetOptions(setting, values)
	// gomutants:disable-next-line EXPRESSION_REMOVE reason="nil value when not ok is rejected by isAcceptedOptionValue"
	if ok && isAcceptedOptionValue(options, value, setting.Type, setting.OptionsBy) {
		return value, true
	}
	if len(options) > 0 {
		return options[0].Value, true
	}
	if setting.Default != nil {
		return setting.Default, true
	}
	return nil, false
}

func isAcceptedOptionValue(options SettingOptions, value any, settingType string, by *OptionsBy) bool {
	if _, isOption := options.Find(FormatSettingValue(value)); isOption {
		return true
	}
	if settingType != SettingTypeString {
		return false
	}
	str, isStr := value.(string)
	return isStr && str != "" && !by.HasOption(str)
}

// IsShown reports whether the condition of the setting holds under the values in force that Resolve
// returned, and the conditions of the settings it reads.
func (s Settings) IsShown(setting Setting, resolved map[string]any) bool {
	return s.IsShownOn(setting, resolved, runtime.GOOS)
}

// IsShownOn takes the platform as runtime.GOOS names it (darwin, linux, windows), which a test passes to see another system.
func (s Settings) IsShownOn(setting Setting, resolved map[string]any, platform string) bool {
	// gomutants:disable-next-line INTEGER_DECREMENT,INTEGER_INCREMENT reason="cycle detection bound exceeds any valid setting chain"
	return s.isActive(setting.When, resolved, platform, 0)
}

func (s Settings) isActive(when *Condition, values map[string]any, platform string, depth int) bool {
	if when == nil {
		return true
	}
	if when.Setting == FactPlatform {
		return slices.Contains(when.Is, platform)
	}
	// gomutants:disable-next-line CONDITIONALS_BOUNDARY reason="cycle detection bound exceeds any valid setting chain"
	if depth > len(s) || !slices.Contains(when.Is, FormatSettingValue(values[when.Setting])) {
		return false
	}
	parent, ok := s.Get(when.Setting)
	// gomutants:disable-next-line INTEGER_INCREMENT reason="cycle detection bound exceeds any valid setting chain"
	return ok && s.isActive(parent.When, values, platform, depth+1)
}

// ListAllOptions returns the options of the setting and the lists of options it takes from another
// setting.
func (s Settings) ListAllOptions(setting Setting) []SettingOptions {
	return append([]SettingOptions{setting.Options}, setting.OptionsBy.ListOptions()...)
}

func (s Settings) getOptionalDependencies(values map[string]any) (optional, active map[string]bool) {
	optional, active = map[string]bool{}, map[string]bool{}
	for _, one := range s {
		for _, options := range s.ListAllOptions(one) {
			for _, option := range options {
				addAll(optional, option.Dependencies)
			}
		}
		value, ok := values[one.Key]
		// gomutants:disable-next-line INVERT_LOGICAL reason="Find returns false for empty string when ok is false"
		if option, isOption := s.GetOptions(one, values).Find(FormatSettingValue(value)); ok && isOption {
			addAll(active, option.Dependencies)
		}
	}
	return optional, active
}

func addAll(set map[string]bool, ids []string) {
	for _, id := range ids {
		set[id] = true
	}
}
