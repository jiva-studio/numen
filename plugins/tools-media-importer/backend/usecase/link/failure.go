package link

import (
	"errors"
	"fmt"
	"strconv"

	"github.com/jiva-studio/numen/plugins/tools-media-importer/backend/domain/address"
	"github.com/jiva-studio/numen/plugins/tools-media-importer/backend/domain/fetch"
)

// PathTakenError is a file at the path of the link note of an address that is not that note.
type PathTakenError struct {
	Path    string
	Address address.URL
}

func (e *PathTakenError) Error() string {
	return fmt.Sprintf("%s already exists and is not the link note of %s", e.Path, e.Address)
}

// extensionError is a copy in a file no window plays.
type extensionError struct {
	extension string
}

func (e *extensionError) Error() string {
	return fmt.Sprintf("a copy in a %q file is not played", e.extension)
}

func describeFailure(err error) (key string, params map[string]string, isKnown bool) {
	if untrusted, isUntrusted := errors.AsType[*fetch.CertificateError](err); isUntrusted {
		return "error.untrustedCertificate", map[string]string{"error": untrusted.Err.Error()}, true
	}
	if unplayable, isUnplayable := errors.AsType[*extensionError](err); isUnplayable {
		return "error.notPlayed", map[string]string{"extension": unplayable.extension}, true
	}
	if large, isLarge := errors.AsType[*fetch.SizeError](err); isLarge {
		return "error.tooLargeBytes", map[string]string{"bytes": strconv.FormatInt(large.Bytes, 10)}, true
	}
	printed, isPrinted := errors.AsType[*fetch.OutputError](err)
	switch {
	case isPrinted && errors.Is(printed.Reason, ErrTooLarge):
		return "error.tooLargeOutput", map[string]string{"output": printed.Output}, true
	case isPrinted:
		return "error.nothingPublishedOutput", map[string]string{"output": printed.Output}, true
	case errors.Is(err, ErrTooLarge):
		return "error.tooLarge", nil, true
	case errors.Is(err, fetch.ErrNothingDownloaded):
		return "error.nothingPublished", nil, true
	}
	return "", nil, false
}
