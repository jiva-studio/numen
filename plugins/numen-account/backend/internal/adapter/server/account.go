package server

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"time"

	accountclient "github.com/jiva-studio/numen/libs/shared/accountprotocol/client"
	"github.com/jiva-studio/numen/plugins/numen-account/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/numen-account/backend/ports"
)

// Account is the account of the session on the server: its chain, the removal of its devices, its data and the record of
// its backup.
type Account struct {
	server   *Server
	sessions Sessions
}

// NewAccount returns the account of the server, signed in through sessions.
func NewAccount(server *Server, sessions Sessions) *Account {
	return &Account{server: server, sessions: sessions}
}

func call[T any](ctx context.Context, a *Account, do func(token func() string, address string) (T, error)) (T, error) {
	var zero T
	address, err := a.server.getAddress()
	if err != nil {
		// gomutants:disable-next-line RETURN_ZERO reason="zero is the zero value of T, as *new(T) is"
		return zero, err
	}
	token, err := a.sessions.GetToken(ctx)
	if err != nil {
		// gomutants:disable-next-line RETURN_ZERO reason="zero is the zero value of T, as *new(T) is"
		return zero, err
	}
	result, err := do(func() string { return token }, address)
	if err = readError(err); !errors.Is(err, session.ErrUnauthenticated) {
		return result, err
	}
	if refreshErr := a.sessions.Refresh(ctx, token); refreshErr != nil {
		// gomutants:disable-next-line RETURN_ZERO reason="zero is the zero value of T, as *new(T) is"
		return zero, errors.Join(err, refreshErr)
	}
	if token, err = a.sessions.GetToken(ctx); err != nil {
		// gomutants:disable-next-line RETURN_ZERO reason="zero is the zero value of T, as *new(T) is"
		return zero, err
	}
	result, err = do(func() string { return token }, address)
	return result, readError(err)
}

func callAccount[T any](ctx context.Context, a *Account, do func(client *accountclient.AccountClient) (T, error)) (T, error) {
	return call(ctx, a, func(token func() string, address string) (T, error) {
		return do(accountclient.NewAccountClient(address, a.server.getRPC(), token))
	})
}

// GetAccountChain signs in again once when the server refuses the session.
func (a *Account) GetAccountChain(ctx context.Context) ([]byte, error) {
	return callAccount(ctx, a, func(client *accountclient.AccountClient) ([]byte, error) { return client.GetAccountChain(ctx) })
}

// AppendChain presents a longer chain of the account and returns the chain the server stores after the call.
func (a *Account) AppendChain(ctx context.Context, chain []byte) ([]byte, error) {
	return callAccount(ctx, a, func(client *accountclient.AccountClient) ([]byte, error) { return client.AppendChain(ctx, chain) })
}

// EndDeviceSessions ends the sessions of the device at once and has the server refuse its sign-ins.
func (a *Account) EndDeviceSessions(ctx context.Context, deviceSignKey []byte) error {
	_, err := callAccount(ctx, a, func(client *accountclient.AccountClient) (struct{}, error) {
		return struct{}{}, client.EndDeviceSessions(ctx, deviceSignKey)
	})
	return err
}

// GetRevokeBoundaries returns the head of each log of the account that holds an entry of the device.
func (a *Account) GetRevokeBoundaries(ctx context.Context, deviceSignKey []byte) ([]ports.LogPosition, error) {
	heads, err := callAccount(ctx, a, func(client *accountclient.AccountClient) ([]accountclient.LogHead, error) {
		return client.GetRevokeBoundaries(ctx, deviceSignKey)
	})
	if err != nil {
		return nil, err
	}
	positions := make([]ports.LogPosition, 0, len(heads))
	for _, head := range heads {
		if len(head.Hash) != sha256.Size {
			return nil, fmt.Errorf("the account server sent a log head hash of %d bytes", len(head.Hash))
		}
		positions = append(positions, ports.LogPosition{Log: head.LogID, Version: head.Version, Hash: [sha256.Size]byte(head.Hash)})
	}
	return positions, nil
}

// DeleteAccount asks the server to delete the account; nothing restores it.
func (a *Account) DeleteAccount(ctx context.Context, challengeID, signature []byte) error {
	_, err := callAccount(ctx, a, func(client *accountclient.AccountClient) (struct{}, error) {
		return struct{}{}, client.DeleteAccount(ctx, challengeID, signature)
	})
	return err
}

// ExportAccount returns the JSON document of what the servers hold of the account.
func (a *Account) ExportAccount(ctx context.Context) ([]byte, error) {
	return callAccount(ctx, a, func(client *accountclient.AccountClient) ([]byte, error) { return client.ExportAccount(ctx) })
}

// GetBackedUpAt returns when the identity of the account was first backed up, the zero time while it is not.
func (a *Account) GetBackedUpAt(ctx context.Context) (time.Time, error) {
	return callAccount(ctx, a, func(client *accountclient.AccountClient) (time.Time, error) {
		read, err := client.GetAccount(ctx)
		return read.BackedUpAt, err
	})
}

// MarkBackedUp records that the identity of the account is backed up and returns the time of the first record.
func (a *Account) MarkBackedUp(ctx context.Context) (time.Time, error) {
	return callAccount(ctx, a, func(client *accountclient.AccountClient) (time.Time, error) { return client.MarkBackedUp(ctx) })
}
