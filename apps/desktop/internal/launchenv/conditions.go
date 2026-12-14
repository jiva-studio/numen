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
// condition first asks: on Linux a child started in a new user namespace writes its own uid map,
// as WebKit's bubblewrap sandbox does. The kernel refuses the namespace where it forbids them,
// and AppArmor refuses the map where it lets the namespace be made but takes its capabilities, as
// on Ubuntu 24.04. On another system the answer is no.
func NewMachine() Machine {
	return Machine{OS: runtime.GOOS, CanMakeUserNamespaces: sync.OnceValue(canMakeUserNamespaces)}
}

// conditionKind is one kind of condition: the key that names it in a condition, and what makes it hold.
type conditionKind struct {
	name    string
	isNamed func(Condition) bool
	isMet   func(Condition, Machine) bool
}

func listConditionKinds() []conditionKind {
	return []conditionKind{
		{
			name:    "os",
			isNamed: func(c Condition) bool { return c.OS != "" },
			isMet:   func(c Condition, m Machine) bool { return c.OS == m.OS },
		},
		{
			name:    "env",
			isNamed: func(c Condition) bool { return c.Env != "" },
			isMet: func(c Condition, _ Machine) bool {
				_, has := os.LookupEnv(c.Env)
				return has
			},
		},
		{
			name:    "file",
			isNamed: func(c Condition) bool { return c.File != "" },
			isMet:   func(c Condition, _ Machine) bool { return isFileEqual(c.File, c.Equals) },
		},
		{
			name:    "userNamespaces",
			isNamed: func(c Condition) bool { return c.UserNamespaces != nil },
			isMet: func(c Condition, m Machine) bool {
				return m.CanMakeUserNamespaces() == *c.UserNamespaces
			},
		},
	}
}

func isFileEqual(path string, want *string) bool {
	if want == nil {
		return false
	}
	content, err := os.ReadFile(path)
	return err == nil && strings.TrimSpace(string(content)) == *want
}
