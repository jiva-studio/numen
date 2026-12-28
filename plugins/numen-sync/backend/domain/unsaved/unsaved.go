// Package unsaved words the warning of files from the sync server that this computer could not save.
package unsaved

import "strings"

// Key is the prefix of the health item of the files of a vault the host could not write.
const Key = "unsaved-files"

// Text is the key of what the warning of files this computer cannot write says; its param count is their number.
const Text = "health.unsavedFiles"

// GetDetail names the paths, cut to at most limit bytes of valid UTF-8.
func GetDetail(paths []string, limit int) string {
	detail := strings.Join(paths, ", ")
	if len(detail) > limit {
		detail = strings.ToValidUTF8(detail[:limit], "")
	}
	return detail
}
