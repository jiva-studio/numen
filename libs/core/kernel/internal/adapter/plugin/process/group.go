package process

import "os"

// GetProcess returns the process that leads the group.
func (g *Group) GetProcess() *os.Process {
	return g.process
}
