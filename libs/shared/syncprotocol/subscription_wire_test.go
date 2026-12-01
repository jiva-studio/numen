package syncprotocol_test

import (
	"testing"

	"google.golang.org/protobuf/encoding/protowire"
	"google.golang.org/protobuf/proto"

	syncv1 "github.com/jiva-studio/numen/libs/shared/syncprotocol/gen/numen/sync/v1"
)

func TestLegacyKeyFlagGrantsNoSubscriptionRoleOrAction(t *testing.T) {
	legacy := protowire.AppendTag(nil, 9, protowire.VarintType)
	legacy = protowire.AppendVarint(legacy, 1)
	var subscription syncv1.GetSubscriptionResponse
	if err := proto.Unmarshal(legacy, &subscription); err != nil {
		t.Fatal(err)
	}
	if subscription.GetRole() != syncv1.SubscriptionRole_SUBSCRIPTION_ROLE_UNSPECIFIED || len(subscription.GetActions()) != 0 {
		t.Fatalf("legacy role = %v, actions = %v", subscription.GetRole(), subscription.GetActions())
	}
}
