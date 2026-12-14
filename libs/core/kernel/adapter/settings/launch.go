package settings

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
)

// Launch is the settings section for the rules that set the environment of the application at its start.
type Launch struct {
	Rules []any `json:"rules,omitempty"`
}

func (l Launch) isEmpty() bool { return l.Rules == nil }

// ReadLaunchRules reads launch.rules from the settings file at path, as JSON, without writing
// anything. A file that is not there, cannot be read or holds no rules gives none.
func ReadLaunchRules(path string) []byte {
	if _, err := os.Stat(path); errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	file, err := (&Store{files: NewFiles()}).ReadUncheckedAt(path)
	if err != nil || file.Launch.isEmpty() {
		return nil
	}
	rules, err := json.Marshal(file.Launch.Rules)
	if err != nil {
		return nil
	}
	return rules
}

// inFile is the section as the file lays it out: none when it holds no rules.
func (l Launch) inFile() *Launch {
	if l.isEmpty() {
		return nil
	}
	return &l
}
