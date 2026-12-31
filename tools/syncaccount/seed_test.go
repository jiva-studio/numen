package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"connectrpc.com/connect"

	"github.com/jiva-studio/numen/libs/shared/accountprotocol"
	accountclient "github.com/jiva-studio/numen/libs/shared/accountprotocol/client"
	accountv1 "github.com/jiva-studio/numen/libs/shared/accountprotocol/gen/numen/account/v1"
)

type errCloser struct{ err error }

func (c errCloser) Close() error { return c.err }

func TestMakeIdentity_SetsDeviceTitlesAndMinuteSpacedTimestamps(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 11, 26, 12, 0, 0, 0, time.UTC)
	made, err := makeIdentity("timestamps-test", now)
	if err != nil {
		t.Fatal(err)
	}
	devices := made.chain.GetRoster().ListActive()
	wantNames := []string{"First computer", "Second computer", "Third computer"}
	wantTimes := []time.Time{
		now.Add(-3 * time.Minute),
		now.Add(-2 * time.Minute),
		now.Add(-1 * time.Minute),
	}
	if len(devices) != len(wantNames) {
		t.Fatalf("got %d devices, want %d", len(devices), len(wantNames))
	}
	for i, d := range devices {
		if d.Name != wantNames[i] {
			t.Errorf("device[%d].Name = %q, want %q", i, d.Name, wantNames[i])
		}
		if !d.AddedAt.Equal(wantTimes[i]) {
			t.Errorf("device[%d].AddedAt = %v, want %v", i, d.AddedAt, wantTimes[i])
		}
	}
}

func TestWriteSeed_CreatesFolderAndIdentityFileWithPermissions(t *testing.T) {
	t.Parallel()
	base := t.TempDir()
	folder := filepath.Join(base, "nested")
	sample := seedFile{Purpose: purpose, Fingerprint: "fp-1"}

	if err := writeSeed(folder, sample); err != nil {
		t.Fatalf("writeSeed = %v, want nil", err)
	}
	dirInfo, err := os.Stat(folder)
	if err != nil || dirInfo.Mode().Perm() != 0o750 {
		t.Errorf("folder mode = %v %v, want 0750", dirInfo, err)
	}
	filePath := filepath.Join(folder, identityFile)
	fileInfo, err := os.Stat(filePath)
	if err != nil || fileInfo.Mode().Perm() != 0o600 {
		t.Errorf("identity.json mode = %v %v, want 0600", fileInfo, err)
	}
	raw, err := os.ReadFile(filePath)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasSuffix(raw, []byte("\n")) {
		t.Error("identity.json does not end with newline")
	}
	var decoded seedFile
	if err := json.Unmarshal(raw, &decoded); err != nil || decoded.Fingerprint != "fp-1" {
		t.Errorf("decoded = %+v %v, want fp-1", decoded, err)
	}

	blocker := filepath.Join(base, "blocker")
	if err := os.WriteFile(blocker, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	var pathErr *os.PathError
	if err := writeSeed(filepath.Join(blocker, "child"), sample); !errors.As(err, &pathErr) || pathErr.Op != "mkdir" {
		t.Errorf("writeSeed under regular file err = %v, want mkdir *os.PathError", err)
	}
}

func TestSendPaymentRequest_ValidatesURLTransportReadAndStatus(t *testing.T) {
	t.Parallel()
	const limit = 1024
	message := strings.Repeat("x", limit)
	oversized := &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: http.StatusBadRequest, Body: io.NopCloser(strings.NewReader(message + "tail"))}, nil
	})}
	err := sendPaymentRequest(t.Context(), oversized, "https://pay.test/pay")
	if err == nil || !strings.HasSuffix(err.Error(), ": "+message) {
		t.Errorf("payment diagnostic = %v, want exactly the first 1024 bytes", err)
	}

	if err := sendPaymentRequest(t.Context(), http.DefaultClient, "://bad"); err == nil {
		t.Error("sendPaymentRequest with invalid URL succeeded, want error")
	}

	doErr := errors.New("refused")
	failDo := &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) { return nil, doErr })}
	if err := sendPaymentRequest(t.Context(), failDo, "http://pay.test/pay"); !errors.Is(err, doErr) {
		t.Errorf("sendPaymentRequest transport err = %v, want %v", err, doErr)
	}

	readErr := errors.New("eof")
	failRead := &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: http.StatusOK, Body: errReadCloser{err: readErr}}, nil
	})}
	if err := sendPaymentRequest(t.Context(), failRead, "http://pay.test/pay"); !errors.Is(err, readErr) {
		t.Errorf("sendPaymentRequest read err = %v, want %v", err, readErr)
	}

	payServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("fail") == "1" {
			w.WriteHeader(http.StatusBadRequest)
			writeText(t, w, "bad checkout")
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer payServer.Close()

	if err := sendPaymentRequest(t.Context(), payServer.Client(), payServer.URL+"/pay?fail=1"); err == nil || !strings.Contains(err.Error(), "400") || !strings.Contains(err.Error(), "bad checkout") {
		t.Errorf("sendPaymentRequest 400 err = %v, want 400 with body", err)
	}
	if err := sendPaymentRequest(t.Context(), payServer.Client(), payServer.URL+"/pay"); err != nil {
		t.Errorf("sendPaymentRequest 200 = %v, want nil", err)
	}
}

