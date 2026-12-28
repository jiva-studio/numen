package transcript

import (
	"strings"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
)

// TextKind labels the text versions that are transcripts, whichever plugin made them.
const TextKind domain.TextKind = "transcript"

// PartialExtension ends the file of a transcript whose job has not ended, in the common format of text versions.
const PartialExtension = ".partial.jsonl"

// HasWhole reports whether a whole transcript of any plugin is among the versions of a recording.
func HasWhole(versions []domain.TextVersion) bool {
	for _, version := range versions {
		if version.Kind == TextKind && !strings.HasSuffix(version.File, PartialExtension) {
			return true
		}
	}
	return false
}
