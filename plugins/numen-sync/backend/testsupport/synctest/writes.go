package synctest

import "github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/writegate"

// GetWrites returns the gate that refuses the writes of this computer as the server refuses them.
func (c *Computer) GetWrites() *writegate.Gate { return c.Network.GetWrites() }
