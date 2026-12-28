package proofread

import (
	"errors"
	"fmt"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
)

// kindError is a version of a kind the plugin does not proofread.
type kindError struct {
	version domain.TextVersionID
	kind    domain.TextKind
}

func (e *kindError) Error() string {
	return fmt.Sprintf("%s is %s text: the plugin does not proofread this text kind", e.version, e.kind)
}

// DescribeFailure returns the key and the params of the sentence a person reads for a failure of the proofreading of
// the file at path, and false for a failure that is shown as its error.
func DescribeFailure(path string, err error) (key string, params map[string]string, isKnown bool) {
	if errors.Is(err, ErrNoConnection) {
		return "error.noConnection", map[string]string{}, true
	}
	if errors.Is(err, errNoText) {
		return "error.noText", map[string]string{"path": path}, true
	}
	if unsupported, isUnsupported := errors.AsType[*kindError](err); isUnsupported {
		return "error.unsupportedKind", map[string]string{
			"version": string(unsupported.version), "kind": string(unsupported.kind),
		}, true
	}
	return "", nil, false
}
