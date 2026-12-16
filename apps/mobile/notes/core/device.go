package core

import "github.com/jiva-studio/numen/apps/mobile/notes/internal/platform"

// SetDeviceName sets the name the phone is listed under among the devices of the identity, such as the maker and the
// model. It is called before Start; a core started without one takes the host name, which on a phone is "localhost".
func (c *Core) SetDeviceName(name string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.platform.DeviceName = platform.DeviceName(name)
}
