package syncprotocol

import (
	"encoding/binary"

	accountv1 "github.com/jiva-studio/numen/libs/shared/accountprotocol/gen/numen/account/v1"
	"github.com/jiva-studio/numen/libs/shared/netaddr/checkedint"
)

const vaultDeleteLabel = "numen-sync/vault-delete/v1"

// GetVaultDeleteMessage returns the bytes a device signs to delete one vault: the layout of
// accountprotocol.GetSignInMessage under the label numen-sync/vault-delete/v1, with the 16 bytes of the vault id between
// the device key and the version. The challenge comes from the account server; the sync server deletes the vault.
func GetVaultDeleteMessage(challenge *accountv1.GetChallengeResponse, deviceSignKey, vaultID []byte, version uint32) []byte {
	audience := challenge.GetAudience()
	message := make([]byte, 0, len(vaultDeleteLabel)+1+binary.MaxVarintLen64+len(audience)+len(challenge.GetNonce())+8+len(deviceSignKey)+len(vaultID)+4)
	message = append(message, vaultDeleteLabel...)
	message = append(message, 0)
	message = binary.AppendUvarint(message, uint64(len(audience)))
	message = append(message, audience...)
	message = append(message, challenge.GetNonce()...)
	message = binary.BigEndian.AppendUint64(message, checkedint.ConvertToUint64Bits(challenge.GetExpiresAt()))
	message = append(message, deviceSignKey...)
	message = append(message, vaultID...)
	return binary.BigEndian.AppendUint32(message, version)
}
