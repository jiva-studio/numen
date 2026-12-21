// Package unsaved words the warning of files from the sync server that this computer could not save.
package unsaved

import (
	"fmt"
	"strings"
)

// Key is the prefix of the health item of the files of a vault the host could not write.
const Key = "unsaved-files"

// GetText is what the warning of files this computer cannot write says.
func GetText(count int) string {
	if count == 1 {
		return "1 file from the sync server could not be saved on this computer"
	}
	return fmt.Sprintf("%d files from the sync server could not be saved on this computer", count)
}

// GetDetail names the paths, cut to at most limit bytes of valid UTF-8.
func GetDetail(paths []string, limit int) string {
	detail := strings.Join(paths, ", ")
	if len(detail) > limit {
		detail = strings.ToValidUTF8(detail[:limit], "")
	}
	return detail
}
