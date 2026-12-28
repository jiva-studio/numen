package devicelanguage

import (
	"context"
	"os/exec"
	"strings"
	"time"
)

const readTimeout = 2 * time.Second

// GetTag returns the first of the preferred languages of the person as a BCP-47 tag, empty where the system names none.
func GetTag() string {
	ctx, cancel := context.WithTimeout(context.Background(), readTimeout)
	defer cancel()
	listed, err := exec.CommandContext(ctx, "/usr/bin/defaults", "read", "-g", "AppleLanguages").Output()
	if err != nil {
		return ""
	}
	return getFirstLanguage(string(listed))
}

func getFirstLanguage(listed string) string {
	for line := range strings.Lines(listed) {
		if tag := strings.Trim(line, "\"(), \n"); tag != "" {
			return tag
		}
	}
	return ""
}
