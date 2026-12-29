package identity_test

import (
	"testing"
	"time"
)

func TestIsAddedByRestore_HoldsOnlyForADeviceTheRecoveryKeyAddedToAnAccountWithDevices(t *testing.T) {
	t.Parallel()
	m := newTeam(t)
	restored, unknown := newDevice(t), newDevice(t)
	chain, err := m.chain.AppendDevice(m.recovery, restored.Public(), "Desktop", epoch().Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	roster := chain.GetRoster()

	for name, one := range map[string]struct {
		sign []byte
		want bool
	}{
		"the first device of the account":  {sign: m.first.Public().Sign, want: false},
		"a device another device linked":   {sign: m.second.Public().Sign, want: false},
		"a device the words added later":   {sign: restored.Public().Sign, want: true},
		"a device the chain does not list": {sign: unknown.Public().Sign, want: false},
	} {
		if got := roster.IsAddedByRestore(one.sign); got != one.want {
			t.Errorf("%s: IsAddedByRestore() = %v, want %v", name, got, one.want)
		}
	}
}
