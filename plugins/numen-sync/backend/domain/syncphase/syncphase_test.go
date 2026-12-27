package syncphase_test

import (
	"testing"

	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/syncphase"
)

func TestGetPhase_ReturnsTheFirstPhaseTheDeviceOrAVaultIsIn(t *testing.T) {
	t.Parallel()
	ready := syncphase.Device{IsChosen: true, IsReachable: true}
	away := syncphase.Device{IsChosen: true}
	stopped := syncphase.Device{IsChosen: true, StopReason: "the disk is full"}
	everything := syncphase.Vault{IsKeyPending: true, IsPaused: true, NeedsAttention: true, IsSyncing: true}
	quiet := syncphase.Vault{}
	cases := []struct {
		name   string
		device syncphase.Device
		vaults []syncphase.Vault
		want   syncphase.Phase
	}{
		{"a stopped sync before a server that is away and every state of a vault", stopped, []syncphase.Vault{everything}, syncphase.NotSyncing},
		{"a server that is away before every state of a vault", away, []syncphase.Vault{everything}, syncphase.Waiting},
		{"a pending key before a pause", ready, []syncphase.Vault{everything}, syncphase.UpdatingKey},
		{"a pause before attention", ready, []syncphase.Vault{{IsPaused: true, NeedsAttention: true, IsSyncing: true}}, syncphase.Paused},
		{"attention before moving files", ready, []syncphase.Vault{{NeedsAttention: true, IsSyncing: true}}, syncphase.Conflict},
		{"moving files before synced", ready, []syncphase.Vault{{IsSyncing: true}}, syncphase.Syncing},
		{"a quiet vault", ready, []syncphase.Vault{quiet}, syncphase.Synced},
		{"the first phase of several vaults, whatever their order", ready, []syncphase.Vault{quiet, {IsSyncing: true}, {IsPaused: true}}, syncphase.Paused},
		{"the key one of several vaults waits for", ready, []syncphase.Vault{{IsPaused: true}, {IsKeyPending: true}, quiet}, syncphase.UpdatingKey},
		{"a chosen sync with no vault", ready, nil, syncphase.Synced},
		{"a chosen sync with no vault and a server that is away", away, nil, syncphase.Waiting},
		{"a sync that was not chosen and has no vault", syncphase.Device{}, nil, syncphase.None},
		{"a sync that was not chosen with a connected vault", syncphase.Device{}, []syncphase.Vault{quiet}, syncphase.Waiting},
	}
	for _, one := range cases {
		t.Run(one.name, func(t *testing.T) {
			t.Parallel()
			if got := syncphase.GetPhase(one.device, one.vaults...); got != one.want {
				t.Errorf("GetPhase(%+v, %+v) = %q, want %q", one.device, one.vaults, got, one.want)
			}
		})
	}
}
