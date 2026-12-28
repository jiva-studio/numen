package share

import (
	"crypto/rand"
	"errors"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/shared/identity"
	domainshare "github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/share"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/trust"
)

func TestReadShares_ChecksTheLogAgainstTheBoundaryOfTheRevokedDeviceThatWroteIt(t *testing.T) {
	tests := []struct {
		name     string
		boundary uint64
		want     error
	}{
		{name: "the head is at the boundary", boundary: 2, want: nil},
		{name: "the head is past the boundary", boundary: 1, want: domainshare.ErrDamagedLog},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			env := newShareEnv(t)
			account := newRevocableAccount(t)
			env.useAccount(account.chain, account.device.Public().Sign)
			l := newOwnerLog(t, env)
			l.add(t, "Anna")
			last := l.getEntries()[tt.boundary-1]
			boundary := identity.LogPosition{Log: trust.GetShareLogID(l.shareID), Version: last.Version, Hash: env.shareFmt.GetEntryID(last)}
			revoked, _, err := account.chain.RevokeDevice(account.recovery, account.keys, account.device.Public().Sign,
				[]identity.LogPosition{boundary}, rand.Reader, account.at.Add(time.Hour))
			if err != nil {
				t.Fatal(err)
			}
			env.useAccount(revoked, account.device.Public().Sign)

			roots, err := newReadShares(env.deps).Execute(t.Context(), unitShareVault)

			if !errors.Is(err, tt.want) {
				t.Fatalf("error = %v, want %v", err, tt.want)
			}
			if tt.want == nil && (len(roots) != 1 || roots[0].Folder != "Food" || len(roots[0].Readers) != 1) {
				t.Errorf("shares = %+v, want the share of Food with its reader", roots)
			}
		})
	}
}
