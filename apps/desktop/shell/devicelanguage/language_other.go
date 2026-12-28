//go:build !windows && !darwin

package devicelanguage

import (
	"os"
	"strings"
)

// GetTag returns the language of the messages of the system as a BCP-47 tag, empty where the system names none.
func GetTag() string {
	for _, name := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		if locale := os.Getenv(name); locale != "" {
			tag, _, _ := strings.Cut(locale, ".")
			tag, _, _ = strings.Cut(tag, "@")
			return strings.ReplaceAll(tag, "_", "-")
		}
	}
	return ""
}
