package settings

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
)

// launchSection is the settings section for the rules that set the environment of the application at
// its start. The file keeps the rules as JSON under Texts, by keyLaunchRules.
type launchSection struct {
	Rules json.RawMessage `json:"rules,omitempty"`
}

func newLaunch(texts Texts) *launchSection {
	if texts[keyLaunchRules] == "" {
		return nil
	}
	return &launchSection{Rules: json.RawMessage(texts[keyLaunchRules])}
}

// ReadLaunchRules reads launch.rules from the settings file at path, as JSON, without writing
// anything. A file that is not there, cannot be read or holds no rules gives none.
func ReadLaunchRules(path string) []byte {
	if _, err := os.Stat(path); errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	file, err := (&Store{files: NewFiles()}).ReadUncheckedAt(path)
	if err != nil || file.Texts[keyLaunchRules] == "" {
		return nil
	}
	return []byte(file.Texts[keyLaunchRules])
}
