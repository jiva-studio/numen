package syncprotocol_test

import (
	"bytes"
	"errors"
	"testing"

	"github.com/jiva-studio/numen/libs/shared/netaddr/checkedint"
	"github.com/jiva-studio/numen/libs/shared/syncprotocol"
	syncv1 "github.com/jiva-studio/numen/libs/shared/syncprotocol/gen/numen/sync/v1"
)

const (
	kindCreate = syncv1.ShareLogKind_SHARE_LOG_KIND_CREATE
	kindAdd    = syncv1.ShareLogKind_SHARE_LOG_KIND_ADD_READER
	kindRemove = syncv1.ShareLogKind_SHARE_LOG_KIND_REMOVE_READER
	kindRotate = syncv1.ShareLogKind_SHARE_LOG_KIND_ROTATE
	kindUpdate = syncv1.ShareLogKind_SHARE_LOG_KIND_UPDATE
	kindClose  = syncv1.ShareLogKind_SHARE_LOG_KIND_CLOSE
)

func newSeal(b byte) *syncv1.ShareSeal {
	return &syncv1.ShareSeal{ReaderRootSignKey: bytes.Repeat([]byte{b}, 32), Sealed: bytes.Repeat([]byte{b}, 84)}
}

func newSealOfReader(i int) *syncv1.ShareSeal {
	seal := newSeal(1)
	seal.ReaderRootSignKey = append([]byte{checkedint.ClampByte(i & 0xff), checkedint.ClampByte(i >> 8 & 0xff)}, seal.GetReaderRootSignKey()[2:]...)
	return seal
}

func newEntryOfKind(kind syncv1.ShareLogKind) *syncv1.ShareLogEntry {
	entry := &syncv1.ShareLogEntry{
		ShareRootId:         bytes.Repeat([]byte{1}, 16),
		Version:             4,
		PrevHash:            bytes.Repeat([]byte{2}, 32),
		Kind:                kind,
		EncOwnerBody:        []byte("owner body"),
		EncShareBody:        []byte("share body"),
		AuthorDeviceSignKey: bytes.Repeat([]byte{5}, 32),
		Signature:           bytes.Repeat([]byte{6}, 64),
	}
	commitment := bytes.Repeat([]byte{12}, 32)
	switch kind {
	case kindCreate:
		entry.Version, entry.PrevHash, entry.VaultId, entry.KeyCommitment = 1, nil, bytes.Repeat([]byte{3}, 16), commitment
	case kindAdd:
		entry.SubjectRootSignKey = bytes.Repeat([]byte{7}, 32)
	case kindRemove:
		entry.Epoch, entry.SubjectRootSignKey, entry.PrevKeySeal = 1, bytes.Repeat([]byte{7}, 32), []byte("previous key")
		entry.KeyCommitment = commitment
	case kindRotate:
		entry.Epoch, entry.PrevKeySeal, entry.KeyCommitment = 1, []byte("previous key"), commitment
	case kindUpdate, kindClose:
	}
	return entry
}

func newAppendOfKind(kind syncv1.ShareLogKind) *syncv1.AppendShareLogEntryRequest {
	request := &syncv1.AppendShareLogEntryRequest{Entry: newEntryOfKind(kind)}
	switch kind {
	case kindAdd:
		request.Seals = []*syncv1.ShareSeal{newSeal(7)}
	case kindRemove, kindRotate:
		request.Seals = []*syncv1.ShareSeal{newSeal(8), newSeal(9)}
	case kindCreate, kindUpdate, kindClose:
	}
	return request
}

func TestShareLimits_TakeTenThousandReadersAndAnOwnerBodyOf2KiBForAMemberChange(t *testing.T) {
	t.Parallel()
	if syncprotocol.MaxShareReaders != 10_000 {
		t.Errorf("MaxShareReaders = %d, want 10000", syncprotocol.MaxShareReaders)
	}
	if syncprotocol.MaxEncMemberOwnerBody != 2<<10 {
		t.Errorf("MaxEncMemberOwnerBody = %d, want 2 KiB", syncprotocol.MaxEncMemberOwnerBody)
	}
}

func TestCheckShareLogEntry_AcceptsAWellFormedEntryOfEveryKind(t *testing.T) {
	t.Parallel()
	for _, kind := range []syncv1.ShareLogKind{kindCreate, kindAdd, kindRemove, kindRotate, kindUpdate, kindClose} {
		if err := syncprotocol.CheckShareLogEntry(newEntryOfKind(kind)); err != nil {
			t.Errorf("%v: error = %v", kind, err)
		}
	}
}

