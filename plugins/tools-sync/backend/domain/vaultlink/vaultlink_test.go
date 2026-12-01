package vaultlink_test

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/vaultlink"
)

func TestLink_HasTheKeysOfLinkJSON(t *testing.T) {
	link := vaultlink.Link{
		Server: "https://sync.example.com", RemoteVaultID: "0a0b0c", SealedKey: []byte{1, 2, 3}, CatalogName: "Test", ServerSeq: 7,
		FeedCursor: vaultlink.FeedCursor{FeedID: "feed-1", Seq: 9},
	}

	raw, err := json.Marshal(link)
	if err != nil {
		t.Fatal(err)
	}

	var keys map[string]json.RawMessage
	if err := json.Unmarshal(raw, &keys); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"server", "remoteVaultId", "sealedKey", "catalogName", "serverSeq", "feedCursor"} {
		if _, ok := keys[key]; !ok {
			t.Errorf("link.json has no key %q in %s", key, raw)
		}
	}
	if len(keys) != 6 {
		t.Errorf("link.json has %d keys, want 6: %s", len(keys), raw)
	}
	var cursor map[string]any
	if err := json.Unmarshal(keys["feedCursor"], &cursor); err != nil {
		t.Fatal(err)
	}
	if cursor["feedId"] != "feed-1" || cursor["seq"] != float64(9) {
		t.Errorf("feedCursor = %v, want feedId feed-1 and seq 9", cursor)
	}
}

func TestLink_ReadsBackWhatItWrote(t *testing.T) {
	link := vaultlink.Link{
		RemoteVaultID: "0a0b0c", SealedKey: []byte{1, 2, 3}, CatalogName: "Test", ServerSeq: 7,
		FeedCursor: vaultlink.FeedCursor{FeedID: "feed-1", Seq: 9},
	}
	raw, err := json.Marshal(link)
	if err != nil {
		t.Fatal(err)
	}

	var read vaultlink.Link
	if err := json.Unmarshal(raw, &read); err != nil {
		t.Fatal(err)
	}

	if read.RemoteVaultID != link.RemoteVaultID || string(read.SealedKey) != string(link.SealedKey) || read.CatalogName != "Test" ||
		read.ServerSeq != 7 || read.FeedCursor != link.FeedCursor {
		t.Errorf("link = %+v, want %+v", read, link)
	}
}

func TestReceived_IsRegressed_RefusesAnyVersionBelowTheNewestAndAnotherRevisionOfTheSameVersion(t *testing.T) {
	t.Parallel()
	received := vaultlink.ShareRecord{}
	file := []byte{1}
	for version := uint64(1); version <= 20; version++ {
		received.RecordRevision(file, []byte{byte(version)}, version)
	}

	for name, one := range map[string]struct {
		revID     []byte
		version   uint64
		regressed bool
	}{
		"the first version":          {[]byte{1}, 1, true},
		"a version of the middle":    {[]byte{10}, 10, true},
		"the same revision again":    {[]byte{20}, 20, false},
		"another revision of it":     {[]byte{99}, 20, true},
		"a newer version":            {[]byte{21}, 21, false},
		"a removal below the newest": {[]byte{50}, 3, true},
	} {
		if got := received.IsRegressed(file, one.revID, one.version); got != one.regressed {
			t.Errorf("%s: IsRegressed = %v, want %v", name, got, one.regressed)
		}
	}
	if received.IsRegressed([]byte{2}, []byte{1}, 1) {
		t.Error("a file the share never served is regressed")
	}
	if received.IsRegressed([]byte{2}, []byte{1}, 0) {
		t.Error("an unseen file at version 0 is regressed")
	}
}