func TestSubscribe_CompletesCheckoutPollsAndHandlesErrors(t *testing.T) {
	t.Parallel()
	stub, serverURL := newSyncServerStub(t)
	var payMu sync.Mutex
	var payStatus int
	var gotCheckout string
	var gotPeriodEnd int64

	payServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var parsedEnd int64
		if raw := r.URL.Query().Get("period_end"); raw != "" {
			parsed, err := strconv.ParseInt(raw, 10, 64)
			if err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			parsedEnd = parsed
		}
		payMu.Lock()
		gotCheckout = r.URL.Query().Get("checkout")
		gotPeriodEnd = parsedEnd
		status := payStatus
		payMu.Unlock()
		if status != 0 {
			w.WriteHeader(status)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer payServer.Close()

	client := accountclient.NewSubscriptionClient(serverURL, http.DefaultClient, func() string { return "tok" })

	stub.mu.Lock()
	stub.checkoutErr = connect.NewError(connect.CodeUnavailable, errors.New("checkout down"))
	stub.mu.Unlock()
	if err := subscribe(t.Context(), payServer.Client(), client, payServer.URL, "prod_basic"); err == nil || errors.Unwrap(err) == nil {
		t.Errorf("subscribe checkout error = %v, want wrapped error", err)
	}

	stub.mu.Lock()
	stub.checkoutErr = nil
	stub.checkoutURL = "https://pay.test/other/123"
	stub.mu.Unlock()
	if err := subscribe(t.Context(), payServer.Client(), client, payServer.URL, "prod_basic"); err == nil || !strings.Contains(err.Error(), "/pay?_ptxn=<id>") {
		t.Errorf("subscribe URL without a /pay?_ptxn= page = %v, want /pay?_ptxn=<id> error", err)
	}

	stub.mu.Lock()
	stub.checkoutURL = "https://pay.test/pay?_ptxn=chk-42"
	stub.mu.Unlock()
	payMu.Lock()
	payStatus = http.StatusInternalServerError
	payMu.Unlock()
	if err := subscribe(t.Context(), payServer.Client(), client, payServer.URL, "prod_basic"); err == nil || !strings.Contains(err.Error(), "500") {
		t.Errorf("subscribe payment 500 = %v, want 500 error", err)
	}
	payMu.Lock()
	payStatus = 0
	payMu.Unlock()

	stub.mu.Lock()
	stub.subCalls = 0
	stub.subResponses = []subStep{
		{err: connect.NewError(connect.CodeUnavailable, errors.New("retry"))},
		{resp: &accountv1.GetSubscriptionResponse{Phase: accountv1.SubscriptionPhase_SUBSCRIPTION_PHASE_ACTIVE, Plan: "prod_other"}},
		{resp: &accountv1.GetSubscriptionResponse{Phase: accountv1.SubscriptionPhase_SUBSCRIPTION_PHASE_NONE, Plan: "prod_basic"}},
		{resp: &accountv1.GetSubscriptionResponse{Phase: accountv1.SubscriptionPhase_SUBSCRIPTION_PHASE_ACTIVE, Plan: "prod_basic"}},
	}
	stub.mu.Unlock()

	before := newClock().Now().Add(30 * 24 * time.Hour).Unix()
	if err := subscribe(t.Context(), payServer.Client(), client, payServer.URL+"/", "prod_basic"); err != nil {
		t.Fatalf("subscribe polling = %v, want nil", err)
	}
	payMu.Lock()
	checkout := gotCheckout
	periodEnd := gotPeriodEnd
	payMu.Unlock()
	if checkout != "chk-42" {
		t.Errorf("checkout = %q, want chk-42", checkout)
	}
	if periodEnd < before-5 || periodEnd > before+5 {
		t.Errorf("period_end = %d, want near %d", periodEnd, before)
	}
	stub.mu.Lock()
	calls := stub.subCalls
	stub.mu.Unlock()
	if calls != 4 {
		t.Errorf("GetSubscription calls = %d, want 4", calls)
	}

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	stub.mu.Lock()
	stub.subCalls = 0
	stub.subResponses = []subStep{
		{resp: &accountv1.GetSubscriptionResponse{Phase: accountv1.SubscriptionPhase_SUBSCRIPTION_PHASE_NONE}},
	}
	stub.onGetSubscription = cancel
	stub.mu.Unlock()
	if err := subscribe(ctx, payServer.Client(), client, payServer.URL, "prod_basic"); !errors.Is(err, context.Canceled) {
		t.Errorf("subscribe canceled = %v, want context.Canceled", err)
	}
	stub.mu.Lock()
	pollCalls := stub.subCalls
	stub.onGetSubscription = nil
	stub.mu.Unlock()
	if pollCalls < 1 {
		t.Errorf("GetSubscription calls on cancel = %d, want >= 1", pollCalls)
	}
}

func TestRunSeed_SeedsAccountValidatesFlagsAndHandlesErrors(t *testing.T) {
	t.Parallel()
	stub, serverURL := newSyncServerStub(t)
	payServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer payServer.Close()

	var out bytes.Buffer
	if err := runSeed(t.Context(), []string{"-unknown"}, &out); err == nil || !strings.Contains(err.Error(), "-unknown") {
		t.Errorf("runSeed -unknown = %v, want -unknown error", err)
	}
	if err := runSeed(t.Context(), []string{"-sign-in-server", serverURL, "-out", t.TempDir()}, &out); err == nil || !strings.Contains(err.Error(), "seed needs -label, -sign-in-server and -out") {
		t.Errorf("runSeed missing -label = %v, want missing flags error", err)
	}
	if err := runSeed(t.Context(), []string{"-label", "a", "-out", t.TempDir()}, &out); err == nil || !strings.Contains(err.Error(), "seed needs -label, -sign-in-server and -out") {
		t.Errorf("runSeed missing -sign-in-server = %v, want missing flags error", err)
	}
	if err := runSeed(t.Context(), []string{"-label", "a", "-sign-in-server", serverURL}, &out); err == nil || !strings.Contains(err.Error(), "seed needs -label, -sign-in-server and -out") {
		t.Errorf("runSeed missing -out = %v, want missing flags error", err)
	}
	args := []string{"-label", "a", "-sign-in-server", serverURL, "-out", t.TempDir(), "-plan", "prod_basic"}
	if err := runSeed(t.Context(), args, &out); err == nil || !strings.Contains(err.Error(), "-plan needs -payment") {
		t.Errorf("runSeed -plan without -payment = %v, want -plan needs -payment", err)
	}

	stub.mu.Lock()
	stub.challengeErr = connect.NewError(connect.CodeUnavailable, errors.New("no challenge"))
	stub.mu.Unlock()
	if err := runSeed(t.Context(), []string{"-label", "a", "-sign-in-server", serverURL, "-out", t.TempDir()}, &out); err == nil ||
		!strings.Contains(err.Error(), "sign in the first computer") || errors.Unwrap(err) == nil {
		t.Errorf("runSeed challenge error = %v, want wrapped sign-in error", err)
	}

	stub.mu.Lock()
	stub.challengeErr = nil
	stub.signInErr = connect.NewError(connect.CodeUnauthenticated, errors.New("bad sig"))
	stub.mu.Unlock()
	if err := runSeed(t.Context(), []string{"-label", "a", "-sign-in-server", serverURL, "-out", t.TempDir()}, &out); err == nil || !strings.Contains(err.Error(), "sign in the first computer") {
		t.Errorf("runSeed signIn error = %v, want sign-in error", err)
	}

	stub.mu.Lock()
	stub.signInErr = nil
	stub.appendChainErr = connect.NewError(connect.CodeInternal, errors.New("append failed"))
	stub.mu.Unlock()
	if err := runSeed(t.Context(), []string{"-label", "a", "-sign-in-server", serverURL, "-out", t.TempDir()}, &out); err == nil ||
		!strings.Contains(err.Error(), "add the second and the third computer") || errors.Unwrap(err) == nil {
		t.Errorf("runSeed appendChain error = %v, want wrapped append error", err)
	}

	stub.mu.Lock()
	stub.appendChainErr = nil
	stub.appendAuths = nil
	stub.checkoutHits = 0
	stub.mu.Unlock()
	outDir := t.TempDir()
	out.Reset()
	if err := runSeed(t.Context(), []string{"-label", "a", "-sign-in-server", serverURL, "-out", outDir, "-payment", payServer.URL}, &out); err != nil {
		t.Fatalf("runSeed without plan = %v, want nil", err)
	}
	if strings.TrimSpace(out.String()) == "" {
		t.Error("runSeed printed empty fingerprint")
	}
	stub.mu.Lock()
	auths := append([]string(nil), stub.appendAuths...)
	hits := stub.checkoutHits
	stub.mu.Unlock()
	if len(auths) != 1 || auths[0] != "Bearer session-token-123" {
		t.Errorf("AppendChain Authorization = %v, want [Bearer session-token-123]", auths)
	}
	if hits != 0 {
		t.Errorf("CreateCheckout called %d times without -plan, want 0", hits)
	}

	stub.mu.Lock()
	stub.checkoutURL = "https://pay.test/pay?_ptxn=chk-99"
	stub.subCalls = 0
	stub.subResponses = []subStep{
		{resp: &accountv1.GetSubscriptionResponse{Phase: accountv1.SubscriptionPhase_SUBSCRIPTION_PHASE_ACTIVE, Plan: "prod_basic"}},
	}
	stub.mu.Unlock()
	out.Reset()
	if err := runSeed(t.Context(), []string{"-label", "a", "-sign-in-server", serverURL, "-out", t.TempDir(), "-payment", payServer.URL, "-plan", "prod_basic"}, &out); err != nil {
		t.Fatalf("runSeed with plan = %v, want nil", err)
	}
	stub.mu.Lock()
	hits = stub.checkoutHits
	stub.mu.Unlock()
	if hits != 1 {
		t.Errorf("CreateCheckout called %d times with -plan, want 1", hits)
	}

	stub.mu.Lock()
	stub.checkoutErr = connect.NewError(connect.CodeUnavailable, errors.New("sub failed"))
	stub.mu.Unlock()
	if err := runSeed(t.Context(), []string{"-label", "a", "-sign-in-server", serverURL, "-out", t.TempDir(), "-payment", payServer.URL, "-plan", "prod_basic"}, &out); err == nil {
		t.Error("runSeed with failing subscribe succeeded, want error")
	}
	stub.mu.Lock()
	stub.checkoutErr = nil
	stub.mu.Unlock()

	blocker := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(blocker, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	var pathErr *os.PathError
	if err := runSeed(t.Context(), []string{"-label", "a", "-sign-in-server", serverURL, "-out", filepath.Join(blocker, "dir")}, &out); !errors.As(err, &pathErr) || out.Len() != 0 {
		t.Errorf("runSeed with unwritable -out = (%v, %q), want a path error and no fingerprint", err, &out)
	}

	writeErr := errors.New("stdout broken")
	if err := runSeed(t.Context(), []string{"-label", "a", "-sign-in-server", serverURL, "-out", t.TempDir()}, errWriter{err: writeErr}); !errors.Is(err, writeErr) {
		t.Errorf("runSeed failing writer = %v, want %v", err, writeErr)
	}
}

func TestReadCheckoutIDRequiresAPaymentPageAndAnID(t *testing.T) {
	t.Parallel()
	for _, address := range []string{"https://pay.test/%", "https://pay.test/other?_ptxn=id", "https://pay.test/pay", "https://pay.test/pay?_ptxn="} {
		if id, ok := readCheckoutID(address); ok || id != "" {
			t.Errorf("readCheckoutID(%q) = (%q, %t), want no checkout", address, id, ok)
		}
	}
}

func TestSubscribeStopsPollingAfterTwentySeconds(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		stub := &syncServerStub{
			audience: "https://account.pay.test", checkoutURL: "https://pay.test/pay?_ptxn=id",
			subResponses: []subStep{{err: connect.NewError(connect.CodeUnavailable, errors.New("offline"))}},
		}
		client := &http.Client{Transport: createTransport(stub.getHandler())}
		subscription := accountclient.NewSubscriptionClient(stub.audience, client, func() string { return "tok" })
		payment := &http.Client{Transport: createTransport(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusOK)
		}))}
		ctx, cancel := context.WithTimeout(t.Context(), 25*time.Second)
		defer cancel()
		stub.onGetSubscription = func() {
			stub.mu.Lock()
			defer stub.mu.Unlock()
			if stub.subCalls > 102 {
				cancel()
			}
		}
		start := newClock().Now()
		err := subscribe(ctx, payment, subscription, "https://control.test", "prod_basic")
		if !errors.Is(err, accountprotocol.ErrUnreachable) || !strings.Contains(err.Error(), "not active after 20s") {
			t.Fatalf("subscribe = %v, want the subscription timeout", err)
		}
		if elapsed := newClock().Now().Sub(start); elapsed != 20*time.Second+200*time.Millisecond {
			t.Errorf("elapsed = %v, want the first poll after twenty seconds", elapsed)
		}
	})
}