func TestCheckShareLogEntry_AcceptsTheLimits(t *testing.T) {
	t.Parallel()
	for kind, size := range map[syncv1.ShareLogKind]int{
		kindCreate: syncprotocol.MaxEncSize,
		kindUpdate: syncprotocol.MaxEncSize,
		kindAdd:    syncprotocol.MaxEncMemberOwnerBody,
		kindRemove: syncprotocol.MaxEncMemberOwnerBody,
		kindRotate: syncprotocol.MaxEncMemberOwnerBody,
		kindClose:  syncprotocol.MaxEncMemberOwnerBody,
	} {
		entry := newEntryOfKind(kind)
		entry.EncOwnerBody = make([]byte, size)
		entry.EncShareBody = make([]byte, syncprotocol.MaxEncShareBody)

		if err := syncprotocol.CheckShareLogEntry(entry); err != nil {
			t.Errorf("%v with an owner body of %d bytes: error = %v", kind, size, err)
		}
	}
}

func TestCheckShareLogEntry_RefusesAnOwnerBodyOfAMemberChangeOver2KiB(t *testing.T) {
	t.Parallel()
	for _, kind := range []syncv1.ShareLogKind{kindAdd, kindRemove, kindRotate, kindClose} {
		entry := newEntryOfKind(kind)
		entry.EncOwnerBody = make([]byte, 2<<10+1)

		if err := syncprotocol.CheckShareLogEntry(entry); !errors.Is(err, syncprotocol.ErrInvalidShareLogEntry) {
			t.Errorf("%v with an owner body of 2 KiB + 1: error = %v, want ErrInvalidShareLogEntry", kind, err)
		}
	}
}

func TestCheckShareLogEntry_RefusesAShapeThatIsNotTheProtocol(t *testing.T) {
	t.Parallel()
	for name, change := range map[string]func() *syncv1.ShareLogEntry{
		"unspecified kind": func() *syncv1.ShareLogEntry { e := newEntryOfKind(kindUpdate); e.Kind = 0; return e },
		"unknown kind":     func() *syncv1.ShareLogEntry { e := newEntryOfKind(kindUpdate); e.Kind = kindClose + 1; return e },
		"short share root": func() *syncv1.ShareLogEntry {
			e := newEntryOfKind(kindUpdate)
			e.ShareRootId = e.GetShareRootId()[:15]
			return e
		},
		"version zero": func() *syncv1.ShareLogEntry { e := newEntryOfKind(kindUpdate); e.Version = 0; return e },
		"short author key": func() *syncv1.ShareLogEntry {
			e := newEntryOfKind(kindUpdate)
			e.AuthorDeviceSignKey = e.GetAuthorDeviceSignKey()[:31]
			return e
		},
		"short signature": func() *syncv1.ShareLogEntry {
			e := newEntryOfKind(kindUpdate)
			e.Signature = e.GetSignature()[:63]
			return e
		},
		"create without vault":  func() *syncv1.ShareLogEntry { e := newEntryOfKind(kindCreate); e.VaultId = nil; return e },
		"create at version two": func() *syncv1.ShareLogEntry { e := newEntryOfKind(kindCreate); e.Version = 2; return e },
		"create with previous": func() *syncv1.ShareLogEntry {
			e := newEntryOfKind(kindCreate)
			e.PrevHash = bytes.Repeat([]byte{2}, 32)
			return e
		},
		"create at epoch one":     func() *syncv1.ShareLogEntry { e := newEntryOfKind(kindCreate); e.Epoch = 1; return e },
		"later entry no prev":     func() *syncv1.ShareLogEntry { e := newEntryOfKind(kindUpdate); e.PrevHash = nil; return e },
		"add without subject":     func() *syncv1.ShareLogEntry { e := newEntryOfKind(kindAdd); e.SubjectRootSignKey = nil; return e },
		"remove without subject":  func() *syncv1.ShareLogEntry { e := newEntryOfKind(kindRemove); e.SubjectRootSignKey = nil; return e },
		"remove without prev key": func() *syncv1.ShareLogEntry { e := newEntryOfKind(kindRemove); e.PrevKeySeal = nil; return e },
		"remove at epoch zero":    func() *syncv1.ShareLogEntry { e := newEntryOfKind(kindRemove); e.Epoch = 0; return e },
		"rotate without prev key": func() *syncv1.ShareLogEntry { e := newEntryOfKind(kindRotate); e.PrevKeySeal = nil; return e },
		"rotate with subject": func() *syncv1.ShareLogEntry {
			e := newEntryOfKind(kindRotate)
			e.SubjectRootSignKey = bytes.Repeat([]byte{7}, 32)
			return e
		},
		"update with subject": func() *syncv1.ShareLogEntry {
			e := newEntryOfKind(kindUpdate)
			e.SubjectRootSignKey = bytes.Repeat([]byte{7}, 32)
			return e
		},
		"close with subject": func() *syncv1.ShareLogEntry {
			e := newEntryOfKind(kindClose)
			e.SubjectRootSignKey = bytes.Repeat([]byte{7}, 32)
			return e
		},
		"create over 16 KiB": func() *syncv1.ShareLogEntry {
			e := newEntryOfKind(kindCreate)
			e.EncOwnerBody = make([]byte, syncprotocol.MaxEncSize+1)
			return e
		},
		"update over 16 KiB": func() *syncv1.ShareLogEntry {
			e := newEntryOfKind(kindUpdate)
			e.EncOwnerBody = make([]byte, syncprotocol.MaxEncSize+1)
			return e
		},
		"long share body": func() *syncv1.ShareLogEntry {
			e := newEntryOfKind(kindUpdate)
			e.EncShareBody = make([]byte, syncprotocol.MaxEncShareBody+1)
			return e
		},
	} {
		if err := syncprotocol.CheckShareLogEntry(change()); !errors.Is(err, syncprotocol.ErrInvalidShareLogEntry) {
			t.Errorf("%s: error = %v, want ErrInvalidShareLogEntry", name, err)
		}
	}
}

