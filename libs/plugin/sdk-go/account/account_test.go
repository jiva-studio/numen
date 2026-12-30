package account_test

import (
	"bytes"
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/account"
	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
	"github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1/numenv1connect"
)

const (
	dataContext    = "numen-sync/catalog/v1"
	maxMessageSize = 4096
	maxData        = 32 << 10
	maxSealed      = maxData + 256
	maxBox         = 1 << 10
)

func getIdentity() account.PublicIdentity {
	return account.PublicIdentity{
		AccountFingerprint: "account", DeviceFingerprint: "device", DeviceSignKey: []byte("sign key"), Chain: []byte("chain"),
		KeyEpoch: 3, ChainLength: 7, IsRevoked: true, IsBackedUp: true,
	}
}

func TestGetPublicIdentity_ReturnsEveryFieldOfTheResponse(t *testing.T) {
	var received *v1.GetPublicIdentityRequest
	client := dialHost(t, numenv1connect.HostAccountServiceGetPublicIdentityProcedure, &v1.GetPublicIdentityResponse{
		AccountFingerprint: "account", DeviceFingerprint: "device", DeviceSignKey: []byte("sign key"), Chain: []byte("chain"),
		KeyEpoch: 3, ChainLength: 7, IsRevoked: true, IsBackedUp: true,
	}, &received)

	got, err := client.GetPublicIdentity(t.Context())

	if err != nil || !reflect.DeepEqual(got, getIdentity()) {
		t.Errorf("identity = %+v, %v, want %+v", got, err, getIdentity())
	}
}

func TestGetOrCreateIdentity_ReturnsEveryFieldOfTheResponse(t *testing.T) {
	var received *v1.HostAccountServiceGetOrCreateIdentityRequest
	client := dialHost(t, numenv1connect.HostAccountServiceGetOrCreateIdentityProcedure, &v1.HostAccountServiceGetOrCreateIdentityResponse{
		AccountFingerprint: "account", DeviceFingerprint: "device", DeviceSignKey: []byte("sign key"), Chain: []byte("chain"),
		KeyEpoch: 3, ChainLength: 7, IsRevoked: true, IsBackedUp: true,
	}, &received)

	got, err := client.GetOrCreateIdentity(t.Context())

	if err != nil || !reflect.DeepEqual(got, getIdentity()) {
		t.Errorf("identity = %+v, %v, want %+v", got, err, getIdentity())
	}
}

func TestSignAsDevice_SendsTheMessageAndReturnsTheSignature(t *testing.T) {
	var received *v1.SignAsDeviceRequest
	client := dialHost(t, numenv1connect.HostAccountServiceSignAsDeviceProcedure, &v1.SignAsDeviceResponse{Signature: []byte("signature")}, &received)

	signature, err := client.SignAsDevice(t.Context(), []byte("challenge"))

	if err != nil || string(signature) != "signature" || string(received.GetMessage()) != "challenge" {
		t.Errorf("signature = %q, %v for the message %q, want the signature of the host for the challenge", signature, err, received.GetMessage())
	}
}

func TestSignAsRecovery_SendsTheMessageAndReturnsTheSignature(t *testing.T) {
	var received *v1.SignAsRecoveryRequest
	client := dialHost(t, numenv1connect.HostAccountServiceSignAsRecoveryProcedure, &v1.SignAsRecoveryResponse{Signature: []byte("signature")}, &received)

	signature, err := client.SignAsRecovery(t.Context(), []byte("chain read"))

	if err != nil || string(signature) != "signature" || string(received.GetMessage()) != "chain read" {
		t.Errorf("signature = %q, %v for the message %q, want the signature of the host for the chain read", signature, err, received.GetMessage())
	}
}

func TestSealData_SendsTheContextAndTheDataAndReturnsTheSealedData(t *testing.T) {
	var received *v1.SealDataRequest
	client := dialHost(t, numenv1connect.HostAccountServiceSealDataProcedure, &v1.SealDataResponse{Sealed: []byte("sealed")}, &received)

	sealed, err := client.SealData(t.Context(), []byte(dataContext), []byte("Shopping list"))

	if err != nil || string(sealed) != "sealed" || string(received.GetContext()) != dataContext || string(received.GetPlain()) != "Shopping list" {
		t.Errorf("sealed = %q, %v for the request %v, want the sealed data of the host", sealed, err, received)
	}
}

func TestOpenData_SendsTheContextAndTheSealedDataAndReturnsTheData(t *testing.T) {
	var received *v1.OpenDataRequest
	client := dialHost(t, numenv1connect.HostAccountServiceOpenDataProcedure, &v1.OpenDataResponse{Plain: []byte("Shopping list")}, &received)

	opened, err := client.OpenData(t.Context(), []byte(dataContext), []byte("sealed"))

	if err != nil || string(opened) != "Shopping list" || string(received.GetContext()) != dataContext || string(received.GetSealed()) != "sealed" {
		t.Errorf("opened = %q, %v for the request %v, want the data of the host", opened, err, received)
	}
}