func TestCatalogBody_GetKeysAndCodec(t *testing.T) {
	t.Parallel()
	legacy := vaultlink.CatalogBody{LocalID: "loc-1", Name: "Notes", Key: []byte{1, 2, 3}}
	gotLegacy := legacy.GetKeys()
	if len(gotLegacy) != 1 || gotLegacy[0].Epoch != 0 || !bytes.Equal(gotLegacy[0].Key, []byte{1, 2, 3}) {
		t.Fatalf("legacy GetKeys() = %+v, want single epoch 0 key", gotLegacy)
	}

	multi := vaultlink.CatalogBody{
		LocalID: "loc-2",
		Name:    "Work",
		Keys:    []vaultlink.VaultKey{{Epoch: 2, Key: []byte{4, 5}}},
	}
	gotMulti := multi.GetKeys()
	if len(gotMulti) != 1 || gotMulti[0].Epoch != 2 || !bytes.Equal(gotMulti[0].Key, []byte{4, 5}) {
		t.Fatalf("multi GetKeys() = %+v, want explicit keys", gotMulti)
	}

	raw, err := multi.Encode()
	if err != nil {
		t.Fatalf("Encode() error = %v", err)
	}
	parsed, err := vaultlink.ParseCatalogBody(raw)
	if err != nil {
		t.Fatalf("ParseCatalogBody() error = %v", err)
	}
	if parsed.LocalID != "loc-2" || parsed.Name != "Work" || len(parsed.Keys) != 1 || parsed.Keys[0].Epoch != 2 {
		t.Errorf("ParseCatalogBody() = %+v, want %+v", parsed, multi)
	}

	_, err = vaultlink.ParseCatalogBody([]byte("{invalid"))
	if syntaxErr, ok := errors.AsType[*json.SyntaxError](err); !ok || syntaxErr == nil {
		t.Errorf("ParseCatalogBody(invalid) error = %v, want wrapped *json.SyntaxError", err)
	}
}

func TestContextsAndIsRemoteID(t *testing.T) {
	t.Parallel()
	vaultID := []byte{0xaa, 0xbb}
	wantCatalog := binary.BigEndian.AppendUint64(append([]byte("numen-sync/catalog/v1"), vaultID...), 7)
	if got := vaultlink.GetCatalogContext(vaultID, 7); !bytes.Equal(got, wantCatalog) {
		t.Errorf("GetCatalogContext() = %x, want %x", got, wantCatalog)
	}

	wantState := append([]byte("numen-sync/state-key/v1"), vaultID...)
	if got := vaultlink.GetStateKeyContext(vaultID); !bytes.Equal(got, wantState) {
		t.Errorf("GetStateKeyContext() = %x, want %x", got, wantState)
	}

	wantEpoch := binary.BigEndian.AppendUint32(append([]byte("numen-sync/state-key/v1"), vaultID...), 3)
	if got := vaultlink.GetEpochKeyContext(vaultID, 3); !bytes.Equal(got, wantEpoch) {
		t.Errorf("GetEpochKeyContext() = %x, want %x", got, wantEpoch)
	}

	if !vaultlink.IsRemoteID("0a0b0c") {
		t.Error("IsRemoteID(0a0b0c) = false, want true")
	}
	if vaultlink.IsRemoteID("not-hex") {
		t.Error("IsRemoteID(not-hex) = true, want false")
	}
}

type stubSealer struct {
	failSealAt int
	failOpenAt int
	sealErr    error
	openErr    error
	sealCalls  int
	openCalls  int
}

func (s *stubSealer) SealData(_ context.Context, dataContext, plain []byte) ([]byte, error) {
	s.sealCalls++
	if s.failSealAt == s.sealCalls {
		return nil, s.sealErr
	}
	return append(append([]byte(nil), dataContext...), plain...), nil
}

func (s *stubSealer) OpenData(_ context.Context, dataContext, sealed []byte) ([]byte, error) {
	s.openCalls++
	if s.failOpenAt == s.openCalls {
		return nil, s.openErr
	}
	if !bytes.HasPrefix(sealed, dataContext) {
		return nil, errors.New("context mismatch")
	}
	return append([]byte(nil), sealed[len(dataContext):]...), nil
}