func TestSeedLimitsEachRequestAndTheWholeCommand(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		stub := &syncServerStub{
			audience: "https://account.pay.test", checkoutURL: "https://pay.test/pay?_ptxn=id", sessionToken: "session-token",
		}
		respond := createTransport(stub.getHandler())
		original := http.DefaultTransport
		t.Cleanup(func() { http.DefaultTransport = original })
		start := newClock().Now()
		http.DefaultTransport = roundTripFunc(func(request *http.Request) (*http.Response, error) {
			if request.URL.Path == "/pay" {
				<-request.Context().Done()
				return nil, request.Context().Err()
			}
			if deadline, ok := request.Context().Deadline(); !ok || deadline.Sub(newClock().Now()) != 30*time.Second {
				t.Errorf("request deadline = %v, want 30 seconds from its start", deadline)
			}
			select {
			case <-request.Context().Done():
				return nil, request.Context().Err()
			case <-time.After(25 * time.Second):
				return respond(request)
			}
		})
		err := run(t.Context(), []string{"seed", "-label", "test", "-sign-in-server", stub.audience, "-out", t.TempDir(), "-payment", "https://control.test", "-plan", "prod_basic"}, io.Discard)
		if !errors.Is(err, context.DeadlineExceeded) || newClock().Now().Sub(start) != 2*time.Minute {
			t.Errorf("seed = (%v, %v), want the command deadline at two minutes", err, newClock().Now().Sub(start))
		}
	})
}

