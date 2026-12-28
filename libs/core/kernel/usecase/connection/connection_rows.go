package connection

import (
	"fmt"
	"maps"
	"slices"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/connection"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	settingsdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/settings"
	"github.com/jiva-studio/numen/libs/core/kernel/port/connectionport"
	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
)

// appName is the name a use of the rows of the shell is listed under.
const appName = "Numen"

// ValueCodec converts the values of settings to and from JSON.
type ValueCodec interface {
	Decode(text string) (any, error)
	Encode(value any) (string, error)
}

// ConnectionRowsSource is what the rows of the plugins and the shell are read from and written to.
// Detected gives the connections the providers detected, which a row names as it names a stored one.
// ListPlugins lists the plugins with the value in force of each setting. ReadStored reads the stored
// setting values by owner and key. GetProvider returns the plugin the person chose for an operation of the shell, empty
// where there is no choice; it is optional. Write is the path every write of a setting takes.
type ConnectionRowsSource struct {
	Connections Repository
	Detected    connectionport.DetectedConnections
	ListPlugins func() []plugin.Info
	Declared    settingsdomain.Declarations
	ReadStored  func() (map[string]map[string]any, error)
	GetProvider func(operation string) (string, error)
	Write       func(entries []settingsdomain.Setting) error
	Codec       ValueCodec
}

// ConnectionRows reads and changes the settings of type connections of the plugins and the shell.
// A stored row holds the connection under its key, and every other string of the row is an option of the row.
type ConnectionRows struct{ source ConnectionRowsSource }

// NewConnectionRows returns the rows of the plugins and the shell in the source.
func NewConnectionRows(source ConnectionRowsSource) *ConnectionRows {
	return &ConnectionRows{source: source}
}

// ReadRowSetting returns the setting of rows of the plugin that is used for the operation: its rows in force in the
// order the person set, and whether it discovers. A plugin with no such setting, and a setting that is not
// shown, has no row and does not discover. A row that names a connection that does not exist is left out; a
// row that names a connection detected for a type whose provider has not answered yet is kept. The setting of
// the shell uses the detected connections while it is not set; set to an empty list, it uses none. For an operation
// the shell declares no setting for, it uses the detected connections, those of the chosen provider first.
func (r *ConnectionRows) ReadRowSetting(pluginID, operation string) (connection.RowSetting, error) {
	if settingsdomain.IsAppOwner(pluginID) {
		return readAppRowSetting(r.source, operation)
	}
	for _, info := range r.source.ListPlugins() {
		if info.ID != pluginID {
			continue
		}
		for _, one := range info.Settings {
			if one.Type == manifest.SettingTypeConnections && slices.Contains(one.Operations, operation) {
				if !one.IsShown {
					return connection.RowSetting{}, nil
				}
				rows, err := filterExistingRows(r.source, parseRowsJSON(r.source.Codec, one.ValueJSON))
				return connection.RowSetting{Rows: rows, IsDiscovering: one.IsDiscovering}, err
			}
		}
		return connection.RowSetting{}, nil
	}
	return connection.RowSetting{}, nil
}

// ListPlugins returns the plugins in force, in the order of the plugin ids.
func (r *ConnectionRows) ListPlugins() []plugin.Info {
	return r.source.ListPlugins()
}

// ListUses returns the settings of rows in force that name the connection, once for each plugin and
// setting, in the order of the plugin ids.
func (r *ConnectionRows) ListUses(connectionID string) ([]connection.Use, error) {
	uses, err := listAppUses(r.source, connectionID)
	if err != nil {
		return nil, err
	}
	for _, info := range r.source.ListPlugins() {
		for _, one := range info.Settings {
			if one.Type != manifest.SettingTypeConnections || !one.IsShown || !hasConnection(parseRowsJSON(r.source.Codec, one.ValueJSON), connectionID) {
				continue
			}
			uses = append(uses, connection.Use{PluginID: info.ID, PluginName: info.Name, Operations: one.Operations})
		}
	}
	return uses, nil
}

