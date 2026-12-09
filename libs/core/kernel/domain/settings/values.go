package settings

import "strings"

// AppOwner is the owner of the settings of the shell. Every other first-level key of the file
// other than the version is the id of a plugin.
const AppOwner = "app"

// HostFieldEnabled is the field of the object of a plugin that the host keeps. A plugin that has no
// stored value for it is enabled, unless its manifest keeps it off by default.
const HostFieldEnabled = "enabled"

// HostFieldKept is the field of the object of a plugin that holds whether the host keeps its persistent backend running.
// The plugin sets it through KeepProcess; a plugin that has no stored value for it is kept until it
// answers, and only a stored false keeps its backend from starting with the application.
const HostFieldKept = "kept"

// HostFieldDiscover is the field of the object of a plugin that holds, by the key of each setting of rows that
// declares discover, whether it uses every connection that serves its operations while it holds no row.
const HostFieldDiscover = "discover"

// ConnectionsKey is the first-level key of the connections section.
const ConnectionsKey = "connections"

// DetectedConnectionsKey is the first-level key, in the values a window follows and in no file, whose value
// lists the ids of the connections the providers detected, so that a window reads the connections again when
// they change.
const DetectedConnectionsKey = "detectedConnections"

// Values is the value in force of every declared setting as JSON, by its path joined with
// JoinPath. A setting with neither a stored value nor a default is left out.
type Values map[string]string

const pathSeparator = "\x00"

// JoinPath is the key of a setting in Values.
func JoinPath(path []string) string { return strings.Join(path, pathSeparator) }

// SplitPath is the path a key of Values stands for.
func SplitPath(key string) []string { return strings.Split(key, pathSeparator) }

// IsPluginSetting reports whether path names a setting of a plugin: its owner and its key.
func IsPluginSetting(path []string) bool {
	return len(path) == 2 && path[0] != AppOwner
}

// Snapshot is the checked settings as JSON and the version of the state read.
type Snapshot struct {
	Content string
	Version uint64
}

// StoredSettings is the content of the settings file.
type StoredSettings interface {
	// GetValue returns the value in force at a path: the stored value, else the default its owner
	// declares. The first element of the path is the owner.
	GetValue(path ...string) (any, bool)
	// GetConnectionsJSON is the connections section as JSON, and empty where the file holds no connection.
	GetConnectionsJSON() (string, error)
}

// IsAppOwner reports whether owner is the shell and not a plugin.
func IsAppOwner(owner string) bool { return owner == AppOwner }

// IsAppPath reports whether path is under the shell: its first element is the owner.
func IsAppPath(path []string) bool { return len(path) > 0 && IsAppOwner(path[0]) }

// GetAppPath returns the path of a setting of the shell from its declared key, the key split at its dots under
// AppOwner.
func GetAppPath(key string) []string {
	return append([]string{AppOwner}, strings.Split(key, ".")...)
}
