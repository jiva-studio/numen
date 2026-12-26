package source

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jiva-studio/numen/libs/shared/pathscope"
)

// ErrPluginSourceUnavailable is a missing, changed or inaccessible plugin source.
var ErrPluginSourceUnavailable = errors.New("plugin source unavailable")

// ErrRunUnpublished is a run of a group that has no published source.
var ErrRunUnpublished = fmt.Errorf("the run has no published source: %w", ErrPluginSourceUnavailable)

// ErrCollectionDisabled is a collection whose plugin has turned it off.
var ErrCollectionDisabled = fmt.Errorf("the collection is turned off: %w", ErrPluginSourceUnavailable)

// PluginKey identifies one logical source inside a vault.
type PluginKey struct {
	Owner      string
	Collection string
	GroupID    string
	SourceID   string
}

// PluginText is the current text and display metadata returned by its owner.
type PluginText struct {
	Text      string
	Title     string
	Author    string
	WrittenAt time.Time
	Ordinal   int
	RunID     string
}

const pluginPrefix = "/plugin/"

// BuildPluginPath reserves an absolute path for the index key.
func BuildPluginPath(key PluginKey) (string, error) {
	if !isValidComponent(key.SourceID) || key.GroupID == "" {
		return "", ErrPluginSourceUnavailable
	}
	prefix, err := BuildPluginPrefix(key.Owner, key.Collection, key.GroupID)
	if err != nil {
		return "", err
	}
	return prefix + "/" + key.SourceID, nil
}

// BuildPluginPrefix identifies all sources of a group or, with no group, of the collection.
func BuildPluginPrefix(owner, collection, groupID string) (string, error) {
	prefix, err := BuildPluginOwnerPrefix(owner)
	if err != nil || !isValidComponent(collection) {
		return "", ErrPluginSourceUnavailable
	}
	prefix += "/" + collection
	if groupID == "" {
		return prefix, nil
	}
	if !isValidComponent(groupID) {
		return "", ErrPluginSourceUnavailable
	}
	return prefix + "/" + groupID, nil
}

// BuildPluginOwnerPrefix identifies all collections belonging to one plugin.
func BuildPluginOwnerPrefix(owner string) (string, error) {
	if !isValidComponent(owner) {
		return "", ErrPluginSourceUnavailable
	}
	return pluginPrefix + owner, nil
}

// ParsePluginPath accepts only complete, canonical plugin keys.
func ParsePluginPath(path string) (PluginKey, bool) {
	value, ok := strings.CutPrefix(path, pluginPrefix)
	if !ok {
		return PluginKey{}, false
	}
	parts := strings.Split(value, "/")
	if len(parts) != 4 {
		return PluginKey{}, false
	}
	key := PluginKey{Owner: parts[0], Collection: parts[1], GroupID: parts[2], SourceID: parts[3]}
	if !key.isValid() {
		return PluginKey{}, false
	}
	return key, true
}

func (key PluginKey) isValid() bool {
	return isValidComponent(key.Owner) && isValidComponent(key.Collection) &&
		isValidComponent(key.GroupID) && isValidComponent(key.SourceID)
}

func isValidComponent(value string) bool {
	if value == "" || pathscope.IsDotElement(value) {
		return false
	}
	for _, c := range value {
		if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' {
			continue
		}
		if !strings.ContainsRune("._-", c) {
			return false
		}
	}
	return true
}
