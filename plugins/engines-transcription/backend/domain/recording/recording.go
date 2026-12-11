// Package recording knows which files are recordings the transcription decodes. It is pure: it reads no file.
package recording

import (
	"path"
	"strings"
)

// IsRecording reports whether the extension of file names a format the decoder reads: WAV, MP3 or FLAC.
func IsRecording(file string) bool {
	switch strings.ToLower(path.Ext(file)) {
	case ".flac", ".mp3", ".mpga", ".wav":
		return true
	}
	return false
}
