package core

// SetBuild names the installed build of the app, which changes with every update. The core keeps what its built-in
// plugins answered, such as the tools they list, under this name, and asks them again under a new one. It is called
// before Start; a core started without one keeps those answers from one build to the next.
func (c *Core) SetBuild(build string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.platform.Build = build
}