func TestCheckShareLogEntryReportsAMissingEntry(t *testing.T) {
	t.Parallel()
	err := syncprotocol.CheckShareLogEntry(nil)
	if !errors.Is(err, syncprotocol.ErrInvalidShareLogEntry) || err.Error() != "the share log entry is invalid: it is missing" {
		t.Errorf("CheckShareLogEntry(nil) = %v, want a missing entry error", err)
	}
}

func TestCheckShareLogEntry_AcceptsAKeyCommitmentOnlyOnTheEntriesThatSetAKey(t *testing.T) {
	t.Parallel()
	for name, change := range map[string]func() *syncv1.ShareLogEntry{
		"create without commitment": func() *syncv1.ShareLogEntry { e := newEntryOfKind(kindCreate); e.KeyCommitment = nil; return e },
		"remove without commitment": func() *syncv1.ShareLogEntry { e := newEntryOfKind(kindRemove); e.KeyCommitment = nil; return e },
		"rotate without commitment": func() *syncv1.ShareLogEntry { e := newEntryOfKind(kindRotate); e.KeyCommitment = nil; return e },
		"rotate with a short commitment": func() *syncv1.ShareLogEntry {
			e := newEntryOfKind(kindRotate)
			e.KeyCommitment = e.GetKeyCommitment()[:31]
			return e
		},
		"create with a long commitment": func() *syncv1.ShareLogEntry {
			e := newEntryOfKind(kindCreate)
			e.KeyCommitment = append(e.GetKeyCommitment(), 0)
			return e
		},
		"add with commitment": func() *syncv1.ShareLogEntry {
			e := newEntryOfKind(kindAdd)
			e.KeyCommitment = bytes.Repeat([]byte{12}, 32)
			return e
		},
		"update with commitment": func() *syncv1.ShareLogEntry {
			e := newEntryOfKind(kindUpdate)
			e.KeyCommitment = bytes.Repeat([]byte{12}, 32)
			return e
		},
		"close with commitment": func() *syncv1.ShareLogEntry {
			e := newEntryOfKind(kindClose)
			e.KeyCommitment = bytes.Repeat([]byte{12}, 32)
			return e
		},
	} {
		if err := syncprotocol.CheckShareLogEntry(change()); !errors.Is(err, syncprotocol.ErrInvalidShareLogEntry) {
			t.Errorf("%s: error = %v, want ErrInvalidShareLogEntry", name, err)
		}
	}
}

