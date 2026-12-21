// Package recording knows which files of a vault are recordings the Compute server transcribes. It is pure: it
// reads no file.
package recording

import (
	"path"
	"slices"
	"strings"
)

// Format is a format of a recording: its MIME type and the extensions the core's content type table gives that
// type.
type Format struct {
	ContentType string
	Extensions  []string
}

// ListFormats returns the audio formats of the core's content type table. The server takes each as it is.
func ListFormats() []Format {
	return []Format{
		{ContentType: "audio/vnd.wave", Extensions: []string{".wav"}},
		{ContentType: "audio/mpeg", Extensions: []string{".mp3", ".mpga"}},
		{ContentType: "audio/flac", Extensions: []string{".flac"}},
		{ContentType: "audio/mp4", Extensions: []string{".f4a", ".m4a"}},
		{ContentType: "audio/ogg", Extensions: []string{".oga", ".ogg", ".opus"}},
		{ContentType: "audio/aac", Extensions: []string{".aac"}},
		{ContentType: "audio/AMR", Extensions: []string{".amr"}},
	}
}

// GetContentType returns the MIME type of the recording at file, and false for a file that is no recording.
func GetContentType(file string) (string, bool) {
	extension := strings.ToLower(path.Ext(file))
	for _, format := range ListFormats() {
		if slices.Contains(format.Extensions, extension) {
			return format.ContentType, true
		}
	}
	return "", false
}

// IsRecording reports whether the extension of file names a format of ListFormats.
func IsRecording(file string) bool {
	_, isRecording := GetContentType(file)
	return isRecording
}

// JoinFormatNames names the formats of ListFormats by their first extensions, as "wav, mp3 or flac".
func JoinFormatNames() string {
	formats := ListFormats()
	names := make([]string, 0, len(formats))
	for _, format := range formats {
		names = append(names, strings.TrimPrefix(format.Extensions[0], "."))
	}
	last := len(names) - 1
	return strings.Join(names[:last], ", ") + " or " + names[last]
}
