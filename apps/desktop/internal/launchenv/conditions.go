package launchenv

import (
	"os"
	"runtime"
	"strings"
	"sync"
)

// Machine is the system the conditions are asked about: its operating system, and whether a process
// of this user can make an unprivileged user namespace. The environment and files are read as they
// are.
type Machine struct {
	OS                    string
	CanMakeUserNamespaces func() bool
}

// NewMachine returns the system the application runs on. It probes user namespaces once, when a
// condition first asks.
func NewMachine() Machine {
	return Machine{OS: runtime.GOOS, CanMakeUserNamespaces: sync.OnceValue(canMakeUserNamespaces)}
}

// conditionKind is one kind of condition: the key that names it in a condition, and what makes it hold.
type conditionKind struct {
	name    string
	isNamed func(Condition) bool
	holds   func(Condition, Machine) bool
}

// listConditionKinds returns the kinds of condition a rule may name. A new kind is a field of
// Condition and an entry here.
func listConditionKinds() []conditionKind {
	return []conditionKind{
		{
			name:    "os",
			isNamed: func(c Condition) bool { return c.OS != "" },
			holds:   func(c Condition, m Machine) bool { return c.OS == m.OS },
		},
		{
			name:    "env",
			isNamed: func(c Condition) bool { return c.Env != "" },
			holds: func(c Condition, _ Machine) bool {
				_, has := os.LookupEnv(c.Env)
				return has
			},
		},
		{
			name:    "file",
			isNamed: func(c Condition) bool { return c.File != "" },
			holds:   func(c Condition, _ Machine) bool { return isFileEqual(c.File, c.Equals) },
		},
		{
			name:    "userNamespaces",
			isNamed: func(c Condition) bool { return c.UserNamespaces != nil },
			holds: func(c Condition, m Machine) bool {
				return m.CanMakeUserNamespaces() == *c.UserNamespaces
			},
		},
	}
}

// isFileEqual reports whether the file holds the text, leading and trailing white space aside, as a
// file under /proc/sys ends in a newline. A file that cannot be read holds nothing.
func isFileEqual(path string, want *string) bool {
	if want == nil {
		return false
	}
	content, err := os.ReadFile(path)
	return err == nil && strings.TrimSpace(string(content)) == *want
}