func TestCheckShareLogAppend_AcceptsTheSealsOfEveryKind(t *testing.T) {
	t.Parallel()
	for _, kind := range []syncv1.ShareLogKind{kindCreate, kindAdd, kindRemove, kindRotate, kindUpdate, kindClose} {
		if err := syncprotocol.CheckShareLogAppend(newAppendOfKind(kind)); err != nil {
			t.Errorf("%v: error = %v", kind, err)
		}
	}
	lastReader := newAppendOfKind(kindRemove)
	lastReader.Seals = nil
	if err := syncprotocol.CheckShareLogAppend(lastReader); err != nil {
		t.Errorf("the removal of the last reader, with no seal: error = %v", err)
	}
}

func TestCheckShareLogAppend_AcceptsASealForEachOfTheMostReaders(t *testing.T) {
	t.Parallel()
	rotate := newAppendOfKind(kindRotate)
	rotate.Seals = nil
	for i := range syncprotocol.MaxShareReaders {
		rotate.Seals = append(rotate.Seals, newSealOfReader(i))
	}
	rotate.Seals[0].Sealed = make([]byte, 256)

	if err := syncprotocol.CheckShareLogAppend(rotate); err != nil {
		t.Errorf("a rotation with %d seals: error = %v", len(rotate.GetSeals()), err)
	}
}

func TestCheckShareLogAppend_RefusesSealsThatAreNotTheProtocol(t *testing.T) {
	t.Parallel()
	tooMany := newAppendOfKind(kindRotate)
	tooMany.Seals = nil
	for i := range syncprotocol.MaxShareReaders + 1 {
		tooMany.Seals = append(tooMany.Seals, newSealOfReader(i))
	}
	for name, change := range map[string]func() *syncv1.AppendShareLogEntryRequest{
		"nil request": func() *syncv1.AppendShareLogEntryRequest { return nil },
		"no entry":    func() *syncv1.AppendShareLogEntryRequest { return &syncv1.AppendShareLogEntryRequest{} },
		"invalid entry": func() *syncv1.AppendShareLogEntryRequest {
			r := newAppendOfKind(kindUpdate)
			r.Entry.Version = 0
			return r
		},
		"add without seal": func() *syncv1.AppendShareLogEntryRequest {
			r := newAppendOfKind(kindAdd)
			r.Seals = nil
			return r
		},
		"add with two seals": func() *syncv1.AppendShareLogEntryRequest {
			r := newAppendOfKind(kindAdd)
			r.Seals = append(r.Seals, newSeal(8))
			return r
		},
		"add seal of another": func() *syncv1.AppendShareLogEntryRequest {
			r := newAppendOfKind(kindAdd)
			r.Seals = []*syncv1.ShareSeal{newSeal(8)}
			return r
		},
		"create with a seal": func() *syncv1.AppendShareLogEntryRequest {
			r := newAppendOfKind(kindCreate)
			r.Seals = []*syncv1.ShareSeal{newSeal(7)}
			return r
		},
		"update with a seal": func() *syncv1.AppendShareLogEntryRequest {
			r := newAppendOfKind(kindUpdate)
			r.Seals = []*syncv1.ShareSeal{newSeal(7)}
			return r
		},
		"close with a seal": func() *syncv1.AppendShareLogEntryRequest {
			r := newAppendOfKind(kindClose)
			r.Seals = []*syncv1.ShareSeal{newSeal(7)}
			return r
		},
		"more seals than the most readers": func() *syncv1.AppendShareLogEntryRequest { return tooMany },
		"empty sealed": func() *syncv1.AppendShareLogEntryRequest {
			r := newAppendOfKind(kindRotate)
			r.Seals[0].Sealed = nil
			return r
		},
		"long sealed": func() *syncv1.AppendShareLogEntryRequest {
			r := newAppendOfKind(kindRotate)
			r.Seals[0].Sealed = make([]byte, 257)
			return r
		},
		"short seal key": func() *syncv1.AppendShareLogEntryRequest {
			r := newAppendOfKind(kindRemove)
			r.Seals[0].ReaderRootSignKey = make([]byte, 31)
			return r
		},
	} {
		if err := syncprotocol.CheckShareLogAppend(change()); !errors.Is(err, syncprotocol.ErrInvalidShareLogEntry) {
			t.Errorf("%s: error = %v, want ErrInvalidShareLogEntry", name, err)
		}
	}
}

func newShareChange(left bool) *syncv1.ShareChange {
	revision := newRevision()
	revision.ShareRootId = bytes.Repeat([]byte{1}, 16)
	change := &syncv1.ShareChange{
		Change:      &syncv1.StoredRevision{Revision: revision, RevId: bytes.Repeat([]byte{9}, 32), Seq: 4},
		EncMetaHash: bytes.Repeat([]byte{3}, 32),
	}
	if left {
		change.Left, revision.EncMeta = true, nil
	}
	return change
}

