package connection

import (
	"context"
	"errors"
	"math"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/connection"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/modelcall"
	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
)

/* ------------------------------- fields.go -------------------------------- */

func TestGetAddressAndSecretKeys(t *testing.T) {
	fixed := "https://fixed.example"
	declaredFixed := manifest.ConnectionType{
		Fields: []manifest.ConnectionField{
			{Key: "other", Type: "string"},
			{Key: "url", Type: "string", IsAddress: true, FixedValue: &fixed},
			{Key: "apiKey", Type: secretFieldType},
			{Key: "orgSecret", Type: secretFieldType},
		},
	}
	if got := getAddress(declaredFixed, map[string]any{"url": "https://ignored.example"}); got != fixed {
		t.Fatalf("fixed address = %q, want %q", got, fixed)
	}
	if got := getSecretKeys(declaredFixed); !slices.Equal(got, []string{"apiKey", "orgSecret"}) {
		t.Fatalf("secret keys = %v", got)
	}

	declaredDyn := manifest.ConnectionType{
		Fields: []manifest.ConnectionField{
			{Key: "url", Type: "string", IsAddress: true},
		},
	}
	if got := getAddress(declaredDyn, map[string]any{"url": "https://dyn.example"}); got != "https://dyn.example" {
		t.Fatalf("dynamic address = %q", got)
	}
	if got := getAddress(declaredDyn, map[string]any{"url": 123}); got != "" {
		t.Fatalf("non-string address = %q, want empty", got)
	}
	if got := getAddress(manifest.ConnectionType{}, nil); got != "" {
		t.Fatalf("missing address field = %q, want empty", got)
	}
}

func TestNormalizeFieldsAndValues(t *testing.T) {
	fixed := "locked"
	minVal := 1.0
	maxVal := 10.0
	stepVal := 0.5
	declared := manifest.ConnectionType{
		Fields: []manifest.ConnectionField{
			{Key: "text", Type: "string"},
			{Key: "file", Type: "file"},
			{Key: "flag", Type: "boolean"},
			{Key: "mode", Type: "enum", Options: manifest.SettingOptions{{Value: "fast"}, {Value: "accurate"}}},
			{Key: "temp", Type: "number", Min: &minVal, Max: &maxVal, Step: &stepVal},
			{Key: "secret", Type: secretFieldType},
			{Key: "fixed", Type: "string", FixedValue: &fixed},
			{Key: "weird", Type: "custom"},
		},
	}

	// Undeclared, secret, and fixed fields are rejected.
	for _, req := range []map[string]any{
		{"unknown": "x"},
		{"secret": "x"},
		{"fixed": "x"},
		{"weird": "x"},
	} {
		if _, err := normalizeFields(declared, req); err == nil {
			t.Fatalf("expected error for %v", req)
		}
	}

	// Nil and empty string/enum omit the key; boolean false keeps the key; valid values pass.
	out, err := normalizeFields(declared, map[string]any{
		"text": "",
		"file": "/tmp/a",
		"flag": false,
		"mode": "",
		"temp": int32(5),
	})
	if err != nil {
		t.Fatalf("normalizeFields valid: %v", err)
	}
	if _, ok := out["text"]; ok {
		t.Fatalf("empty string should be omitted")
	}
	if _, ok := out["mode"]; ok {
		t.Fatalf("empty enum should be omitted")
	}
	if out["file"] != "/tmp/a" || out["flag"] != false || out["temp"] != float64(5) {
		t.Fatalf("out = %#v", out)
	}

	// Nil value is unset without error.
	if cleaned, isSet, err := normalizeValue(declared.Fields[0], nil); err != nil || isSet || cleaned != nil {
		t.Fatalf("nil value = (%v, %v, %v)", cleaned, isSet, err)
	}

	// Wrong types and invalid enum option fail.
	badCases := []struct {
		field manifest.ConnectionField
		val   any
	}{
		{declared.Fields[0], 42},
		{declared.Fields[2], "true"},
		{declared.Fields[3], 1},
		{declared.Fields[3], "unknown"},
		{declared.Fields[4], "not-a-number"},
		{declared.Fields[4], math.NaN()},
		{declared.Fields[4], math.Inf(1)},
		{declared.Fields[4], 0.5},  // below min
		{declared.Fields[4], 10.5}, // above max
		{declared.Fields[4], 1.3},  // not a step multiple
	}
	for _, tc := range badCases {
		if _, _, err := normalizeValue(tc.field, tc.val); err == nil {
			t.Fatalf("expected error for field %q val %v", tc.field.Key, tc.val)
		}
	}

	// Valid enum option passes.
	if cleaned, isSet, err := normalizeValue(declared.Fields[3], "fast"); err != nil || !isSet || cleaned != "fast" {
		t.Fatalf("valid enum = (%v, %v, %v)", cleaned, isSet, err)
	}

	// readFloat supports all numeric types and rejects non-numbers.
	for _, sample := range []any{float64(2), float32(2), int(2), int32(2), int64(2)} {
		if v, ok := readFloat(sample); !ok || v != 2 {
			t.Fatalf("readFloat(%T) = (%v, %v)", sample, v, ok)
		}
	}
	if _, ok := readFloat("2"); ok {
		t.Fatalf("readFloat(string) should be false")
	}
}

