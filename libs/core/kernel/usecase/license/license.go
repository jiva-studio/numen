// Package license orchestrates listing, activating, deactivating, verifying and watching the
// licenses that plugins declare.
package license

import (
	"context"
	"fmt"
	"sync"

	"golang.org/x/sync/singleflight"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/license"
	"github.com/jiva-studio/numen/libs/core/kernel/port/machineport"
)

// operation holds the collaborators shared across the license use cases.
type operation struct {
	declarations Declarations
	envelopes    Envelopes
	validator    Validator
	machine      MachineIdentity
	clock        machineport.Clock
	changes      ChangeHub
	reportError  func(error)
	gate         *sync.Mutex
	flights      *singleflight.Group
}

// WithErrorReporter assigns the handler for failures from background license work.
func (d Deps) WithErrorReporter(report func(error)) Deps {
	d.base.reportError = report
	return d
}

// Deps groups the collaborators the license use cases share.
type Deps struct {
	base operation
}

// NewDeps constructs the shared license use case dependencies.
func NewDeps(
	declarations Declarations,
	envelopes Envelopes,
	validator Validator,
	machine MachineIdentity,
	clock machineport.Clock,
	changes ChangeHub,
) Deps {
	return Deps{
		base: operation{
			declarations: declarations,
			envelopes:    envelopes,
			validator:    validator,
			machine:      machine,
			clock:        clock,
			changes:      changes,
			gate:         &sync.Mutex{},
			flights:      &singleflight.Group{},
		},
	}
}

func (o operation) listDeclarations() []license.Declaration {
	if o.declarations == nil {
		return nil
	}
	discovered := o.declarations.ListPlugins()
	entries := make([]license.PluginEntry, 0, len(discovered))
	for _, p := range discovered {
		if len(p.Manifest.Contributes.Licenses) == 0 {
			continue
		}
		entries = append(entries, license.PluginEntry{
			ID:       p.Manifest.ID,
			Name:     p.Manifest.Name,
			Licenses: p.Manifest.Contributes.Licenses,
		})
	}
	return license.MergeDeclarations(entries)
}

func (o operation) findDeclaration(licenseID string) (license.Declaration, error) {
	for _, decl := range o.listDeclarations() {
		if decl.ID == licenseID {
			return decl, nil
		}
	}
	return license.Declaration{}, fmt.Errorf("%w: %s", license.ErrNotFound, licenseID)
}

func (o operation) readEnvelope(ctx context.Context, licenseID string) (license.Envelope, bool, error) {
	return o.envelopes.read(ctx, licenseID)
}

func (o operation) writeEnvelope(ctx context.Context, licenseID string, env license.Envelope) error {
	return o.envelopes.write(ctx, licenseID, env)
}

func (o operation) deleteEnvelope(ctx context.Context, licenseID string) error {
	return o.envelopes.delete(ctx, licenseID)
}

func (o operation) buildInfo(ctx context.Context, decl license.Declaration) (license.Info, bool, error) {
	var options []license.ProviderOption
	if o.validator != nil && len(decl.Providers) > 0 {
		options = o.validator.ListProviderOptions(decl.Providers)
	}
	info := license.Info{
		ID:           decl.ID,
		Title:        decl.Title,
		Contributors: decl.Contributors,
		Providers:    options,
		Status:       license.StatusInactive,
	}
	env, isFound, err := o.readEnvelope(ctx, decl.ID)
	if err != nil || !isFound {
		return info, false, err
	}
	fingerprint := ""
	if o.machine != nil {
		fingerprint, err = o.machine.GetMachineFingerprint(ctx)
		if err != nil {
			return info, false, err
		}
	}
	now := o.clock.Now().UTC()
	eval := license.EvaluateEnvelope(env, decl, fingerprint, now)
	if eval.EnvelopeChanged && o.envelopes.isAvailable() {
		if writeErr := o.writeEnvelope(ctx, decl.ID, eval.UpdatedEnvelope); writeErr != nil {
			return info, false, writeErr
		}
	}
	if !eval.HasKey {
		return info, false, nil
	}
	info.Status = eval.Status
	info.IsActive = eval.IsActive
	info.HasKey = true
	info.KeyHint = eval.UpdatedEnvelope.KeyHint
	if info.KeyHint == "" {
		info.KeyHint = license.GetKeyHint(eval.UpdatedEnvelope.Key)
	}
	info.ActiveProvider = eval.UpdatedEnvelope.Provider
	info.InstanceName = eval.UpdatedEnvelope.InstanceName
	info.ExpiresAt = eval.UpdatedEnvelope.ExpiresAt
	info.VerifiedAt = eval.UpdatedEnvelope.VerifiedAt
	return info, eval.NeedsValidation, nil
}

func (o operation) notifyChange(ctx context.Context) {
	if o.changes != nil {
		o.changes.NotifyChange(ctx)
	}
}