func TestCheckShareRevision_AcceptsAHeadAndAStrippedHeadOfAFileThatLeft(t *testing.T) {
	t.Parallel()
	for name, change := range map[string]*syncv1.ShareChange{"head": newShareChange(false), "left": newShareChange(true)} {
		if err := syncprotocol.CheckShareRevision(change); err != nil {
			t.Errorf("%s: error = %v", name, err)
		}
	}
}

func TestCheckShareRevisionReportsAMissingChangeBeforeCheckingItsFields(t *testing.T) {
	t.Parallel()
	for _, change := range []*syncv1.ShareChange{nil, {}} {
		err := syncprotocol.CheckShareRevision(change)
		if !errors.Is(err, syncprotocol.ErrInvalidRevision) || err.Error() != "the revision is invalid: it is missing" {
			t.Errorf("CheckShareRevision(%v) = %v, want a missing revision error", change, err)
		}
	}
}

func TestCheckShareRevision_RefusesWhatCheckRevisionRefusesAndAMissingHash(t *testing.T) {
	t.Parallel()
	for name, change := range map[string]func() *syncv1.ShareChange{
		"short blob hash": func() *syncv1.ShareChange { c := newShareChange(false); c.Change.Revision.BlobHash = nil; return c },
		"no meta hash":    func() *syncv1.ShareChange { c := newShareChange(false); c.EncMetaHash = nil; return c },
		"short meta hash": func() *syncv1.ShareChange {
			c := newShareChange(true)
			c.EncMetaHash = c.GetEncMetaHash()[:31]
			return c
		},
		"empty meta not left": func() *syncv1.ShareChange { c := newShareChange(false); c.Change.Revision.EncMeta = nil; return c },
		"short signature":     func() *syncv1.ShareChange { c := newShareChange(true); c.Change.Revision.Signature = nil; return c },
	} {
		if err := syncprotocol.CheckShareRevision(change()); !errors.Is(err, syncprotocol.ErrInvalidRevision) {
			t.Errorf("%s: error = %v, want ErrInvalidRevision", name, err)
		}
	}
}

func newReaderChainsRequest(count int) *syncv1.GetShareReaderChainsRequest {
	keys := make([][]byte, count)
	for i := range keys {
		keys[i] = newSealOfReader(i).GetReaderRootSignKey()
	}
	return &syncv1.GetShareReaderChainsRequest{ShareRootId: bytes.Repeat([]byte{1}, 16), ReaderRootSignKeys: keys}
}

func TestCheckShareReaderChainsRequest_AcceptsOneToAHundredKeys(t *testing.T) {
	for _, count := range []int{1, syncprotocol.MaxShareReaderChains} {
		if err := syncprotocol.CheckShareReaderChainsRequest(newReaderChainsRequest(count)); err != nil {
			t.Errorf("%d keys: %v, want accepted", count, err)
		}
	}
}

func TestCheckShareReaderChainsRequest_RefusesAShapeThatIsNotTheProtocol(t *testing.T) {
	cases := map[string]func(*syncv1.GetShareReaderChainsRequest){
		"no keys": func(r *syncv1.GetShareReaderChainsRequest) { r.ReaderRootSignKeys = nil },
		"101 keys": func(r *syncv1.GetShareReaderChainsRequest) {
			r.ReaderRootSignKeys = newReaderChainsRequest(syncprotocol.MaxShareReaderChains + 1).GetReaderRootSignKeys()
		},
		"a short key": func(r *syncv1.GetShareReaderChainsRequest) {
			r.ReaderRootSignKeys[0] = r.GetReaderRootSignKeys()[0][:31]
		},
		"a key twice":      func(r *syncv1.GetShareReaderChainsRequest) { r.ReaderRootSignKeys[1] = r.GetReaderRootSignKeys()[0] },
		"a short share id": func(r *syncv1.GetShareReaderChainsRequest) { r.ShareRootId = r.GetShareRootId()[:15] },
	}
	for name, change := range cases {
		request := newReaderChainsRequest(2)
		change(request)
		if err := syncprotocol.CheckShareReaderChainsRequest(request); !errors.Is(err, syncprotocol.ErrInvalidReaderChainsRequest) {
			t.Errorf("%s: %v, want ErrInvalidReaderChainsRequest", name, err)
		}
	}
}