func TestCheckSecretsNameRequiredAndDescribe(t *testing.T) {
	fixed := "fixed"
	declared := manifest.ConnectionType{
		Fields: []manifest.ConnectionField{
			{Key: "apiKey", Title: "API Key", Type: secretFieldType, IsRequired: true},
			{Key: "host", Type: "string", IsRequired: true},
			{Key: "fixedReq", Type: "string", IsRequired: true, FixedValue: &fixed},
			{Key: "opt", Type: "string"},
		},
	}

	if err := checkSecretKeys(declared, map[string]string{"apiKey": "k"}); err != nil {
		t.Fatalf("valid secret key: %v", err)
	}
	if err := checkSecretKeys(declared, map[string]string{"other": "k"}); err == nil {
		t.Fatalf("unknown secret key should fail")
	}

	// normalizeName trims whitespace and enforces MaxNameLength.
	if got, err := normalizeName("  Main  "); err != nil || got != "Main" {
		t.Fatalf("normalizeName = (%q, %v)", got, err)
	}
	if got, err := normalizeName("   "); err != nil || got != "" {
		t.Fatalf("blank normalizeName = (%q, %v)", got, err)
	}
	if _, err := normalizeName(strings.Repeat("a", connection.MaxNameLength+1)); err == nil {
		t.Fatalf("overlong name should fail")
	}

	// checkRequiredFields checks secrets and regular fields, skipping fixed fields.
	if err := checkRequiredFields(declared, map[string]any{"host": "h"}, map[string]string{}); err == nil || !strings.Contains(err.Error(), "API Key") {
		t.Fatalf("missing secret = %v, want title in message", err)
	}
	if err := checkRequiredFields(declared, map[string]any{}, map[string]string{"apiKey": "k"}); err == nil || !strings.Contains(err.Error(), "host") {
		t.Fatalf("missing host = %v, want key in message", err)
	}
	if err := checkRequiredFields(declared, map[string]any{"host": "h"}, map[string]string{"apiKey": "k"}); err != nil {
		t.Fatalf("all required present = %v", err)
	}

	// describeField prefers Title, falls back to Key.
	if got := describeField(manifest.ConnectionField{Key: "k", Title: "My Title"}); got != `"My Title"` {
		t.Fatalf("describeField with title = %q", got)
	}
	if got := describeField(manifest.ConnectionField{Key: "k"}); got != `"k"` {
		t.Fatalf("describeField without title = %q", got)
	}

	// checkAddress returns nil when no address field or empty/non-string address.
	if err := checkAddress(declared, map[string]any{}, false); err != nil {
		t.Fatalf("no address field = %v", err)
	}
	addrType := manifest.ConnectionType{
		Fields: []manifest.ConnectionField{{Key: "url", Type: "string", IsAddress: true}},
	}
	if err := checkAddress(addrType, map[string]any{"url": ""}, false); err != nil {
		t.Fatalf("empty address = %v", err)
	}
	if err := checkAddress(addrType, map[string]any{"url": 123}, false); err != nil {
		t.Fatalf("non-string address = %v", err)
	}
}

/* --------------------- model_carry.go & row_options.go -------------------- */

