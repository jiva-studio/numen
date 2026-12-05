package process

import (
	"os"
	"sync"
)

// Child holds the external process attached to one supervisor, the group it leads, and its scheduling state.
type Child struct {
	mu      sync.Mutex
	process *os.Process
	group   *Group
	nice    *int
}

// SetGroup attaches the group of a started run and the process that leads it.
func (c *Child) SetGroup(group *Group) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.setProcessLocked(group.GetProcess())
	c.group = group
}

// SetProcess attaches the child or clears it when its run ends.
func (c *Child) SetProcess(child *os.Process) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.setProcessLocked(child)
}

func (c *Child) setProcessLocked(child *os.Process) {
	if c.process != child {
		c.process = child
		c.group = nil
		c.nice = nil
	}
}

func (c *Child) GetProcess() *os.Process {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.process
}

func (c *Child) GetGroup() *Group {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.group
}

func (c *Child) GetProcessID() int {
	if child := c.GetProcess(); child != nil {
		return child.Pid
	}
	return 0
}

// SetNice attempts each profile priority once per attached process.
func (c *Child) SetNice(nice int) error {
	return c.applyNice(nice, SetNice)
}

func (c *Child) applyNice(nice int, set func(int, int) error) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.process == nil || (c.nice != nil && *c.nice == nice) {
		return nil
	}
	c.nice = &nice
	return set(c.process.Pid, nice)
}
