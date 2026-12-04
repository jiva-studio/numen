package manifest

import (
	"fmt"
	"regexp"
)

// MinListenerPort and MaxListenerPort bound the port of a listener: the host binds no privileged port.
const (
	MinListenerPort = 1024
	MaxListenerPort = 65535
)

var listenerNamePattern = regexp.MustCompile(`^[a-z][a-z0-9]*(-[a-z0-9]+)*$`)

// Listener is a TCP port on 127.0.0.1 the host binds for the plugin while the plugin is enabled. It
// has a fixed Port or a PortSetting, exactly one.
type Listener struct {
	Name        string
	Port        int
	PortSetting string
}

// Listeners are the ports a plugin asks the host to bind.
type Listeners []Listener

// ListIssues returns every rule the listeners break, one error each, besides whether a port setting
// is a number setting of the plugin.
func (l Listeners) ListIssues() []error {
	var issues []error
	seenNames := map[string]bool{}
	for _, declared := range l {
		switch {
		case !listenerNamePattern.MatchString(declared.Name):
			issues = append(issues, fmt.Errorf("%w: listener %q is not lowercase words joined by hyphens", ErrInvalidContribution, declared.Name))
		case seenNames[declared.Name]:
			issues = append(issues, fmt.Errorf("%w: listener %q is declared twice", ErrInvalidContribution, declared.Name))
		}
		seenNames[declared.Name] = true
		switch {
		case declared.Port != 0 && declared.PortSetting != "":
			issues = append(issues, fmt.Errorf("%w: listener %q has both a port and a port setting", ErrInvalidContribution, declared.Name))
		case declared.PortSetting == "" && (declared.Port < MinListenerPort || declared.Port > MaxListenerPort):
			issues = append(issues, fmt.Errorf("%w: listener %q has port %d, outside %d to %d, and no port setting", ErrInvalidContribution, declared.Name, declared.Port, MinListenerPort, MaxListenerPort))
		}
	}
	return issues
}
