package account

import (
	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
)

func readPublicIdentity(message *v1.GetPublicIdentityResponse) (PublicIdentity, error) {
	if err := readErrorCode(message.GetError()); err != nil {
		return PublicIdentity{}, err
	}
	return PublicIdentity{
		AccountFingerprint: message.GetAccountFingerprint(),
		DeviceFingerprint:  message.GetDeviceFingerprint(),
		DeviceSignKey:      message.GetDeviceSignKey(),
		Chain:              message.GetChain(),
		KeyEpoch:           message.GetKeyEpoch(),
		ChainLength:        message.GetChainLength(),
		IsRevoked:          message.GetIsRevoked(),
		IsBackedUp:         message.GetIsBackedUp(),
	}, nil
}

func toPublicResponse(message *v1.HostAccountServiceGetOrCreateIdentityResponse) *v1.GetPublicIdentityResponse {
	return &v1.GetPublicIdentityResponse{
		AccountFingerprint: message.GetAccountFingerprint(),
		DeviceFingerprint:  message.GetDeviceFingerprint(),
		DeviceSignKey:      message.GetDeviceSignKey(),
		Chain:              message.GetChain(),
		KeyEpoch:           message.GetKeyEpoch(),
		ChainLength:        message.GetChainLength(),
		IsRevoked:          message.GetIsRevoked(),
		IsBackedUp:         message.GetIsBackedUp(),
		Error:              message.GetError(),
	}
}
