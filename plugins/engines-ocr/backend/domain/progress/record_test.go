package progress

import "testing"

func TestRecordIsForChecksHashAndRecipe(t *testing.T) {
	var nilRec *Record
	if nilRec.IsFor("h1", "r1") {
		t.Fatal("nil record matched")
	}
	rec := &Record{InputHash: "h1", Recipe: "r1"}
	if !rec.IsFor("h1", "r1") {
		t.Fatal("matching hash and recipe returned false")
	}
	if rec.IsFor("h2", "r1") {
		t.Fatal("mismatched hash returned true")
	}
	if rec.IsFor("h1", "r2") {
		t.Fatal("mismatched recipe returned true")
	}
}

func TestRecordAndVersionNamesHashThePath(t *testing.T) {
	recName := GetRecordName("books/scan.pdf")
	verName := GetVersionName("books/scan.pdf")
	if len(recName) != 64+len(".progress.json") {
		t.Fatalf("GetRecordName length = %d (%q)", len(recName), recName)
	}
	if len(verName) != 64+len(".jsonl") {
		t.Fatalf("GetVersionName length = %d (%q)", len(verName), verName)
	}
	if recName[:64] != verName[:64] {
		t.Fatalf("hash prefix mismatch: record %q vs version %q", recName, verName)
	}
	if GetRecordName("books/other.pdf") == recName {
		t.Fatal("different paths produced the same record name")
	}
	if GetVersionName("books/other.pdf") == verName {
		t.Fatal("different paths produced the same version name")
	}
	if !IsRecordName(recName) {
		t.Fatalf("IsRecordName(%q) = false, want true", recName)
	}
	if IsRecordName(verName) || IsRecordName("feed.pending.json") {
		t.Fatal("IsRecordName matched a non-progress file")
	}
}

func TestRecordHasFailedForTheSameContentOnly(t *testing.T) {
	var nilRec *Record
	if nilRec.HasFailed("h1") {
		t.Fatal("nil record failed")
	}
	if (&Record{InputHash: "h1"}).HasFailed("h1") {
		t.Fatal("a record without a failure failed")
	}
	rec := &Record{InputHash: "h1", Failure: "page 1 cannot be drawn"}
	if !rec.HasFailed("h1") {
		t.Fatal("a failed record of the same content did not fail")
	}
	if rec.HasFailed("h2") {
		t.Fatal("a failed record of other content failed")
	}
}