func TestSealAndOpenKeys(t *testing.T) {
	t.Parallel()
	remoteID := []byte{0x01, 0x02}
	keys := []vaultlink.VaultKey{
		{Epoch: 0, Key: []byte("k0")},
		{Epoch: 1, Key: []byte("k1")},
		{Epoch: 2, Key: []byte("k2")},
	}

	if _, _, err := vaultlink.SealKeys(t.Context(), &stubSealer{}, remoteID, nil); err == nil {
		t.Fatal("SealKeys(empty) error = nil, want error")
	}

	errFirst := errors.New("seal first failed")
	if _, _, err := vaultlink.SealKeys(t.Context(), &stubSealer{failSealAt: 1, sealErr: errFirst}, remoteID, keys); !errors.Is(err, errFirst) {
		t.Errorf("SealKeys(fail first) error = %v, want %v", err, errFirst)
	}

	errLater := errors.New("seal later failed")
	if _, _, err := vaultlink.SealKeys(t.Context(), &stubSealer{failSealAt: 2, sealErr: errLater}, remoteID, keys); !errors.Is(err, errLater) {
		t.Errorf("SealKeys(fail later) error = %v, want %v", err, errLater)
	}

	sealer := &stubSealer{}
	first, later, err := vaultlink.SealKeys(t.Context(), sealer, remoteID, keys)
	if err != nil {
		t.Fatalf("SealKeys() error = %v", err)
	}
	if len(later) != 2 || later[0].Epoch != 1 || later[1].Epoch != 2 {
		t.Fatalf("later keys = %+v, want epochs 1 and 2", later)
	}

	link := vaultlink.Link{
		RemoteVaultID: hex.EncodeToString(remoteID),
		SealedKey:     first,
		LaterKeys:     later,
	}
	opened, err := vaultlink.OpenKeys(t.Context(), sealer, link)
	if err != nil {
		t.Fatalf("OpenKeys() error = %v", err)
	}
	if len(opened) != 3 || opened[0].Epoch != 0 || !bytes.Equal(opened[0].Key, []byte("k0")) ||
		opened[1].Epoch != 1 || !bytes.Equal(opened[1].Key, []byte("k1")) ||
		opened[2].Epoch != 2 || !bytes.Equal(opened[2].Key, []byte("k2")) {
		t.Errorf("OpenKeys() = %+v, want %+v", opened, keys)
	}

	badLink := link
	badLink.RemoteVaultID = "zz"
	_, err = vaultlink.OpenKeys(t.Context(), sealer, badLink)
	if badByte, ok := errors.AsType[hex.InvalidByteError](err); !ok || badByte != 'z' {
		t.Errorf("OpenKeys(bad hex) error = %v, want wrapped hex.InvalidByteError", err)
	}

	errOpenFirst := errors.New("open first failed")
	if _, err := vaultlink.OpenKeys(t.Context(), &stubSealer{failOpenAt: 1, openErr: errOpenFirst}, link); !errors.Is(err, errOpenFirst) {
		t.Errorf("OpenKeys(fail first) error = %v, want %v", err, errOpenFirst)
	}

	errOpenLater := errors.New("open later failed")
	if _, err := vaultlink.OpenKeys(t.Context(), &stubSealer{failOpenAt: 2, openErr: errOpenLater}, link); !errors.Is(err, errOpenLater) {
		t.Errorf("OpenKeys(fail later) error = %v, want %v", err, errOpenLater)
	}
}

func TestGetNewestEpoch(t *testing.T) {
	t.Parallel()
	if got := vaultlink.GetNewestEpoch(nil); got != 0 {
		t.Errorf("GetNewestEpoch(nil) = %d, want 0", got)
	}
	keys := []vaultlink.VaultKey{{Epoch: 2}, {Epoch: 5}, {Epoch: 1}}
	if got := vaultlink.GetNewestEpoch(keys); got != 5 {
		t.Errorf("GetNewestEpoch() = %d, want 5", got)
	}
}