func TestModelCarryRowOrderAndVerdict(t *testing.T) {
	rows := []connection.Row{
		{ConnectionID: "c1", Options: map[string]string{"m": "a"}},
		{ConnectionID: "c2", Options: map[string]string{"m": "b"}},
	}

	// nil preferred returns rows unchanged.
	if got := putPreferredFirst(rows, nil); len(got) != 2 || got[0].ConnectionID != "c1" {
		t.Fatalf("nil preferred = %+v", got)
	}
	// missing non-exclusive returns rows unchanged.
	if got := putPreferredFirst(rows, &modelcall.PreferredRow{ConnectionID: "c9"}); len(got) != 2 || got[0].ConnectionID != "c1" {
		t.Fatalf("missing non-exclusive = %+v", got)
	}
	// missing exclusive returns nil.
	if got := putPreferredFirst(rows, &modelcall.PreferredRow{ConnectionID: "c9", IsExclusive: true}); got != nil {
		t.Fatalf("missing exclusive = %+v, want nil", got)
	}
	// found exclusive returns single row with cloned options (non-nil even if preferred.Options is nil).
	got := putPreferredFirst(rows, &modelcall.PreferredRow{ConnectionID: "c2", IsExclusive: true})
	if len(got) != 1 || got[0].ConnectionID != "c2" || got[0].Options == nil {
		t.Fatalf("found exclusive = %+v", got)
	}
	// found non-exclusive moves preferred first and keeps remaining order.
	got = putPreferredFirst(rows, &modelcall.PreferredRow{ConnectionID: "c2", Options: map[string]string{"m": "x"}})
	if len(got) != 2 || got[0].ConnectionID != "c2" || got[0].Options["m"] != "x" || got[1].ConnectionID != "c1" {
		t.Fatalf("found non-exclusive = %+v", got)
	}

	// readVerdict covers every error branch.
	resolved := connection.Resolution{Name: "ConnA"}
	boom := errors.New("boom")

	if v := readVerdict(resolved, &consumerError{err: boom}); !errors.Is(v.err, boom) {
		t.Fatalf("consumerError = %+v", v)
	}
	if v := readVerdict(resolved, errQueueTimeout); !v.isSkipped || v.skip.Reason != "busy" {
		t.Fatalf("errQueueTimeout = %+v", v)
	}
	if v := readVerdict(resolved, &openError{err: boom}); !v.isSkipped || v.skip.Code != connection.FailureReasonUnavailable {
		t.Fatalf("openError = %+v", v)
	}
	if v := readVerdict(resolved, connection.ErrSecretMissing); !v.isSkipped || v.skip.Reason != "key missing" {
		t.Fatalf("ErrSecretMissing = %+v", v)
	}
	if v := readVerdict(resolved, connection.ErrKeyStore); !v.isSkipped || v.skip.Reason != "key store failed" {
		t.Fatalf("ErrKeyStore = %+v", v)
	}
	if v := readVerdict(resolved, connection.ErrStaleRevision); !v.isSkipped || !v.isStale {
		t.Fatalf("ErrStaleRevision = %+v", v)
	}
	if v := readVerdict(resolved, &connection.StopError{Reason: connection.FailureReasonRejectedKey}); v.err == nil {
		t.Fatalf("StopError = %+v", v)
	}
	tryNextErr := &connection.TryNextError{Reason: connection.FailureReasonRateLimited, RetryAfter: 5 * time.Second}
	if v := readVerdict(resolved, tryNextErr); v.reason != connection.FailureReasonRateLimited || v.retryAfter != 5*time.Second {
		t.Fatalf("TryNextError = %+v", v)
	}
	if v := readVerdict(resolved, boom); v.reason != connection.FailureReasonUnavailable {
		t.Fatalf("unknown error = %+v", v)
	}

	// isRetried only retries FailureReasonUnavailable.
	if !isRetried(connection.FailureReasonUnavailable) || isRetried(connection.FailureReasonRateLimited) {
		t.Fatalf("isRetried mismatch")
	}

	// row_options.go helpers: getFailure, readReason, nil RefreshRunning.
	var nilOpts *Options
	nilOpts.RefreshRunning("c1")

	ctx := t.Context()
	if err := getFailure(ctx, connection.FailureReasonRateLimited); !errors.Is(err, ErrProviderUnavailable) {
		t.Fatalf("getFailure = %v", err)
	}
	cancelCtx, cancel := context.WithCancel(ctx)
	cancel()
	if err := getFailure(cancelCtx, connection.FailureReasonRateLimited); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled getFailure = %v", err)
	}
	if got := readReason(&connection.TryNextError{Reason: connection.FailureReasonRateLimited}); got != connection.FailureReasonRateLimited {
		t.Fatalf("readReason(TryNext) = %q", got)
	}
	if got := readReason(&connection.StopError{Reason: connection.FailureReasonRejectedKey}); got != connection.FailureReasonRejectedKey {
		t.Fatalf("readReason(Stop) = %q", got)
	}
	if got := readReason(boom); got != connection.FailureReasonUnavailable {
		t.Fatalf("readReason(other) = %q", got)
	}
}