// RemoveRows writes each setting of rows of the stored file without the rows that name the
// connection, through the path every write of a setting takes. A setting that is not shown, and a
// setting whose rows are left out of force, is reached through the stored file. A setting of the shell
// left with no row is written as null, which leaves it not set.
func (r *ConnectionRows) RemoveRows(connectionID string) error {
	stored, err := readStoredRows(r.source)
	if err != nil {
		return err
	}
	entries, err := listEntriesWithout(r.source, stored, connectionID)
	if err != nil {
		return err
	}
	if len(entries) == 0 {
		return nil
	}
	return r.source.Write(entries)
}

func readAppRowSetting(source ConnectionRowsSource, operation string) (connection.RowSetting, error) {
	setting, isFound := findAppRowSetting(source.Declared, operation)
	if !isFound {
		provider, err := readProvider(source, operation)
		return connection.RowSetting{IsDetectedOnly: true, Provider: provider}, err
	}
	stored, err := readStoredRows(source)
	if err != nil {
		return connection.RowSetting{}, err
	}
	value := stored[settingsdomain.AppOwner][setting.Key]
	rows, err := filterExistingRows(source, parseRowsSlice(value))
	return connection.RowSetting{Rows: rows, IsDetectedOnly: !isEmptyList(value)}, err
}

func readProvider(source ConnectionRowsSource, operation string) (string, error) {
	if source.GetProvider == nil {
		return "", nil
	}
	return source.GetProvider(operation)
}

func isEmptyList(value any) bool {
	list, isList := value.([]any)
	return isList && len(list) == 0
}

func findAppRowSetting(declared settingsdomain.Declarations, operation string) (manifest.Setting, bool) {
	for _, one := range listDeclaredRows(declared, settingsdomain.AppOwner) {
		if one.Type == manifest.SettingTypeConnections && slices.Contains(one.Operations, operation) {
			return one, true
		}
	}
	return manifest.Setting{}, false
}

func listAppUses(source ConnectionRowsSource, connectionID string) ([]connection.Use, error) {
	declared := listDeclaredRows(source.Declared, settingsdomain.AppOwner)
	if len(declared) == 0 {
		return nil, nil
	}
	stored, err := readStoredRows(source)
	if err != nil {
		return nil, err
	}
	var uses []connection.Use
	for _, one := range declared {
		if one.Type != manifest.SettingTypeConnections {
			continue
		}
		if hasConnection(parseRowsSlice(stored[settingsdomain.AppOwner][one.Key]), connectionID) {
			uses = append(uses, connection.Use{
				PluginID: settingsdomain.AppOwner, PluginName: appName, Operations: one.Operations,
			})
		}
	}
	return uses, nil
}

func filterExistingRows(source ConnectionRowsSource, rows []connection.Row) ([]connection.Row, error) {
	if len(rows) == 0 {
		return nil, nil
	}
	connections, err := source.Connections.ListConnections()
	if err != nil {
		return nil, err
	}
	exists := make(map[string]bool, len(connections))
	for _, one := range append(connections, source.Detected.ListDetected()...) {
		exists[one.ID] = true
	}
	return slices.DeleteFunc(rows, func(row connection.Row) bool {
		return !exists[row.ConnectionID] && !isPendingConnection(source.Detected, row.ConnectionID)
	}), nil
}

func isPendingConnection(detected connectionport.DetectedConnections, connectionID string) bool {
	typeID, _, isDetected := connection.SplitDetectedID(connectionID)
	return isDetected && detected.IsPending(typeID)
}

func parseRowsJSON(codec ValueCodec, valueJSON string) []connection.Row {
	if valueJSON == "" || codec == nil {
		return nil
	}
	decoded, err := codec.Decode(valueJSON)
	if err != nil {
		return nil
	}
	return parseRowsSlice(decoded)
}

