package manifest

import "fmt"

// Protocol is the plugin protocol a manifest declares. Zero is an omitted protocol.
type Protocol int

// GetVersion returns the protocol version. An omitted protocol is 1.
func (p Protocol) GetVersion() int {
	return getDeclaredProtocol(int(p))
}

// ListIssues returns an error when this host does not use the protocol.
func (p Protocol) ListIssues() []error {
	if IsProtocolCompatible(int(p), ProtocolVersion) {
		return nil
	}
	return []error{fmt.Errorf("%w: %d, this host uses %d", ErrUnsupportedProtocol, p.GetVersion(), ProtocolVersion)}
}

// IsProtocolCompatible reports whether the plugin declaration matches the host protocol.
func IsProtocolCompatible(declared, host int) bool {
	return getDeclaredProtocol(declared) == host
}

func getDeclaredProtocol(declared int) int {
	if declared == 0 {
		return 1
	}
	return declared
}
