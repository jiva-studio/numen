package receive

import (
	"crypto/rand"
	"errors"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/shared/identity"
	domainshare "github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/share"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/trust"
)

func TestReadInvitation_ChecksTheLogAgainstTheBoundaryOfTheRevokedDeviceThatWroteIt(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		boundary int
		want     error
	}{
		{name: "the last entry is at the boundary", boundary: 2, want: nil},
		{name: "the last entry is past the boundary", boundary: 1, want: domainshare.ErrDamagedLog},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			h := newInvitationHarness(t, "Recipes")
			phone, err := identity.NewDeviceKey(rand.Reader)
			if err != nil {
				t.Fatal(err)
			}
			at := h.clock.now
			chain, err := h.owner.Chain.AppendDevice(h.owner.Root, phone.Public(), "phone", at)
			if err != nil {
				t.Fatal(err)
			}
			last := h.shares.logEntries[tt.boundary-1]
			boundary := identity.LogPosition{Log: trust.GetShareLogID(h.shareID), Version: last.Version, Hash: h.logFormat.GetEntryID(last)}
			chain, _, err = chain.RevokeDevice(h.owner.Root, h.owner.Keys, h.owner.Device.Public().Sign, []identity.LogPosition{boundary}, rand.Reader, at.Add(time.Minute))
			if err != nil {
				t.Fatal(err)
			}
			h.shares.logChain = chain.Bytes()

			preview, err := NewReadInvitation(h.deps).Execute(t.Context(), h.invitationText())

			if !errors.Is(err, tt.want) {
				t.Fatalf("error = %v, want %v", err, tt.want)
			}
			if tt.want == nil && preview.ShareName != "Recipes" {
				t.Errorf("preview = %+v, want the share Recipes", preview)
			}
		})
	}
}
