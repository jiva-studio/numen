package download

import (
	"bytes"
	"errors"
	"io"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/transfer"
)

func TestForget_RemovesEntryOnlyWhenPresent(t *testing.T) {
	fileA := makeFileID(0x01)
	fileB := makeFileID(0x02)

	t.Run("read_error", func(t *testing.T) {
		h := newUnitHarness()
		h.entries.readErr = errUnitReadEnt

		err := h.use.Forget(t.Context(), unitVault, fileA)
		if !errors.Is(err, errUnitReadEnt) {
			t.Fatalf("err = %v, want %v", err, errUnitReadEnt)
		}
		if h.entries.writeCalls != 0 {
			t.Fatalf("writeCalls = %d, want 0", h.entries.writeCalls)
		}
	})

	t.Run("missing_entry_skips_write", func(t *testing.T) {
		h := newUnitHarness()
		h.entries.byVault[unitVault] = []transfer.DownloadEntry{{FileID: fileB}}

		if err := h.use.Forget(t.Context(), unitVault, fileA); err != nil {
			t.Fatalf("Forget() error = %v", err)
		}
		if h.entries.writeCalls != 0 {
			t.Fatalf("writeCalls = %d, want 0", h.entries.writeCalls)
		}
	})

	t.Run("present_entry_removed_and_others_kept", func(t *testing.T) {
		h := newUnitHarness()
		h.entries.byVault[unitVault] = []transfer.DownloadEntry{{FileID: fileA}, {FileID: fileB}}

		if err := h.use.Forget(t.Context(), unitVault, fileA); err != nil {
			t.Fatalf("Forget() error = %v", err)
		}
		if h.entries.writeCalls != 1 {
			t.Fatalf("writeCalls = %d, want 1", h.entries.writeCalls)
		}
		got := h.entries.byVault[unitVault]
		if len(got) != 1 || !bytes.Equal(got[0].FileID, fileB) {
			t.Fatalf("entries = %+v, want only fileB", got)
		}
	})

	t.Run("write_error", func(t *testing.T) {
		h := newUnitHarness()
		h.entries.byVault[unitVault] = []transfer.DownloadEntry{{FileID: fileA}}
		h.entries.writeErr = errUnitWriteEnt

		err := h.use.Forget(t.Context(), unitVault, fileA)
		if !errors.Is(err, errUnitWriteEnt) {
			t.Fatalf("err = %v, want %v", err, errUnitWriteEnt)
		}
	})
}

func TestDiscard_DeletesStagedFileAndRemovesEntry(t *testing.T) {
	fileA := makeFileID(0x0a)
	fileB := makeFileID(0x0b)
	nameA := note.GetStoredName(fileA)

	t.Run("success", func(t *testing.T) {
		h := newUnitHarness()
		h.host.storeFor(unitVault).files[nameA] = []byte("data")
		h.entries.byVault[unitVault] = []transfer.DownloadEntry{{FileID: fileA, StagedName: nameA}, {FileID: fileB}}

		if err := h.use.Discard(t.Context(), unitVault, fileA); err != nil {
			t.Fatalf("Discard() error = %v", err)
		}
		if _, exists := h.host.storeFor(unitVault).files[nameA]; exists {
			t.Fatal("staged file still exists after Discard")
		}
		got := h.entries.byVault[unitVault]
		if len(got) != 1 || !bytes.Equal(got[0].FileID, fileB) {
			t.Fatalf("entries = %+v, want only fileB", got)
		}
	})

	t.Run("read_error_stops_before_delete", func(t *testing.T) {
		h := newUnitHarness()
		h.entries.readErr = errUnitReadEnt

		err := h.use.Discard(t.Context(), unitVault, fileA)
		if !errors.Is(err, errUnitReadEnt) {
			t.Fatalf("err = %v, want %v", err, errUnitReadEnt)
		}
		if len(h.host.storeFor(unitVault).deleteCalls) != 0 {
			t.Fatal("expected no Delete call when ReadDownloads fails")
		}
	})

	t.Run("joins_delete_and_write_errors", func(t *testing.T) {
		h := newUnitHarness()
		h.host.storeFor(unitVault).deleteAny = errUnitStoreDel
		h.entries.writeErr = errUnitWriteEnt

		err := h.use.Discard(t.Context(), unitVault, fileA)
		if !errors.Is(err, errUnitStoreDel) || !errors.Is(err, errUnitWriteEnt) {
			t.Fatalf("err = %v, want both delete and write errors", err)
		}
	})
}

