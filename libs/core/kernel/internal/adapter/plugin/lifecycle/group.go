package lifecycle

import "os"

func (g *Group) GetProcess() *os.Process {
	return g.process
}
