// Package permission decides which option answers a permission request of an agent program.
package permission

// Option kinds the protocol names.
const (
	kindAllowOnce    = "allow_once"
	kindRejectOnce   = "reject_once"
	kindRejectAlways = "reject_always"
)

// Option is one answer an agent offers to a permission request.
type Option struct {
	ID   string
	Kind string
}

// ChooseOption returns the id of the option that answers a permission request, and false where the
// request offers none that fits. A tool that is allowed is answered with the first allow-once option;
// any other request is rejected with the first reject-once option, else the first reject-always one.
func ChooseOption(isAllowed bool, options []Option) (string, bool) {
	if isAllowed {
		if id, isOffered := findOption(options, kindAllowOnce); isOffered {
			return id, true
		}
	}
	for _, kind := range []string{kindRejectOnce, kindRejectAlways} {
		if id, isOffered := findOption(options, kind); isOffered {
			return id, true
		}
	}
	return "", false
}

func findOption(options []Option, kind string) (string, bool) {
	for _, option := range options {
		if option.Kind == kind {
			return option.ID, true
		}
	}
	return "", false
}