func TestLink_ReplacesAndMergesFloorsAndRetentionConstant(t *testing.T) {
	t.Parallel()
	if vaultlink.FloorRetention != 17520*time.Hour {
		t.Errorf("FloorRetention = %v, want 17520h", vaultlink.FloorRetention)
	}

	id0 := []byte{0}
	id1 := []byte{1}
	id2 := []byte{2}
	id3 := []byte{3}
	var link vaultlink.Link
	link.AddRemoved(vaultlink.RemovedFile{FileID: id1, Path: "a.md", Version: 1, RemovedAt: 100})
	link.AddRemoved(vaultlink.RemovedFile{FileID: id2, Path: "b.md", Version: 2, RemovedAt: 100})
	link.AddRemoved(vaultlink.RemovedFile{FileID: id1, Path: "a.md", Version: 3, RemovedAt: 200})
	if len(link.Removed) != 2 || link.GetFloor(id1) != 3 {
		t.Fatalf("Removed = %+v, want 2 entries with id1 at version 3", link.Removed)
	}

	link.AddRetired(vaultlink.RetiredFile{FileID: id0, Version: 10, RemovedAt: 50})
	link.AddRetired(vaultlink.RetiredFile{FileID: id1, Version: 5, RemovedAt: 100})
	link.AddRetired(vaultlink.RetiredFile{FileID: id2, Version: 3, RemovedAt: 100})
	link.AddRetired(vaultlink.RetiredFile{FileID: id1, Version: 5, RemovedAt: 150})
	if len(link.Retired) != 3 {
		t.Fatalf("Retired = %+v, want 3 entries after replacing id1", link.Retired)
	}

	link.MergeRetired([]vaultlink.RetiredFile{
		{FileID: id0, Version: 9, RemovedAt: 999},
		{FileID: id1, Version: 4, RemovedAt: 999},
		{FileID: id1, Version: 5, RemovedAt: 888},
		{FileID: id2, Version: 6, RemovedAt: 300},
		{FileID: id3, Version: 2, RemovedAt: 400},
	})
	if len(link.Retired) != 4 {
		t.Fatalf("Retired len = %d, want 4", len(link.Retired))
	}
	if link.GetFloor(id0) != 10 || link.GetFloor(id1) != 5 || link.GetFloor(id2) != 6 || link.GetFloor(id3) != 2 {
		t.Errorf("floors = (%d, %d, %d, %d), want (10, 5, 6, 2)", link.GetFloor(id0), link.GetFloor(id1), link.GetFloor(id2), link.GetFloor(id3))
	}
	for _, r := range link.Retired {
		if bytes.Equal(r.FileID, id1) && r.RemovedAt != 150 {
			t.Errorf("id1 RemovedAt = %d, want 150 (equal version must not overwrite)", r.RemovedAt)
		}
	}

	start := time.Date(2026, time.November, 23, 12, 0, 0, 0, time.UTC)
	var pruneLink vaultlink.Link
	pruneLink.AddRemoved(vaultlink.CreateRemovedFile(id1, "a.md", nil, 1, start))
	pruneLink.AddRetired(vaultlink.CreateRetiredFile(id2, 2, start))
	pruneLink.PruneFloors(start.Add(17520*time.Hour + time.Second))
	if len(pruneLink.Removed) != 0 || len(pruneLink.Retired) != 0 {
		t.Errorf("after prune len(Removed)=%d len(Retired)=%d, want 0 and 0", len(pruneLink.Removed), len(pruneLink.Retired))
	}

	errMissing := vaultlink.FolderMissingError{Name: "Notes", Path: "/tmp/notes"}
	if got := errMissing.Error(); got != "the folder /tmp/notes of the vault Notes is missing" {
		t.Errorf("FolderMissingError.Error() = %q", got)
	}
}
