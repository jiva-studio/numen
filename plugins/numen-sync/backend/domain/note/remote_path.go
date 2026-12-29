package note

import (
	"fmt"
	"path"
	"strings"
	"unicode"

	"github.com/jiva-studio/numen/libs/shared/pathscope"
)

const (
	maxSegmentBytes = 255
	serviceFolder   = ".numen/"
)

// CheckRemotePath returns nil for a path that a device of the account may write into the vault, and an error that wraps
// ErrInvalidPath for any other. The path is clean and relative and has no backslash, control character or any of
// : * ? " < > |. No segment is a Windows device name (CON, NUL, COM1 and the like, with or without an extension), ends in a
// dot or a space, or is over 255 bytes. IsSyncable must name the path.
func CheckRemotePath(notePath string) error {
	if err := checkShape(notePath); err != nil {
		return err
	}
	if !IsSyncable(notePath) {
		return fmt.Errorf("%w: the path is not one that syncs", ErrInvalidPath)
	}
	return nil
}

func checkShape(notePath string) error {
	if notePath == "" || path.Clean(notePath) != notePath || strings.HasPrefix(notePath, "/") || pathscope.IsEscape(notePath) {
		return fmt.Errorf("%w: the path is not clean and relative", ErrInvalidPath)
	}
	if strings.ContainsFunc(notePath, isForbiddenRune) {
		return fmt.Errorf("%w: the path holds a character no platform accepts", ErrInvalidPath)
	}
	for segment := range strings.SplitSeq(notePath, "/") {
		if err := checkSegment(segment); err != nil {
			return err
		}
	}
	return nil
}

func checkRevisionPath(filePath string) error {
	if !strings.HasPrefix(filePath, serviceFolder) {
		return CheckRemotePath(filePath)
	}
	return checkShape(filePath)
}

func checkSegment(segment string) error {
	if len(segment) > maxSegmentBytes {
		return fmt.Errorf("%w: a name over %d bytes", ErrInvalidPath, maxSegmentBytes)
	}
	if isDeviceName(segment) || strings.HasSuffix(segment, ".") || strings.HasSuffix(segment, " ") {
		return fmt.Errorf("%w: a name that Windows cannot hold", ErrInvalidPath)
	}
	return nil
}

func isForbiddenRune(r rune) bool {
	return r == '\\' || unicode.IsControl(r) || strings.ContainsRune(`:*?"<>|`, r)
}

func isDeviceName(segment string) bool {
	stem, _, _ := strings.Cut(segment, ".")
	switch upper := strings.ToUpper(strings.TrimRight(stem, " ")); upper {
	case "CON", "PRN", "AUX", "NUL", "CONIN$", "CONOUT$":
		return true
	default:
		return len(upper) == 4 && (strings.HasPrefix(upper, "COM") || strings.HasPrefix(upper, "LPT")) && upper[3] >= '1' && upper[3] <= '9'
	}
}