func TestSweep_CleansUnnamedStagedAndUnkeptFetchFiles(t *testing.T) {
	t.Run("list_error", func(t *testing.T) {
		h := newUnitHarness()
		h.host.storeFor(unitVault).listErr = errUnitStoreList

		if err := h.use.Sweep(t.Context(), unitVault); !errors.Is(err, errUnitStoreList) {
			t.Fatalf("err = %v, want %v", err, errUnitStoreList)
		}
	})

	t.Run("read_downloads_error", func(t *testing.T) {
		h := newUnitHarness()
		h.entries.readErr = errUnitReadEnt

		if err := h.use.Sweep(t.Context(), unitVault); !errors.Is(err, errUnitReadEnt) {
			t.Fatalf("err = %v, want %v", err, errUnitReadEnt)
		}
	})

	t.Run("no_fetch_files_skips_absent_and_records_lookup", func(t *testing.T) {
		h := newUnitHarness()
		store := h.host.storeFor(unitVault)
		store.files["named.part"] = []byte("1")
		store.files["orphan.part"] = []byte("2")
		store.files["held.part"] = []byte("3")
		store.files["notes.json"] = []byte("{}")
		h.entries.byVault[unitVault] = []transfer.DownloadEntry{{FileID: makeFileID(1), StagedName: "named.part"}}
		release := h.use.Hold(unitVault, "held.part")
		defer release()

		if err := h.use.Sweep(t.Context(), unitVault); err != nil {
			t.Fatalf("Sweep() error = %v", err)
		}
		if h.host.absentFor(unitVault).listCalls != 0 || h.records.readCalls != 0 {
			t.Fatalf("unexpected lookups: absent=%d records=%d", h.host.absentFor(unitVault).listCalls, h.records.readCalls)
		}
		if _, ok := store.files["orphan.part"]; ok {
			t.Error("expected orphan.part to be deleted")
		}
		for _, kept := range []string{"named.part", "held.part", "notes.json"} {
			if _, ok := store.files[kept]; !ok {
				t.Errorf("expected %s to be kept", kept)
			}
		}
	})

	t.Run("fetch_files_kept_only_when_absent_record_matches_or_held", func(t *testing.T) {
		h := newUnitHarness()
		store := h.host.storeFor(unitVault)
		keptBlob := []byte{0xaa, 0xbb}
		presentBlob := []byte{0xcc, 0xdd}
		keptFetch := note.GetFetchPartName(keptBlob)
		presentFetch := note.GetFetchPartName(presentBlob)
		plainFetch := note.GetFetchPlainName(makeFileID(0x55))
		heldFetch := "fetch-held.part"

		store.files[keptFetch] = []byte("partial-absent")
		store.files[presentFetch] = []byte("partial-present")
		store.files[plainFetch] = []byte("plain-leftover")
		store.files[heldFetch] = []byte("in-flight")
		h.host.absentFor(unitVault).files = []host.AbsentFile{{Path: "Books/Kept.pdf"}}
		h.records.byVault[unitVault] = []transfer.FileRecord{
			{Path: "Books/Kept.pdf", BlobID: keptBlob},
			{Path: "Books/Present.pdf", BlobID: presentBlob},
		}
		release := h.use.Hold(unitVault, heldFetch)
		defer release()

		if err := h.use.Sweep(t.Context(), unitVault); err != nil {
			t.Fatalf("Sweep() error = %v", err)
		}
		for _, kept := range []string{keptFetch, heldFetch} {
			if _, ok := store.files[kept]; !ok {
				t.Errorf("expected %s to be kept", kept)
			}
		}
		for _, removed := range []string{presentFetch, plainFetch} {
			if _, ok := store.files[removed]; ok {
				t.Errorf("expected %s to be deleted", removed)
			}
		}
	})

	t.Run("absent_lookup_error_keeps_fetch_files_but_deletes_orphan_part", func(t *testing.T) {
		h := newUnitHarness()
		store := h.host.storeFor(unitVault)
		store.files["orphan.part"] = []byte("1")
		store.files["fetch-abcd.part"] = []byte("2")
		h.host.absentFor(unitVault).listErr = errUnitAbsent

		err := h.use.Sweep(t.Context(), unitVault)
		if !errors.Is(err, errUnitAbsent) {
			t.Fatalf("err = %v, want %v", err, errUnitAbsent)
		}
		if _, ok := store.files["orphan.part"]; ok {
			t.Error("expected orphan.part to still be deleted")
		}
		if _, ok := store.files["fetch-abcd.part"]; !ok {
			t.Error("expected fetch-abcd.part to be kept when absent list fails")
		}
	})

	t.Run("records_lookup_error_keeps_fetch_files_but_deletes_orphan_part", func(t *testing.T) {
		h := newUnitHarness()
		store := h.host.storeFor(unitVault)
		store.files["orphan.part"] = []byte("1")
		store.files["fetch-abcd.part"] = []byte("2")
		h.records.readErr = errUnitRecords

		err := h.use.Sweep(t.Context(), unitVault)
		if !errors.Is(err, errUnitRecords) {
			t.Fatalf("err = %v, want %v", err, errUnitRecords)
		}
		if _, ok := store.files["orphan.part"]; ok {
			t.Error("expected orphan.part to still be deleted")
		}
		if _, ok := store.files["fetch-abcd.part"]; !ok {
			t.Error("expected fetch-abcd.part to be kept when records read fails")
		}
	})

	t.Run("delete_error_joins_and_continues", func(t *testing.T) {
		h := newUnitHarness()
		store := h.host.storeFor(unitVault)
		store.files["a.part"] = []byte("1")
		store.files["b.part"] = []byte("2")
		store.deleteErr["a.part"] = errUnitStoreDel

		err := h.use.Sweep(t.Context(), unitVault)
		if !errors.Is(err, errUnitStoreDel) {
			t.Fatalf("err = %v, want %v", err, errUnitStoreDel)
		}
		if _, ok := store.files["b.part"]; ok {
			t.Error("expected b.part to be deleted even when a.part delete fails")
		}
	})
}

