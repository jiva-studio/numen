package searchquery

import (
	"slices"
	"strings"

	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

// The kinds of a document the core names itself: a note, a file of the top-level media type audio, video
// or image, and any other file.
const (
	KindNote  = "note"
	KindAudio = "audio"
	KindVideo = "video"
	KindImage = "image"
	KindFile  = "file"
)

const applicationPrefix = "application/"

func listCoreKinds() []string {
	return []string{KindNote, KindAudio, KindVideo, KindImage, KindFile}
}

// ListKinds returns every kind a query may compare kind with: the core's own, then, sorted, the kind of each
// type of the top-level media type application that a reader declares.
func ListKinds(readerTypes []domain.ContentType) []string {
	var declared []string
	for _, t := range readerTypes {
		if kind, isKind := getReaderKind(t); isKind && !slices.Contains(declared, kind) {
			declared = append(declared, kind)
		}
	}
	slices.Sort(declared)
	return append(listCoreKinds(), declared...)
}

// getReaderKind returns the kind a declared type names: the subtype of an application type without its
// structured syntax suffix, as pdf of application/pdf and epub of application/epub+zip. A mask, a type of
// another top-level type and a subtype equal to a kind of the core name none.
func getReaderKind(t domain.ContentType) (string, bool) {
	subtype, isApplication := strings.CutPrefix(string(t), applicationPrefix)
	if !isApplication || t.IsMask() || t == domain.UnknownContentType {
		return "", false
	}
	kind, _, _ := strings.Cut(subtype, "+")
	return kind, kind != "" && !slices.Contains(listCoreKinds(), kind)
}

// GetKind returns the kind of a document from its source kind, its content type and the types the readers
// declare. An application type names a kind only while a reader declares it.
func GetKind(sourceKind domain.SourceKind, contentType domain.ContentType, readerTypes []domain.ContentType) string {
	if sourceKind == domain.KindNote {
		return KindNote
	}
	topLevel, _, _ := strings.Cut(string(contentType), "/")
	switch topLevel {
	case KindAudio, KindVideo, KindImage:
		return topLevel
	}
	if kind, isKind := getReaderKind(contentType); isKind && slices.Contains(readerTypes, contentType) {
		return kind
	}
	return KindFile
}

// GetSourceKind returns the source kind every document of the kind has.
func GetSourceKind(kind string) domain.SourceKind {
	if kind == KindNote {
		return domain.KindNote
	}
	return domain.KindFile
}
