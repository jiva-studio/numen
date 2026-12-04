package contenttype

import (
	"slices"
	"strings"

	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

// IsShownInline reports whether the window shows a file of the type rather than downloads it. A picture is
// shown, as a note shows pictures. A sound, a video or an application type is shown while a reader declares it,
// by the type or a mask of it, unless a browser runs it as a script or a page. A text type is never shown:
// a browser runs html, css and scripts under the window's origin.
func IsShownInline(t domain.ContentType, readerTypes []domain.ContentType) bool {
	topLevel, subtype, _ := strings.Cut(string(t), "/")
	switch {
	case topLevel == "image":
		return true
	case topLevel != "audio" && topLevel != "video" && topLevel != "application",
		strings.Contains(subtype, "script"), strings.Contains(subtype, "html"), IsMarkup(t):
		return false
	}
	return slices.ContainsFunc(readerTypes, func(declared domain.ContentType) bool { return declared.IsMatch(t) })
}

// IsMarkup reports whether a browser opens a file of the type as an XML document, which runs the scripts it
// holds, as an SVG picture opened on its own does.
func IsMarkup(t domain.ContentType) bool {
	_, subtype, _ := strings.Cut(string(t), "/")
	return subtype == "xml" || strings.HasSuffix(subtype, "+xml")
}
