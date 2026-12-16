//go:build numen_debug

package bind

// SetPageOrigin sets the one origin the core allows instead of Page. It is called before Start.
func (c *Core) SetPageOrigin(origin string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.platform.PageOrigin = origin
}
