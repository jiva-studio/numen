package license

import (
	"context"
	"errors"
	"fmt"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/keyentry"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/license"
	plugindomain "github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	"github.com/jiva-studio/numen/libs/core/kernel/port/pluginport"
)

// Envelopes reads, writes and deletes the license envelopes in the key store, each under license/<id>.
// A key store that is nil stands for a machine that has none.
type Envelopes struct {
	store pluginport.KeyStore
	codec EnvelopeCodec
}

// NewEnvelopes returns the envelopes held in store, in the text codec makes.
func NewEnvelopes(store pluginport.KeyStore, codec EnvelopeCodec) Envelopes {
	return Envelopes{store: store, codec: codec}
}

func (e Envelopes) isAvailable() bool {
	return e.store != nil
}

func (e Envelopes) read(ctx context.Context, licenseID string) (license.Envelope, bool, error) {
	if e.store == nil {
		return license.Envelope{}, false, nil
	}
	raw, err := e.store.GetKey(ctx, keyentry.GetLicenseName(licenseID))
	if errors.Is(err, plugindomain.ErrNoKey) {
		return license.Envelope{}, false, nil
	}
	if err != nil {
		return license.Envelope{}, false, fmt.Errorf("%w: read %s: %w", license.ErrKeyStore, licenseID, err)
	}
	env, ok := tryDecodeEnvelope(e.codec, raw)
	return env, ok, nil
}

func tryDecodeEnvelope(codec EnvelopeCodec, raw string) (license.Envelope, bool) {
	env, err := codec.DecodeEnvelope(raw)
	return env, err == nil
}

func (e Envelopes) write(ctx context.Context, licenseID string, env license.Envelope) error {
	if e.store == nil {
		return fmt.Errorf("%w: %w", license.ErrKeyStore, plugindomain.ErrNoKeyStore)
	}
	encoded, err := e.codec.EncodeEnvelope(env)
	if err != nil {
		return fmt.Errorf("%w: encode %s: %w", license.ErrKeyStore, licenseID, err)
	}
	if err := e.store.SetKey(ctx, keyentry.GetLicenseName(licenseID), encoded); err != nil {
		return fmt.Errorf("%w: write %s: %w", license.ErrKeyStore, licenseID, err)
	}
	return nil
}

func (e Envelopes) delete(ctx context.Context, licenseID string) error {
	if e.store == nil {
		return nil
	}
	err := e.store.DeleteKey(ctx, keyentry.GetLicenseName(licenseID))
	if err != nil && !errors.Is(err, plugindomain.ErrNoKey) {
		return fmt.Errorf("%w: delete %s: %w", license.ErrKeyStore, licenseID, err)
	}
	return nil
}