func parseRowsSlice(raw any) []connection.Row {
	list, isList := raw.([]any)
	if !isList {
		return nil
	}
	rows := make([]connection.Row, 0, len(list))
	for _, item := range list {
		if item == nil {
			rows = append(rows, connection.Row{Options: map[string]string{}})
			continue
		}
		object, isObject := item.(map[string]any)
		if !isObject {
			return nil
		}
		rows = append(rows, parseRowObject(object))
	}
	return rows
}

func parseRowObject(object map[string]any) connection.Row {
	row := connection.Row{Options: map[string]string{}}
	for key, value := range object {
		text, isText := value.(string)
		switch {
		case !isText:
		case key == settingsdomain.RowConnectionKey:
			row.ConnectionID = text
		default:
			row.Options[key] = text
		}
	}
	return row
}

func hasConnection(rows []connection.Row, connectionID string) bool {
	return slices.ContainsFunc(rows, func(row connection.Row) bool { return row.ConnectionID == connectionID })
}

func listEntriesWithout(source ConnectionRowsSource, stored map[string]map[string]any, connectionID string) ([]settingsdomain.Setting, error) {
	entries, err := listOwnerEntriesWithout(source, stored, settingsdomain.AppOwner, connectionID, settingsdomain.GetAppPath)
	if err != nil {
		return nil, err
	}
	for _, owner := range slices.Sorted(maps.Keys(stored)) {
		if settingsdomain.IsAppOwner(owner) {
			continue
		}
		pluginEntries, err := listOwnerEntriesWithout(source, stored, owner, connectionID, func(key string) []string {
			return []string{owner, key}
		})
		if err != nil {
			return nil, err
		}
		entries = append(entries, pluginEntries...)
	}
	return entries, nil
}

func listOwnerEntriesWithout(
	source ConnectionRowsSource, stored map[string]map[string]any, owner, connectionID string, getPath func(key string) []string,
) ([]settingsdomain.Setting, error) {
	var entries []settingsdomain.Setting
	for _, one := range listDeclaredRows(source.Declared, owner) {
		if one.Type != manifest.SettingTypeConnections {
			continue
		}
		entry, isChanged, err := removeRowsOf(source.Codec, stored, owner, one.Key, getPath(one.Key), connectionID)
		if err != nil {
			return nil, err
		}
		if isChanged {
			entries = append(entries, entry)
		}
	}
	return entries, nil
}

func removeRowsOf(
	codec ValueCodec, stored map[string]map[string]any, owner, key string, path []string, connectionID string,
) (settingsdomain.Setting, bool, error) {
	list, isList := stored[owner][key].([]any)
	if !isList {
		return settingsdomain.Setting{}, false, nil
	}
	remainder := make([]any, 0, len(list))
	for _, row := range list {
		if object, isObject := row.(map[string]any); isObject && object[settingsdomain.RowConnectionKey] == connectionID {
			continue
		}
		remainder = append(remainder, row)
	}
	if len(remainder) == len(list) {
		return settingsdomain.Setting{}, false, nil
	}
	var written any = remainder
	if len(remainder) == 0 && settingsdomain.IsAppOwner(owner) {
		written = nil
	}
	encoded, err := codec.Encode(written)
	if err != nil {
		return settingsdomain.Setting{}, false, fmt.Errorf("encode the rows of %s.%s: %w", owner, key, err)
	}
	return settingsdomain.Setting{Path: path, JSON: encoded}, true, nil
}

func readStoredRows(source ConnectionRowsSource) (map[string]map[string]any, error) {
	if source.ReadStored == nil {
		return nil, nil
	}
	return source.ReadStored()
}

func listDeclaredRows(declared settingsdomain.Declarations, owner string) []manifest.Setting {
	if declared == nil {
		return nil
	}
	found, isFound := declared(owner)
	if !isFound {
		return nil
	}
	return found
}
