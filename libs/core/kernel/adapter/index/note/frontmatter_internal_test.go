package note

import (
	"database/sql"
	"encoding/json"
	"errors"
	"testing"
)

func TestReadValues_DecodesNumbersAndFiltersKeys(t *testing.T) {
	vals, err := readValues(sql.NullString{Valid: false}, nil)
	if err != nil || vals == nil || len(vals) != 0 {
		t.Fatalf("null readValues = (%v, %v)", vals, err)
	}
	if _, err := readValues(sql.NullString{String: `{bad`, Valid: true}, nil); !errors.As(err, new(*json.SyntaxError)) {
		t.Fatalf("invalid JSON returned %v, want a syntax error", err)
	}
	vals, err = readValues(sql.NullString{String: `{"a":1,"b":"two"}`, Valid: true}, nil)
	if err != nil || len(vals) != 2 {
		t.Fatalf("all readValues = (%v, %v)", vals, err)
	}
	if _, isNum := vals["a"].(json.Number); !isNum {
		t.Fatalf("expected json.Number, got %T", vals["a"])
	}
	filtered, err := readValues(sql.NullString{String: `{"a":1,"b":"two"}`, Valid: true}, []string{"b", "missing"})
	if err != nil || len(filtered) != 1 || filtered["b"] != "two" {
		t.Fatalf("filtered readValues = (%v, %v)", filtered, err)
	}
}

func TestFrontmatterChanges_NotifyWatchersOfTheVault(t *testing.T) {
	var nilChanges *FrontmatterChanges
	nilChanges.publish("v1", []string{"a.md"})

	fc := &FrontmatterChanges{}
	var gotV1 [][]string
	var gotV2 [][]string
	stopV1 := fc.Watch("v1", func(paths []string) {
		gotV1 = append(gotV1, paths)
		paths[0] = "mutated"
	})
	stopSecond := fc.Watch("v1", func(paths []string) {
		if paths[0] != "a.md" {
			t.Errorf("second watcher received %v, want a.md", paths)
		}
	})
	_ = fc.Watch("v2", func(paths []string) {
		gotV2 = append(gotV2, paths)
	})
	fc.publish("v1", nil)
	srcPaths := []string{"a.md"}
	fc.publish("v1", srcPaths)
	if len(gotV1) != 1 || len(gotV2) != 0 || srcPaths[0] != "a.md" {
		t.Fatalf("publish v1: gotV1=%v gotV2=%v src=%v", gotV1, gotV2, srcPaths)
	}
	stopV1()
	stopSecond()
	fc.publish("v1", []string{"b.md"})
	if len(gotV1) != 1 {
		t.Fatalf("unsubscribed watcher must not fire: %v", gotV1)
	}
	fc.publish("v2", []string{"c.md"})
	if len(gotV2) != 1 || gotV2[0][0] != "c.md" {
		t.Errorf("other vault received %v, want c.md", gotV2)
	}
}