func TestRunAndExecute_DispatchCommandsAndCloseQuietly(t *testing.T) {
	stub, serverURL := newSyncServerStub(t)
	stub.mu.Lock()
	stub.chainByRoot = nil
	stub.mu.Unlock()

	made, err := makeIdentity("dispatch-test", time.Date(2026, 11, 26, 12, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	wordsArg := strings.Join(made.words.List(), " ")

	blobServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("list-type") == "2" {
			writeText(t, w, `<ListBucketResult><IsTruncated>false</IsTruncated><Contents><Key>k</Key><LastModified>2026-11-26T12:00:00Z</LastModified></Contents></ListBucketResult>`)
			return
		}
		writeText(t, w, "ciphertext")
	}))
	defer blobServer.Close()

	var out bytes.Buffer
	if err := run(t.Context(), nil, &out); err == nil || !strings.Contains(err.Error(), usage) {
		t.Errorf("run empty args = %v, want usage error", err)
	}
	if err := run(t.Context(), []string{"bogus", "extra"}, &out); err == nil || !strings.Contains(err.Error(), "bogus") {
		t.Errorf("run unknown command = %v, want error naming bogus", err)
	}
	if err := run(t.Context(), []string{"seed"}, &out); err == nil {
		t.Error("run seed without flags succeeded, want error")
	}
	if err := run(t.Context(), []string{"seed", "-label", "d", "-sign-in-server", serverURL, "-out", t.TempDir()}, &out); err != nil {
		t.Errorf("run seed = %v, want nil", err)
	}
	if err := run(t.Context(), []string{"list-devices"}, &out); err == nil {
		t.Error("run list-devices without flags succeeded, want error")
	}
	out.Reset()
	if err := run(t.Context(), []string{"list-devices", "-sign-in-server", serverURL, "-words", wordsArg}, &out); err != nil || strings.TrimSpace(out.String()) != "[]" {
		t.Errorf("run list-devices = (%q, %v), want ([], nil)", out.String(), err)
	}
	if err := run(t.Context(), []string{"find-text"}, &out); err == nil {
		t.Error("run find-text without flags succeeded, want error")
	}
	out.Reset()
	if err := run(t.Context(), []string{"find-text", "-bucket", blobServer.URL, "-text", "absent"}, &out); err != nil || !strings.Contains(out.String(), "1 objects read") {
		t.Errorf("run find-text = (%q, %v), want 1 objects read", out.String(), err)
	}

	origArgs, origStdout, origStderr := os.Args, os.Stdout, os.Stderr
	defer func() {
		os.Args, os.Stdout, os.Stderr = origArgs, origStdout, origStderr
	}()

	capture := func(fn func()) (string, string) {
		rOut, wOut, err := os.Pipe()
		if err != nil {
			t.Fatal(err)
		}
		rErr, wErr, err := os.Pipe()
		if err != nil {
			t.Fatal(err)
		}
		os.Stdout, os.Stderr = wOut, wErr
		fn()
		if err := errors.Join(wOut.Close(), wErr.Close()); err != nil {
			t.Fatal(err)
		}
		outBytes, outErr := io.ReadAll(rOut)
		errBytes, errErr := io.ReadAll(rErr)
		if err := errors.Join(outErr, errErr, rOut.Close(), rErr.Close()); err != nil {
			t.Fatal(err)
		}
		return string(outBytes), string(errBytes)
	}

	os.Args = []string{"syncaccount"}
	var code int
	_, stderr := capture(func() { code = execute() })
	if code != 1 || !strings.Contains(stderr, "syncaccount:") {
		t.Errorf("execute() error = (%d, %q), want (1, syncaccount:...)", code, stderr)
	}

	os.Args = []string{"syncaccount", "find-text", "-bucket", blobServer.URL, "-text", "absent"}
	stdout, stderr := capture(func() { code = execute() })
	if code != 0 || !strings.Contains(stdout, "1 objects read") || stderr != "" {
		t.Errorf("execute() ok = (%d, %q, %q), want (0, 1 objects read, empty)", code, stdout, stderr)
	}

	_, stderr = capture(func() { closeQuietly(errCloser{err: nil}) })
	if stderr != "" {
		t.Errorf("closeQuietly(nil) wrote %q, want empty", stderr)
	}
	_, stderr = capture(func() { closeQuietly(errCloser{err: errors.New("boom")}) })
	if !strings.Contains(stderr, "close: boom") {
		t.Errorf("closeQuietly(boom) wrote %q, want close: boom", stderr)
	}
}
