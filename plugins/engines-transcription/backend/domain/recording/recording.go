// Package recording knows which files are recordings the transcription decodes. It is pure: it reads no file.
package recording

import (
	"path"
	"slices"
	"strings"
)

// Format is a format the decoder reads: its name, its MIME type and the extensions the core's
// content type table gives that type.
type Format struct {
	Name        string
	ContentType string
	Extensions  []string
}

// ListFormats returns the formats the decoder reads.
func ListFormats() []Format {
	return []Format{
		{Name: "WAV", ContentType: "audio/vnd.wave", Extensions: []string{".wav"}},
		{Name: "MP3", ContentType: "audio/mpeg", Extensions: []string{".mp3", ".mpga"}},
		{Name: "FLAC", ContentType: "audio/flac", Extensions: []string{".flac"}},
		{Name: "M4A", ContentType: "audio/mp4", Extensions: []string{".f4a", ".m4a"}},
	}
}

// ListContentTypes returns the MIME types of the formats the decoder reads.
func ListContentTypes() []string {
	formats := ListFormats()
	types := make([]string, 0, len(formats))
	for _, format := range formats {
		types = append(types, format.ContentType)
	}
	return types
}

// JoinFormatNames names the formats the decoder reads in one phrase: "WAV, MP3, FLAC or M4A".
func JoinFormatNames() string {
	formats := ListFormats()
	names := make([]string, 0, len(formats))
	for _, format := range formats {
		names = append(names, format.Name)
	}
	last := len(names) - 1
	return strings.Join(names[:last], ", ") + " or " + names[last]
}

// IsRecording reports whether the extension of file names a format the decoder reads.
func IsRecording(file string) bool {
	extension := strings.ToLower(path.Ext(file))
	return slices.ContainsFunc(ListFormats(), func(format Format) bool {
		return slices.Contains(format.Extensions, extension)
	})
}