func TestOpenSealedBox_SendsTheContextAndTheBoxAndReturnsTheData(t *testing.T) {
	var received *v1.OpenSealedBoxRequest
	client := dialHost(t, numenv1connect.HostAccountServiceOpenSealedBoxProcedure, &v1.OpenSealedBoxResponse{Plain: []byte("epoch key")}, &received)

	opened, err := client.OpenSealedBox(t.Context(), []byte(dataContext), []byte("sealed"))

	if err != nil || string(opened) != "epoch key" || string(received.GetContext()) != dataContext || string(received.GetSealed()) != "sealed" {
		t.Errorf("opened = %q, %v for the request %v, want the data of the host", opened, err, received)
	}
}

func TestClient_SendsNothingOutsideTheSizesTheHostAccepts(t *testing.T) {
	type sizes struct {
		send     func(ctx context.Context, client *account.Client, data []byte) error
		accepted []int
		rejected []int
	}
	calls := listHostCalls()
	for name, c := range map[string]sizes{
		"SignAsDevice": {
			send: func(ctx context.Context, c *account.Client, data []byte) error {
				_, err := c.SignAsDevice(ctx, data)
				return err
			},
			accepted: []int{1, maxMessageSize}, rejected: []int{0, maxMessageSize + 1},
		},
		"SignAsRecovery": {
			send: func(ctx context.Context, c *account.Client, data []byte) error {
				_, err := c.SignAsRecovery(ctx, data)
				return err
			},
			accepted: []int{1, maxMessageSize}, rejected: []int{0, maxMessageSize + 1},
		},
		"SealData": {
			send: func(ctx context.Context, c *account.Client, data []byte) error {
				_, err := c.SealData(ctx, nil, data)
				return err
			},
			accepted: []int{0, maxData}, rejected: []int{maxData + 1},
		},
		"OpenData": {
			send: func(ctx context.Context, c *account.Client, data []byte) error {
				_, err := c.OpenData(ctx, nil, data)
				return err
			},
			accepted: []int{0, maxSealed}, rejected: []int{maxSealed + 1},
		},
		"OpenSealedBox": {
			send: func(ctx context.Context, c *account.Client, data []byte) error {
				_, err := c.OpenSealedBox(ctx, nil, data)
				return err
			},
			accepted: []int{0, maxBox}, rejected: []int{maxBox + 1},
		},
	} {
		// The host answers every call with a named error, so an error without a name comes from the client.
		client := dialHandler(t, calls[name].procedure, calls[name].buildAnswer(v1.ErrorCode_ERROR_CODE_NO_IDENTITY, nil))
		for _, size := range c.accepted {
			if err := c.send(t.Context(), client, bytes.Repeat([]byte{1}, size)); !errors.Is(err, account.ErrNoIdentity) {
				t.Errorf("%s with %d bytes: error = %v, want the answer of the host", name, size, err)
			}
		}
		for _, size := range c.rejected {
			if err := c.send(t.Context(), client, bytes.Repeat([]byte{1}, size)); err == nil || isNamedError(err) {
				t.Errorf("%s with %d bytes: error = %v, want an error about the size and no call", name, size, err)
			}
		}
	}
}

func TestGetPendingRestore_ReturnsThePublicKeysOfTheResponse(t *testing.T) {
	var received *v1.GetPendingRestoreRequest
	client := dialHost(t, numenv1connect.HostAccountServiceGetPendingRestoreProcedure,
		&v1.GetPendingRestoreResponse{IsPending: true, RootSignKey: []byte("root"), DeviceSignKey: []byte("device")}, &received)

	pending, err := client.GetPendingRestore(t.Context())

	want := account.PendingRestore{IsPending: true, RootSignKey: []byte("root"), DeviceSignKey: []byte("device")}
	if err != nil || !reflect.DeepEqual(pending, want) {
		t.Errorf("pending = %+v, %v, want %+v", pending, err, want)
	}
}

func TestCompleteRestore_SendsTheChain(t *testing.T) {
	var received *v1.CompleteRestoreRequest
	client := dialHost(t, numenv1connect.HostAccountServiceCompleteRestoreProcedure, &v1.CompleteRestoreResponse{}, &received)

	err := client.CompleteRestore(t.Context(), []byte("chain"))

	if err != nil || string(received.GetChain()) != "chain" {
		t.Errorf("error = %v for the chain %q, want the chain sent", err, received.GetChain())
	}
}

func TestClient_SendsTheFingerprintOfADeletedAccount(t *testing.T) {
	var received *v1.PutAccountDeletedRequest
	client := dialHost(t, numenv1connect.HostAccountServicePutAccountDeletedProcedure, &v1.PutAccountDeletedResponse{}, &received)

	err := client.PutAccountDeleted(t.Context(), "3F2A 91C0")

	if err != nil || received.GetAccountFingerprint() != "3F2A 91C0" {
		t.Errorf("error = %v for the fingerprint %q, want the fingerprint sent", err, received.GetAccountFingerprint())
	}
}
