package accountprotocol

import (
	"encoding/binary"

	accountv1 "github.com/jiva-studio/numen/libs/shared/accountprotocol/gen/numen/account/v1"
	"github.com/jiva-studio/numen/libs/shared/netaddr/checkedint"
)

const (
	signInLabel    = "numen-sync/sign-in/v1"
	chainReadLabel = "numen-sync/chain-read/v1"
)

// GetSignInMessage returns the bytes a device signs to sign in: the label of the protocol, the audience,
// the nonce, the expiry, the device key and the protocol version. The id of the challenge is not signed.
func GetSignInMessage(challenge *accountv1.GetChallengeResponse, deviceSignKey []byte, version uint32) []byte {
	return getChallengeMessage(signInLabel, challenge, deviceSignKey, version)
}

// GetChainReadMessage returns the bytes the recovery key signs to read the chain of its account: the layout of
// GetSignInMessage under the label numen-sync/chain-read/v1, with the root key in place of the device key.
func GetChainReadMessage(challenge *accountv1.GetChallengeResponse, rootSignKey []byte, version uint32) []byte {
	return getChallengeMessage(chainReadLabel, challenge, rootSignKey, version)
}

func getChallengeMessage(label string, challenge *accountv1.GetChallengeResponse, deviceSignKey []byte, version uint32) []byte {
	audience := challenge.GetAudience()
	message := make([]byte, 0, len(label)+1+binary.MaxVarintLen64+len(audience)+len(challenge.GetNonce())+8+len(deviceSignKey)+4)
	message = append(message, label...)
	message = append(message, 0)
	message = binary.AppendUvarint(message, uint64(len(audience)))
	message = append(message, audience...)
	message = append(message, challenge.GetNonce()...)
	message = binary.BigEndian.AppendUint64(message, checkedint.ConvertToUint64Bits(challenge.GetExpiresAt()))
	message = append(message, deviceSignKey...)
	return binary.BigEndian.AppendUint32(message, version)
}
