package share

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/health"
	"github.com/jiva-studio/numen/libs/shared/accountprotocol"
	"github.com/jiva-studio/numen/libs/shared/identity"
	domainshare "github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/share"
)

const (
	oldBoxesKey  = "share-reader-keys"
	oldBoxesText = "Could not check the current keys of the readers of a shared folder"
)

// boxReader is a reader whose account revoked its laptop after the owner added it: keys is what the laptop still holds, fresh what the
// remaining devices hold, and revoked the chain the server stores after the revoke.
type boxReader struct {
	logReader

	account revocableAccount
	fresh   identity.AccountKeys
	revoked identity.Chain
}

func (l *ownerLog) addRevokingReader(t *testing.T, label string) boxReader {
	t.Helper()
	account := newRevocableAccount(t)
	root := account.chain.Root().Sign
	reader := logReader{root: root, keys: account.keys, fingerprint: account.chain.Root().Fingerprint().String()}
	box := account.keys.BoxPublicKey()
	l.append(t, domainshare.LogAddReader, root, nil, domainshare.OwnerBody{
		Reader: &domainshare.Reader{Root: root, Box: box[:], Label: label, Fingerprint: reader.fingerprint},
	})
	l.readers[label] = reader
	revoked, fresh, err := account.chain.RevokeDevice(account.recovery, account.keys, account.device.Public().Sign, nil, rand.Reader, account.at.Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	return boxReader{logReader: reader, account: account, fresh: fresh, revoked: revoked}
}

func (l *ownerLog) removeAs(t *testing.T, label string) []*domainshare.MemberSeal {
	t.Helper()
	if err := NewRemoveReader(l.env.deps.wire()).Execute(t.Context(), unitShareVault, "Food", l.readers[label].fingerprint); err != nil {
		t.Fatal(err)
	}
	return l.env.shares.appendedSeals[len(l.env.shares.appendedSeals)-1]
}

func findSeal(t *testing.T, seals []*domainshare.MemberSeal, root []byte) []byte {
	t.Helper()
	for _, seal := range seals {
		if bytes.Equal(seal.ReaderKey, root) {
			return seal.Sealed
		}
	}
	t.Fatalf("seals = %+v, want one for the reader %x", seals, root)
	return nil
}

func (l *ownerLog) canOpen(t *testing.T, keys identity.AccountKeys, root []byte, epoch uint32, sealed []byte) bool {
	t.Helper()
	open := func(_ context.Context, boxContext, box []byte) ([]byte, error) {
		return keys.OpenSealedBox(accountprotocol.SignInPluginID, boxContext, box)
	}
	_, err := domainshare.OpenSeal(t.Context(), open, l.shareID, root, epoch, sealed)
	return err == nil
}

func TestRemoveReader_SealsTheNextKeyToTheCurrentBoxOfTheChainTheServerServes(t *testing.T) {
	env := newShareEnv(t)
	l := newOwnerLog(t, env)
	anna := l.addRevokingReader(t, "Anna")
	l.add(t, "Bo")
	env.shares.readerChains = map[string][]byte{hex.EncodeToString(anna.root): anna.revoked.Bytes()}
	env.health.items[oldBoxesKey] = health.Item{Key: oldBoxesKey, Severity: health.Warning, Text: oldBoxesText, Detail: "", Action: nil}

	sealed := findSeal(t, l.removeAs(t, "Bo"), anna.root)

	if l.canOpen(t, anna.keys, anna.root, 1, sealed) {
		t.Error("the keys of the revoked laptop open the seal of epoch 1, want it sealed to the box after the revoke")
	}
	if !l.canOpen(t, anna.fresh, anna.root, 1, sealed) {
		t.Error("the keys of the remaining devices cannot open the seal of epoch 1")
	}
	if _, isReported := env.health.items[oldBoxesKey]; isReported {
		t.Error("the warning about the keys of the readers stays after a removal that checked every chain")
	}
}

func (e *shareEnv) wantOldBoxesReported(t *testing.T) {
	t.Helper()
	if item, isReported := e.health.items[oldBoxesKey]; !isReported || item.Severity != health.Warning || item.Detail == "" {
		t.Errorf("health = %+v, want a warning that the keys of the readers were not checked, with the cause", e.health.items)
	}
}

func TestRemoveReader_SealsToTheBoxOfTheLogWhenTheServedChainIsNotTheChainOfTheReader(t *testing.T) {
	other := newRevocableAccount(t)
	cases := map[string]func(anna boxReader) []byte{
		"another root":               func(boxReader) []byte { return other.chain.Bytes() },
		"no box of the log":          func(anna boxReader) []byte { return anna.withoutBox(t).Bytes() },
		"bytes that are not a chain": func(boxReader) []byte { return []byte("not a chain") },
	}
	for name, serve := range cases {
		t.Run(name, func(t *testing.T) {
			env := newShareEnv(t)
			l := newOwnerLog(t, env)
			anna := l.addRevokingReader(t, "Anna")
			l.add(t, "Bo")
			env.shares.readerChains = map[string][]byte{hex.EncodeToString(anna.root): serve(anna)}

			sealed := findSeal(t, l.removeAs(t, "Bo"), anna.root)

			if !l.canOpen(t, anna.keys, anna.root, 1, sealed) {
				t.Error("the seal of epoch 1 is not sealed to the box the log holds")
			}
			env.wantOldBoxesReported(t)
		})
	}
}

func TestRemoveReader_RemovesWithTheBoxOfTheLogWhenTheChainsCannotBeRead(t *testing.T) {
	env := newShareEnv(t)
	l := newOwnerLog(t, env)
	anna := l.addRevokingReader(t, "Anna")
	l.add(t, "Bo")
	env.shares.chainsErr = errors.New("the server is unreachable: " + strings.Repeat("no route ", 100))

	sealed := findSeal(t, l.removeAs(t, "Bo"), anna.root)

	if !l.canOpen(t, anna.keys, anna.root, 1, sealed) {
		t.Error("the seal of epoch 1 is not sealed to the box the log holds")
	}
	env.wantOldBoxesReported(t)
	if count := utf8.RuneCountInString(env.health.items[oldBoxesKey].Detail); count != health.MaxDetailLength {
		t.Errorf("the detail has %d characters, want the long cause cut to %d", count, health.MaxDetailLength)
	}
}

func TestRemoveReader_SealsToTheBoxOfTheLogWithNoWarningForAReaderTheServerOmits(t *testing.T) {
	env := newShareEnv(t)
	l := newOwnerLog(t, env)
	anna := l.addRevokingReader(t, "Anna")
	l.add(t, "Bo")

	sealed := findSeal(t, l.removeAs(t, "Bo"), anna.root)

	if !l.canOpen(t, anna.keys, anna.root, 1, sealed) {
		t.Error("the seal of epoch 1 is not sealed to the box the log holds")
	}
	if len(env.health.items) != 0 {
		t.Errorf("health = %+v, want no warning for a reader whose account the server no longer has", env.health.items)
	}
}

func TestRemoveReader_ReadsTheChainsOfTheRemainingReadersOnly(t *testing.T) {
	env := newShareEnv(t)
	l := newOwnerLog(t, env)
	anna := l.addRevokingReader(t, "Anna")
	bo := l.add(t, "Bo")
	cy := l.add(t, "Cy")
	l.remove(t, "Cy")

	l.removeAs(t, "Bo")

	roots := env.shares.chainRoots
	if len(roots) != 1 || !bytes.Equal(roots[0], anna.root) {
		t.Errorf("the chains of %x were read, want only Anna %x, not Bo %x nor the removed Cy %x", roots, anna.root, bo.root, cy.root)
	}
}

func (r boxReader) withoutBox(t *testing.T) identity.Chain {
	t.Helper()
	keys, err := identity.NewAccountKeys(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	chain, err := identity.NewChain(r.account.recovery, keys, r.account.at)
	if err != nil {
		t.Fatal(err)
	}
	return chain
}
