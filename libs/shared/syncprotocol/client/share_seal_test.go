package client_test

import (
	"bytes"
	"errors"
	"testing"

	"connectrpc.com/connect"

	"github.com/jiva-studio/numen/libs/shared/accountprotocol"
	"github.com/jiva-studio/numen/libs/shared/syncprotocol"
	syncv1 "github.com/jiva-studio/numen/libs/shared/syncprotocol/gen/numen/sync/v1"
)

func TestAppendShareLogEntry_SendsTheSealsNextToTheEntry(t *testing.T) {
	t.Parallel()
	stub, address := serveShareStub(t, accountprotocol.Version)
	stub.appended = &syncv1.AppendShareLogEntryResponse{Committed: true}
	entry := newLogEntry(4)
	entry.Kind, entry.KeyCommitment = syncv1.ShareLogKind_SHARE_LOG_KIND_ROTATE, bytes.Repeat([]byte{12}, 32)
	seals := []*syncv1.ShareSeal{
		{ReaderRootSignKey: bytes.Repeat([]byte{7}, 32), Sealed: []byte("sealed to Anna")},
		{ReaderRootSignKey: bytes.Repeat([]byte{8}, 32), Sealed: []byte("sealed to Bo")},
	}

	if _, err := newShareClient(address).AppendShareLogEntry(t.Context(), entry, seals); err != nil {
		t.Fatal(err)
	}

	stub.mu.Lock()
	defer stub.mu.Unlock()
	if len(stub.appends) != 1 {
		t.Fatalf("the server saw %d appends, want 1", len(stub.appends))
	}
	sent := stub.appends[0]
	if !bytes.Equal(sent.GetEntry().GetKeyCommitment(), entry.GetKeyCommitment()) {
		t.Errorf("key commitment = %x, want %x", sent.GetEntry().GetKeyCommitment(), entry.GetKeyCommitment())
	}
	if len(sent.GetSeals()) != 2 || string(sent.GetSeals()[0].GetSealed()) != "sealed to Anna" ||
		!bytes.Equal(sent.GetSeals()[1].GetReaderRootSignKey(), bytes.Repeat([]byte{8}, 32)) {
		t.Errorf("seals = %v, want the seals of Anna and Bo in order", sent.GetSeals())
	}
}

func TestGetShareLog_ReturnsTheSealOfTheReaderFromTheLastPage(t *testing.T) {
	t.Parallel()
	stub, address := serveShareStub(t, accountprotocol.Version)
	stub.pages = [][]*syncv1.ShareLogEntry{{newLogEntry(1), newLogEntry(2)}, {newLogEntry(3)}}
	stub.seals = []*syncv1.ReaderSeal{nil, {Epoch: 3, Sealed: []byte("the key of epoch 3")}}

	got, err := newShareClient(address).GetShareLog(t.Context(), bytes.Repeat([]byte{1}, 16), 0)
	if err != nil {
		t.Fatal(err)
	}

	if len(got.GetEntries()) != 3 || string(got.GetOwnerChain()) != "chain of the owner" {
		t.Errorf("log = %v, want versions 1 to 3 and the chain of the owner", got)
	}
	if seal := got.GetReaderSeal(); seal.GetEpoch() != 3 || string(seal.GetSealed()) != "the key of epoch 3" {
		t.Errorf("seal = %v, want the seal of epoch 3 of the last page", seal)
	}
}

func TestGetShareLog_ReadsNoSealFromAPageWithMoreAfterIt(t *testing.T) {
	t.Parallel()
	stub, address := serveShareStub(t, accountprotocol.Version)
	stub.pages = [][]*syncv1.ShareLogEntry{{newLogEntry(1)}, {newLogEntry(2)}}
	stub.seals = []*syncv1.ReaderSeal{{Epoch: 0, Sealed: []byte("the key of epoch 0")}, nil}

	got, err := newShareClient(address).GetShareLog(t.Context(), bytes.Repeat([]byte{1}, 16), 0)
	if err != nil {
		t.Fatal(err)
	}

	if got.GetReaderSeal() != nil {
		t.Errorf("seal = %v, want none: the last page carries none", got.GetReaderSeal())
	}
}

func TestShareClient_ReadsAShareWithTheMostReadersAndNamesTheNumber(t *testing.T) {
	t.Parallel()
	stub, address := serveShareStub(t, accountprotocol.Version)
	stub.fail = newDetailedError(t, connect.CodeResourceExhausted, &syncv1.ShareFull{MaxReaders: 10_000})
	entry := &syncv1.ShareLogEntry{Kind: syncv1.ShareLogKind_SHARE_LOG_KIND_ADD_READER}

	_, err := newShareClient(address).AppendShareLogEntry(t.Context(), entry, nil)

	full, isFull := errors.AsType[syncprotocol.ShareFullError](err)
	if !isFull || full.MaxReaders != 10_000 || !errors.Is(err, syncprotocol.ErrShareFull) {
		t.Errorf("error = %v, want ShareFullError of 10000 readers that is ErrShareFull", err)
	}
	if errors.Is(err, syncprotocol.ErrReaderRefused) || errors.As(err, new(accountprotocol.RateLimitedError)) {
		t.Errorf("error = %v reads as a refused reader or a rate limit", err)
	}
}

func TestShareClient_ReadsAFullShareLogAndNamesTheBound(t *testing.T) {
	t.Parallel()
	for _, bound := range []string{"share_entries", "share_bytes", "account_entries", "account_bytes"} {
		stub, address := serveShareStub(t, accountprotocol.Version)
		stub.fail = newDetailedError(t, connect.CodeResourceExhausted, &syncv1.LogFull{Bound: bound})
		entry := &syncv1.ShareLogEntry{Kind: syncv1.ShareLogKind_SHARE_LOG_KIND_ROTATE}

		_, err := newShareClient(address).AppendShareLogEntry(t.Context(), entry, nil)

		full, isFull := errors.AsType[syncprotocol.LogFullError](err)
		if !isFull || full.Bound != bound || !errors.Is(err, syncprotocol.ErrLogFull) {
			t.Errorf("%s: error = %v, want LogFullError of the bound that is ErrLogFull", bound, err)
		}
		if errors.As(err, new(accountprotocol.RateLimitedError)) {
			t.Errorf("%s: error = %v reads as a rate limit", bound, err)
		}
	}
}
