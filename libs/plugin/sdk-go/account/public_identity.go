package account

import (
	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
)

// publicMessage is a response of the host that carries the public identity of this device.
type publicMessage interface {
	GetAccountFingerprint() string
	GetDeviceFingerprint() string
	GetDeviceSignKey() []byte
	GetChain() []byte
	GetKeyEpoch() uint32
	GetChainLength() uint32
	GetIsRevoked() bool
	GetError() v1.ErrorCode
}

func readPublicIdentity(message publicMessage) (PublicIdentity, error) {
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
	}, nil
}