type scriptedReader struct {
	reads []struct {
		data []byte
		err  error
	}
	idx int
}

func (r *scriptedReader) Read(p []byte) (int, error) {
	if r.idx >= len(r.reads) {
		return 0, io.EOF
	}
	cur := r.reads[r.idx]
	r.idx++
	return copy(p, cur.data), cur.err
}

func TestByteCounter_TracksBytesAndEndedFlag(t *testing.T) {
	src := &scriptedReader{
		reads: []struct {
			data []byte
			err  error
		}{
			{data: []byte("abc"), err: nil},
			{data: []byte("de"), err: io.EOF},
			{data: []byte("f"), err: nil},
		},
	}
	counter := &byteCounter{source: src, want: 10}
	buf := make([]byte, 8)

	n, err := counter.Read(buf)
	if n != 3 || err != nil || counter.count != 3 || counter.isEnded {
		t.Fatalf("after read 1: n=%d err=%v count=%d ended=%v", n, err, counter.count, counter.isEnded)
	}
	n, err = counter.Read(buf)
	if n != 2 || !errors.Is(err, io.EOF) || counter.count != 5 || !counter.isEnded {
		t.Fatalf("after read 2: n=%d err=%v count=%d ended=%v", n, err, counter.count, counter.isEnded)
	}
	n, err = counter.Read(buf)
	if n != 1 || err != nil || counter.count != 6 || !counter.isEnded {
		t.Fatalf("after read 3: n=%d err=%v count=%d ended=%v (isEnded must stay true)", n, err, counter.count, counter.isEnded)
	}
}
