// Package identity creates, reads and deletes the account identity of this device: it derives the
// keys from the recovery words, builds the device chain and keeps the record in the key store.
package identity

import (
	"encoding/base64"
	"errors"
	"io"
	"time"

	plugindomain "github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	"github.com/jiva-studio/numen/libs/core/kernel/port/machineport"
	"github.com/jiva-studio/numen/libs/core/kernel/port/pluginport"
	identitylib "github.com/jiva-studio/numen/libs/shared/identity"
)

const keyName = "identity"

// Deps groups the collaborators the identity use cases are made from; each use case keeps the ones it calls. Copies
// of one Deps share one Progress.
type Deps struct {
	records  records
	names    DeviceName
	random   io.Reader
	progress *Progress

	createLock CreateGate
	backup     backupGuard
}

// Stores are the key store and the chain store that one installation keeps its identity in, the gate that lets one
// creation of the identity run at a time over them, what the identity use cases have in progress over them, and the
// name the device is listed under; a nil Names takes the host name.
type Stores struct {
	Keys       pluginport.KeyStore
	Chains     ChainStore
	CreateGate CreateGate
	Progress   *Progress
	Names      DeviceName
}

// SharedKeys is the key store of an installation with the lock that serializes the creation of an identity
// over it. The windows of the installation share one value.
type SharedKeys struct {
	Store      pluginport.KeyStore
	CreateLock CreateGate
}

// NewDeps constructs the shared identity use case dependencies. Keys are drawn from random.
func NewDeps(keys pluginport.KeyStore, names DeviceName, clock Clock, random machineport.Entropy) Deps {
	progress := NewProgress()
	progress.restores.attach(keys)
	return Deps{
		records: records{keys: keys, clock: clock, gate: progress.gate}, names: names, random: random, progress: progress, createLock: progress.gate,
		backup: backupPorts{UserCheck: noUserCheck{}, BackupSource: deviceBackup{}},
	}
}

// WithCreateLock makes the use cases over one key store create the identity one at a time. Every
// window builds its own deps, so the windows of an installation pass the same lock. A nil lock keeps
// the gate the deps have.
func (d Deps) WithCreateLock(lock CreateGate) Deps {
	if lock != nil {
		d.createLock = lock
		d.records.gate = lock
	}
	return d
}

// WithUserCheck returns the deps whose use cases ask check before they show or save the recovery words. A nil check
// keeps the check the deps have.
func (d Deps) WithUserCheck(check UserCheck) Deps {
	if check != nil {
		d.backup = backupPorts{UserCheck: check, BackupSource: d.backup}
	}
	return d
}

// WithBackupSource returns the deps whose use cases read the backup state of the identity from source. A nil source
// keeps the source the deps have.
func (d Deps) WithBackupSource(source BackupSource) Deps {
	if source != nil {
		d.backup = backupPorts{UserCheck: d.backup, BackupSource: source}
	}
	return d
}

// WithProgress returns the deps over another progress, so the use cases of a window and of the plugins share one.
func (d Deps) WithProgress(progress *Progress) Deps {
	if progress != nil {
		d.progress = progress
		if d.records.keys != nil {
			progress.restores.attach(d.records.keys)
			d.records.keys = watchedKeys{KeyStore: d.records.keys, signal: progress.changes}
		}
		d.createLock = progress.gate
		d.records.gate = progress.gate
	}
	return d
}

// WithChains returns the deps over the chain file of this device.
func (d Deps) WithChains(chains ChainStore) Deps {
	d.records.chains = chains
	return d
}

func (d Deps) getBuilder() stateBuilder {
	return stateBuilder{names: d.names, clock: d.getClock(), random: d.random}
}

func isNoKey(err error) bool { return errors.Is(err, plugindomain.ErrNoKey) }

func encodeRecord(record identitylib.Record) string {
	return base64.RawURLEncoding.EncodeToString(record.Bytes())
}

func (d Deps) getCompletion() restoreCompletion {
	return restoreCompletion{records: d.records, restores: d.progress.restores, builder: d.getBuilder(), gate: d.createLock}
}

// Clock is the time source of an installation.
type Clock interface {
	Now() time.Time
}

func (d Deps) getClock() Clock { return d.records.clock }
