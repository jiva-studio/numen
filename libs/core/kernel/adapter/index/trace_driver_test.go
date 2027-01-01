package index

import (
	"database/sql"
	"database/sql/driver"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/logs"
)

type queryClockFunc func() time.Time

func (now queryClockFunc) Now() time.Time { return now() }

func TestQueryLogRecordsOneEntryForACompletedRead(t *testing.T) {
	t.Parallel()
	start := time.Date(2026, 11, 18, 12, 0, 0, 0, time.UTC)
	now := start
	var entries []logs.Entry
	pool, err := openSQLitePool(":memory:", "read", settings{
		clock: queryClockFunc(func() time.Time { return now }),
		handleQuery: func(entry logs.Entry) {
			entries = append(entries, entry)
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := pool.Close(); err != nil {
			t.Error(err)
		}
	})
	rows, err := pool.QueryContext(t.Context(), "  -- private\n\nSELECT ?\n  -- detail\n  , ?", []byte("secret"), "vault")
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := rows.Close(); err != nil {
			t.Error(err)
		}
	}()
	if !rows.Next() || len(entries) != 0 {
		t.Fatal("the query must return its row before logging the duration")
	}
	now = start.Add(1250 * time.Microsecond)
	if rows.Next() || rows.Err() != nil {
		t.Fatalf("expected one row, got error %v", rows.Err())
	}
	if len(entries) != 1 {
		t.Fatalf("got %d log entries", len(entries))
	}
	entry := entries[0]
	if entry.Time != start || entry.Level != logs.LevelDebug || entry.Message != "SQL: SELECT ? , ? (1.25 ms)" {
		t.Fatalf("unexpected read log: %+v", entry)
	}
	if entry.Properties["sql"] != `"SELECT ?\n  , ?"` || entry.Properties["args"] != `["[6 bytes]","vault"]` ||
		entry.Properties["pool"] != `"read"` || entry.Properties["durationMs"] != "1.25" || entry.Properties["error"] != "" {
		t.Fatalf("unexpected read properties: %v", entry.Properties)
	}
}

func TestQueryLogDistinguishesFailedQueriesFromEmptyResults(t *testing.T) {
	t.Parallel()
	var entries []logs.Entry
	conn := tracedConn{
		clock: queryClockFunc(func() time.Time { return time.Time{} }),
		handleQuery: func(entry logs.Entry) {
			entries = append(entries, entry)
		},
	}
	conn.record(time.Time{}, " -- comment only\n ", nil, nil)
	conn.record(time.Time{}, "SELECT 1", nil, sql.ErrNoRows)
	conn.record(time.Time{}, "SELECT 2", nil, errBroken)
	if len(entries) != 2 {
		t.Fatalf("got %d entries", len(entries))
	}
	if entries[0].Level != logs.LevelDebug || entries[0].Properties["error"] != "" || entries[0].Properties["args"] != "[]" {
		t.Fatalf("empty result: %+v", entries[0])
	}
	if entries[1].Level != logs.LevelError || entries[1].Properties["error"] != `"`+errBroken.Error()+`"` {
		t.Fatalf("failed query: %+v", entries[1])
	}
}

type traceRows struct {
	driver.Rows
	nextError  error
	closeError error
}

func (r traceRows) Next([]driver.Value) error { return r.nextError }
func (r traceRows) Close() error              { return r.closeError }

func TestQueryLogKeepsTheFirstReadErrorAndRecordsOnlyOnce(t *testing.T) {
	t.Parallel()
	closeError := errors.New("close failed")
	for _, nextError := range []error{io.EOF, errBroken} {
		var entries []logs.Entry
		rows := tracedRows{
			rows: traceRows{nextError: nextError, closeError: closeError},
			conn: &tracedConn{
				clock: queryClockFunc(func() time.Time { return time.Time{} }),
				handleQuery: func(entry logs.Entry) {
					entries = append(entries, entry)
				},
			},
			query: "SELECT 1",
			start: time.Time{},
		}
		if err := rows.Next(nil); !errors.Is(err, nextError) {
			t.Fatalf("read error: %v", err)
		}
		if err := rows.Close(); !errors.Is(err, closeError) {
			t.Fatalf("close error: %v", err)
		}
		if err := rows.Close(); !errors.Is(err, closeError) {
			t.Fatalf("second close error: %v", err)
		}
		want := nextError
		if errors.Is(nextError, io.EOF) {
			want = closeError
		}
		if len(entries) != 1 || entries[0].Properties["error"] != `"`+want.Error()+`"` {
			t.Fatalf("read %v, got entries %+v", nextError, entries)
		}
	}
}

func TestQuerySummaryPreservesTheFirst72Characters(t *testing.T) {
	t.Parallel()
	prefix := strings.Repeat("a", 72)
	for query, want := range map[string]string{
		" -- comment\n ":             "query",
		"SELECT\n\n -- comment\n  1": "SELECT 1",
		prefix:                       prefix,
		prefix + "b":                 prefix + "...",
		prefix[:71] + " b":           prefix[:71] + "...",
	} {
		if got := summarizeSQL(query, 1500*time.Microsecond); got != "SQL: "+want+" (1.5 ms)" {
			t.Errorf("summary of %q: %q", query, got)
		}
	}
}
