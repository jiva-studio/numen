package settings

import settingsdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/settings"

// StoredSettings is the content of the settings file.
type StoredSettings interface {
	// GetValue returns the value in force at a path: the stored value, else the default its owner
	// declares. The first element of the path is the owner.
	GetValue(path ...string) (any, bool)
	// GetConnectionsJSON is the connections section as JSON, and empty where the file holds no connection.
	GetConnectionsJSON() (string, error)
}

// CheckedReader returns the settings in force: a value that no declaration accepts is left out. A
// file that is not there is read as the defaults and is not created.
type CheckedReader func() (StoredSettings, error)

// UncheckedReader returns the settings as the file holds them. A file that is not there is
// created with the defaults.
type UncheckedReader func() (StoredSettings, error)

// SettingsWriter puts each setting at its path in the file, leaves the rest of the file as it was, and
// returns the settings in force as JSON with the version, both of this write and of no other. A
// write that is persisted and whose answer cannot be made returns an error that wraps
// settingsdomain.ErrWrittenNotAnswered.
type SettingsWriter interface {
	WriteJSON(entries []settingsdomain.Setting) (content string, version uint64, err error)
}

// Defaults returns the settings of an unconfigured installation.
type Defaults func() StoredSettings

// SettingRefresher tells the readers of the setting changes to look at the file now.
type SettingRefresher interface {
	Refresh()
}

// ValueCodec converts the value of a setting between the JSON the settings hold it as and the value
// it stands for.
type ValueCodec interface {
	// Decode returns the value the JSON stands for, or the reason it is no JSON.
	Decode(json string) (any, error)
	// Encode returns the JSON of the value.
	Encode(value any) (string, error)
}
