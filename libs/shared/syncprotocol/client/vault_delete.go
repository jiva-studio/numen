package client

import (
	"context"

	accountclient "github.com/jiva-studio/numen/libs/shared/accountprotocol/client"
	accountv1 "github.com/jiva-studio/numen/libs/shared/accountprotocol/gen/numen/account/v1"
	"github.com/jiva-studio/numen/libs/shared/syncprotocol"
)

// GetVaultDeleteChallenge asks the account server of signIn for a challenge, with the checks of
// accountclient.SignInClient.GetChallenge. A signature over its message deletes the vault on the sync server and
// nothing else.
func GetVaultDeleteChallenge(ctx context.Context, signIn *accountclient.SignInClient, deviceSignKey, vaultID []byte) (accountclient.Challenge, error) {
	return signIn.GetChallengeWithMessage(ctx, deviceSignKey, func(challenge *accountv1.GetChallengeResponse, key []byte, version uint32) []byte {
		return syncprotocol.GetVaultDeleteMessage(challenge, key, vaultID, version)
	})
}
