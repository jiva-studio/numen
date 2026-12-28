package settings

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/connection"
	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
)

// RowConnectionKey is the key of the connection in a row of the value of a setting of rows. Every other key
// of a row is a row field of the type of the connection, held as a string.
const RowConnectionKey = "connection"

// rowIdentity is the connection and the options of a row, written in the order of their keys.
type rowIdentity struct{ connection, options string }

// ErrRepeatedRow is a row whose connection and options are those of a row before it.
var ErrRepeatedRow = errors.New("the connection and its options are in a row before")

// RowIssue is a row of a setting of rows that is left out: its place in the list, from 1, and why. The reason of a
// row beyond max is a *RangeError.
type RowIssue struct {
	Index  int
	Reason error
}

func checkRows(declared manifest.Setting, registries Registries, value any) error {
	list, isList := value.([]any)
	if !isList {
		return fmt.Errorf("%w: expected a list of rows", ErrWrongType)
	}
	if declared.Max != nil && float64(len(list)) > *declared.Max {
		return fmt.Errorf("%d rows are %w 0..%v", len(list), ErrOutOfRange, *declared.Max)
	}
	known, isListed := readKnownConnections(registries)
	pairs := map[rowIdentity]bool{}
	for index, row := range list {
		identity, err := readRow(row, known, isListed)
		if err != nil {
			return fmt.Errorf("row %d: %w", index+1, err)
		}
		if pairs[identity] {
			return fmt.Errorf("row %d: %w: %w", index+1, ErrWrongType, ErrRepeatedRow)
		}
		pairs[identity] = true
	}
	return nil
}

// FilterRows returns the rows of the list that the setting of rows takes, in list order, and an issue for
// each other row: a row CheckValue refuses, a row whose connection and options are in a row before, and
// each row beyond max.
func FilterRows(declared manifest.Setting, registries Registries, list []any) ([]any, []RowIssue) {
	known, isListed := readKnownConnections(registries)
	remainder := make([]any, 0, len(list))
	var issues []RowIssue
	pairs := map[rowIdentity]bool{}
	for index, row := range list {
		identity, reason := readRow(row, known, isListed)
		switch {
		case reason != nil:
		case pairs[identity]:
			reason = ErrRepeatedRow
		case declared.Max != nil && float64(len(remainder)) >= *declared.Max:
			reason = &RangeError{Number: fmt.Sprint(len(remainder) + 1), Min: "0", Max: fmt.Sprint(*declared.Max)}
		}
		if reason != nil {
			issues = append(issues, RowIssue{Index: index + 1, Reason: reason})
			continue
		}
		pairs[identity] = true
		remainder = append(remainder, row)
	}
	return remainder, issues
}

// knownConnections is what a row may name: a connection of ids, or a connection detected for a type of
// pendingTypes or by a plugin of otherTargets, which this application cannot list.
type knownConnections struct{ ids, pendingTypes, otherTargets []string }

func (k knownConnections) has(id string) bool {
	if slices.Contains(k.ids, id) {
		return true
	}
	typeID, _, isDetected := connection.SplitDetectedID(id)
	if !isDetected {
		return false
	}
	pluginID, _, _ := manifest.SplitConnectionTypeID(typeID)
	return slices.Contains(k.pendingTypes, typeID) || slices.Contains(k.otherTargets, pluginID)
}

func readKnownConnections(registries Registries) (knownConnections, bool) {
	if registries == nil {
		return knownConnections{}, false
	}
	stored, isFound := registries(RegistryConnections)
	if !isFound {
		return knownConnections{}, false
	}
	detected, _ := registries(RegistryDetectedConnections)
	pending, _ := registries(RegistryPendingDetections)
	otherTargets, _ := registries(RegistryPluginsOfOtherTargets)
	return knownConnections{ids: slices.Concat(stored, detected), pendingTypes: pending, otherTargets: otherTargets}, true
}

func readRow(row any, known knownConnections, isListed bool) (rowIdentity, error) {
	object, isObject := row.(map[string]any)
	if !isObject {
		return rowIdentity{}, fmt.Errorf("%w: expected an object", ErrWrongType)
	}
	connectionID, err := readRowText(object, RowConnectionKey, true)
	if err != nil {
		return rowIdentity{}, err
	}
	var options strings.Builder
	for _, key := range slices.Sorted(maps.Keys(object)) {
		if key == RowConnectionKey {
			continue
		}
		text, err := readRowText(object, key, false)
		if err != nil {
			return rowIdentity{}, err
		}
		fmt.Fprintf(&options, "%q=%q;", key, text)
	}
	if isListed && !known.has(connectionID) {
		return rowIdentity{}, &OptionError{Value: connectionID, Registry: RegistryConnections}
	}
	return rowIdentity{connection: connectionID, options: options.String()}, nil
}

func readRowText(object map[string]any, key string, isRequired bool) (string, error) {
	value, isSet := object[key]
	if !isSet {
		if isRequired {
			return "", fmt.Errorf("%w: %s is missing", ErrWrongType, key)
		}
		return "", nil
	}
	text, isText := value.(string)
	if !isText {
		return "", fmt.Errorf("%w: %s is no string", ErrWrongType, key)
	}
	if isRequired && text == "" {
		return "", fmt.Errorf("%w: %s is empty", ErrWrongType, key)
	}
	return text, nil
}

// ErrNotDiscoverable is ErrUndeclared for a key of discover that names no setting of rows with connections to discover.
var ErrNotDiscoverable = fmt.Errorf("%w that discovers connections", ErrUndeclared)

func checkDiscover(settings []manifest.Setting, value any) error {
	if value == nil {
		return nil
	}
	choices, isObject := value.(map[string]any)
	if !isObject {
		return fmt.Errorf("%w: expected an object of true or false by the key of a setting of rows", ErrWrongType)
	}
	for _, key := range slices.Sorted(maps.Keys(choices)) {
		isDiscoverable := slices.ContainsFunc(settings, func(one manifest.Setting) bool {
			return one.Key == key && one.Type == manifest.SettingTypeConnections && one.Discover
		})
		if !isDiscoverable {
			return fmt.Errorf("%s: %w", key, ErrNotDiscoverable)
		}
		if _, isBool := choices[key].(bool); !isBool {
			return fmt.Errorf("%s: %w: expected true or false", key, ErrWrongType)
		}
	}
	return nil
}
