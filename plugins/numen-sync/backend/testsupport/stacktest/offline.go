package stacktest

import "github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/writegate"

func (s *Session) GoOffline() { s.network.SetOffline(true) }

func (s *Session) GoOnline() { s.network.SetOffline(false) }

// GetWrites returns the gate that refuses the writes of this computer as the server refuses them.
func (s *Session) GetWrites() *writegate.Gate { return s.network.GetWrites() }
