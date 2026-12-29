package transcript

import "github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"

// TextKind labels the text versions that are transcripts, whichever plugin made them.
const TextKind domain.TextKind = "transcript"

// HasWhole reports whether a whole transcript of any plugin is among the versions of a recording.
func HasWhole(versions []domain.TextVersion) bool {
	for _, version := range versions {
		if version.Kind == TextKind && !version.IsPartial {
			return true
		}
	}
	return false
}
