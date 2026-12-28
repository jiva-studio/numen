package errorwire

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"strings"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/server"
	sessiondomain "github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/share"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/subscription"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/fetchfile"
)

func TestDescribe_MapsTheErrorsOfTheSubscriptionMethodsToTheCodesTheFrontendReads(t *testing.T) {
	for name, one := range map[string]struct {
		err  error
		want server.ErrorCode
	}{
		"server away":            {err: sessiondomain.ErrUnreachable, want: server.CodeUnavailable},
		"session unreachable":    {err: sessiondomain.ErrUnreachable, want: server.CodeUnavailable},
		"already subscribed":     {err: fmt.Errorf("checkout: %w", subscription.ErrAlreadySubscribed), want: server.CodeAlreadyExists},
		"billing unavailable":    {err: subscription.ErrBillingUnavailable, want: server.CodeFailedPrecondition},
		"no identity":            {err: sessiondomain.ErrNoIdentity, want: server.CodeFailedPrecondition},
		"key store":              {err: sessiondomain.ErrKeyStore, want: server.CodeFailedPrecondition},
		"no active subscription": {err: subscription.ErrNoActiveSubscription, want: server.CodeFailedPrecondition},
		"same plan":              {err: fmt.Errorf("change: %w", subscription.ErrSamePlan), want: server.CodeAlreadyExists},
		"unknown plan":           {err: subscription.ErrUnknownPlan, want: server.CodeInvalidArgument},
		"another error":          {err: errors.New("broken"), want: server.CodeInternal},
	} {
		if got := NewFailures().Describe(t.Context(), name, one.err).Code; got != one.want {
			t.Errorf("%s: code = %q, want %q", name, got, one.want)
		}
	}
}

func TestDescribe_DistinguishesShareErrorsFromOtherErrors(t *testing.T) {
	for name, one := range map[string]struct {
		err        error
		wantCode   server.ErrorCode
		wantKey    string
		wantParams map[string]string
	}{
		"own identity": {err: fmt.Errorf("add: %w", share.ErrOwnIdentity), wantCode: server.CodeFailedPrecondition, wantKey: "error.ownIdentity"},
		"a share in the way": {err: fmt.Errorf("share: %w", share.NestingError{Kind: share.ErrHoldsShare, Folder: "", Shared: "Recipes"}),
			wantCode: server.CodeFailedPrecondition, wantKey: "error.vaultHoldsShare", wantParams: map[string]string{"folder": "", "shared": "Recipes"}},
		"a folder inside a share": {err: share.NestingError{Kind: share.ErrInsideShare, Folder: "Home/Food/Fruit", Shared: "Home/Food"},
			wantCode: server.CodeFailedPrecondition, wantKey: "error.folderInSharedFolder", wantParams: map[string]string{"folder": "Home/Food/Fruit", "shared": "Home/Food"}},
		"a folder containing a share": {err: share.NestingError{Kind: share.ErrHoldsShare, Folder: "Home", Shared: "Home/Food"},
			wantCode: server.CodeFailedPrecondition, wantKey: "error.folderHoldsShare", wantParams: map[string]string{"folder": "Home", "shared": "Home/Food"}},
		"the vault again": {err: share.NestingError{Kind: share.ErrInsideShare, Folder: "", Shared: ""},
			wantCode: server.CodeFailedPrecondition, wantKey: "error.vaultSharedAlready", wantParams: map[string]string{"folder": "", "shared": ""}},
		"the same folder": {err: share.NestingError{Kind: share.ErrInsideShare, Folder: "food", Shared: "Food"},
			wantCode: server.CodeFailedPrecondition, wantKey: "error.folderSharedAlready", wantParams: map[string]string{"folder": "food", "shared": "Food"}},
		"a folder of a shared vault": {err: share.NestingError{Kind: share.ErrInsideShare, Folder: "Food", Shared: ""},
			wantCode: server.CodeFailedPrecondition, wantKey: "error.folderInSharedVault", wantParams: map[string]string{"folder": "Food", "shared": ""}},
		"share ended":      {err: share.ErrEnded, wantCode: server.CodeFailedPrecondition, wantKey: "health.shareEnded"},
		"unavailable link": {err: share.ErrLinkExpired, wantCode: server.CodeFailedPrecondition, wantKey: "error.linkExpired"},
		"not a code":       {err: fmt.Errorf("%w: base64", share.ErrBadCode), wantCode: server.CodeInvalidArgument, wantKey: "error.badCode"},
		"no such share":    {err: share.ErrUnknownShare, wantCode: server.CodeNotFound, wantKey: "error.unknownShare"},
		"another error":    {err: errors.New("broken"), wantCode: server.CodeInternal, wantKey: keyGeneric},
		"a changed file":   {err: fmt.Errorf("drop: %w", host.ErrChanged), wantCode: server.CodeFailedPrecondition, wantKey: "error.fileChanged"},
		"a folder not left": {err: errors.Join(share.ErrNotLeft, errors.New("disk full")),
			wantCode: server.CodeFailedPrecondition, wantKey: "error.folderNotLeft"},
		"changed identity": {err: share.ErrChangedIdentity, wantCode: server.CodeFailedPrecondition, wantKey: "error.readerIdentityChanged"},
		"the most readers": {err: fmt.Errorf("add: %w", share.ErrShareFull), wantCode: server.CodeFailedPrecondition, wantKey: "error.shareFull"},
		"a full log": {err: fmt.Errorf("rotate: %w", share.ErrShareLogFull),
			wantCode: server.CodeFailedPrecondition, wantKey: "error.shareLogFull"},
		"a name over 200 bytes": {err: fmt.Errorf("add: %w", share.ErrLabelTooLong), wantCode: server.CodeFailedPrecondition, wantKey: "error.labelTooLong"},
		"refused by the server": {err: share.ErrReaderNotAdded, wantCode: server.CodeFailedPrecondition, wantKey: "error.readerNotAdded"},
	} {
		if got := NewFailures().Describe(t.Context(), name, one.err); got.Code != one.wantCode || got.Message != one.wantKey || !maps.Equal(got.Params, one.wantParams) {
			t.Errorf("%s: Describe = %+v, want %q %q %v", name, got, one.wantCode, one.wantKey, one.wantParams)
		}
	}
}

func TestDescribe_ReplacesAnUnknownErrorWithTheGenericKeyAndLogsTheChain(t *testing.T) {
	var logged bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logged, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })
	for name, err := range map[string]error{
		"a file name":      fmt.Errorf("write journal-catalog.json: %w", errors.New("open /home/anna/.numen/x: permission denied")),
		"a refused socket": errors.New("dial tcp 127.0.0.1:8080: connect: connection refused"),
		"a Go chain":       fmt.Errorf("sync vault 3f9a: %w", fmt.Errorf("pass: %w", errors.New("internal error"))),
	} {
		logged.Reset()
		failure := NewFailures().Describe(t.Context(), "connect-vault", err)
		if failure.Message != keyGeneric || failure.Code != server.CodeInternal || failure.Params != nil {
			t.Errorf("%s: got %+v, want the generic key alone", name, failure)
		}
		if line := logged.String(); !strings.Contains(line, "connect-vault") || !strings.Contains(line, "level=WARN") || !strings.Contains(line, "error=") {
			t.Errorf("%s: log = %q, want a warning with the operation and the chain", name, line)
		}
	}
}

func TestDescribe_HidesFileNames(t *testing.T) {
	wrapped := fmt.Errorf("write journal-catalog.json: %w", host.ErrNotExist)
	failure := NewFailures().Describe(t.Context(), "connect-vault", wrapped)
	if failure.Message != "error.fileGone" || failure.Params != nil {
		t.Errorf("Describe = %+v, want the key with no params", failure)
	}
}

func TestDescribe_ExplainsFirstSyncFailures(t *testing.T) {
	for name, one := range map[string]struct {
		err        error
		want       string
		wantParams map[string]string
	}{
		"folder gone": {
			err:  fmt.Errorf("connect: %w", vaultlink.FolderMissingError{Name: "Recipes", Path: "/home/anna/Recipes"}),
			want: "error.folderMissing", wantParams: map[string]string{"name": "Recipes", "path": "/home/anna/Recipes"},
		},
		"server away": {err: fmt.Errorf("get catalog: %w", sessiondomain.ErrUnreachable), want: "error.unreachable"},
		"no plan":     {err: fmt.Errorf("append: %w", transfer.ErrWriteNotAllowed), want: "error.noPlan"},
		"quota":       {err: fmt.Errorf("append: %w", transfer.QuotaExceededError{Used: 5, Limit: 4}), want: "error.storageFull"},
		"restricted": {
			err:  fmt.Errorf("append: %w", transfer.AccountRestrictedError{ReasonCode: "abuse_review", Cause: nil}),
			want: "error.accountRestrictedReason", wantParams: map[string]string{"reason": "abuse_review"},
		},
		"restricted without a code": {
			err:  transfer.AccountRestrictedError{ReasonCode: "", Cause: nil},
			want: "error.accountRestricted",
		},
		"no vaults": {err: fmt.Errorf("write: %w", vaultlink.ErrNoVaults), want: "error.noVaults"},
		"catalog not verified": {
			err:  fmt.Errorf("list: %w: entry 1: the signature is not valid", vaultlink.ErrInvalidCatalog),
			want: "error.invalidCatalog",
		},
		"no identity":         {err: sessiondomain.ErrNoIdentity, want: "error.noIdentity"},
		"key store":           {err: sessiondomain.ErrKeyStore, want: "health.keyStoreFailed"},
		"no server":           {err: sessiondomain.ErrNoServer, want: "error.noServer"},
		"account deleted":     {err: fmt.Errorf("sign in: %w", sessiondomain.ErrAccountDeleted), want: "error.accountDeleted"},
		"file with no record": {err: fmt.Errorf("download a.pdf: %w", fetchfile.ErrNoRecord), want: "error.fileNotInCloud"},
		"file already here":   {err: fmt.Errorf("download a.pdf: %w", fetchfile.ErrNotAbsent), want: "error.fileOnDevice"},
	} {
		failure := NewFailures().Describe(t.Context(), "connect-vault", one.err)
		if failure.Message != one.want || !maps.Equal(failure.Params, one.wantParams) {
			t.Errorf("%s: got %+v, want %q %v", name, failure, one.want, one.wantParams)
		}
		if failure.Code == server.CodeInternal {
			t.Errorf("%s: code = %q, want a code of a known failure", name, failure.Code)
		}
	}
}

func TestDescribe_LogsTheSameFailureOfAnOperationOnce(t *testing.T) {
	var logged bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logged, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })
	failure := errors.New("the identity of this device could not be read")
	failures := NewFailures()

	failures.Describe(t.Context(), "get-status-once", failure)
	failures.Describe(t.Context(), "get-status-once", failure)
	failures.Describe(t.Context(), "get-status-once", failure)
	failures.Describe(t.Context(), "get-status-once", errors.New("another failure"))

	if lines := strings.Count(logged.String(), "level=WARN"); lines != 2 {
		t.Errorf("logged %d warnings, want 2: one for each distinct failure\n%s", lines, logged.String())
	}
}

func TestDescribe_AnswersAStoppedOrCanceledTransferAsUnavailable(t *testing.T) {
	for name, one := range map[string]struct {
		err     error
		wantKey string
	}{
		"stalled":   {err: fmt.Errorf("download a range: %w", transfer.ErrTransferStalled), wantKey: "error.stalled"},
		"cut short": {err: fmt.Errorf("stopped: %w", io.ErrUnexpectedEOF), wantKey: "error.stalled"},
		"canceled":  {err: fmt.Errorf("download: %w", context.Canceled), wantKey: "error.transferCanceled"},
		"too late":  {err: context.DeadlineExceeded, wantKey: "error.stalled"},
	} {
		if got := NewFailures().Describe(t.Context(), name, one.err); got.Code != server.CodeUnavailable || got.Message != one.wantKey {
			t.Errorf("%s: Describe = %+v, want %q %q", name, got, server.CodeUnavailable, one.wantKey)
		}
	}
}

func TestGetDetail_NamesTheWaitBeforeTheNextPassWhenTheServerLimitsTheCalls(t *testing.T) {
	for wait, want := range map[time.Duration]string{30 * time.Second: "1", 3 * time.Minute: "3", 181 * time.Second: "4"} {
		err := fmt.Errorf("pull: %w", sessiondomain.RateLimitedError{RetryAfter: wait, Cause: errors.New("resource_exhausted: too many requests")})
		if key, params := GetDetail(err); key != "health.serverBusyWait" || params["minutes"] != want {
			t.Errorf("GetDetail(%v) = %q %v, want the wait of %s minutes", wait, key, params, want)
		}
	}
}

func TestGetDetail_ReturnsTheKeyOfTheFailureAndItsParams(t *testing.T) {
	for name, one := range map[string]struct {
		err        error
		wantKey    string
		wantParams map[string]string
	}{
		"folder gone": {
			err:     fmt.Errorf("pass: %w", vaultlink.FolderMissingError{Name: "Recipes", Path: "/home/anna/Recipes"}),
			wantKey: "error.folderMissing", wantParams: map[string]string{"name": "Recipes", "path": "/home/anna/Recipes"},
		},
		"restricted": {
			err:     transfer.AccountRestrictedError{ReasonCode: "abuse_review", Cause: nil},
			wantKey: "error.accountRestrictedReason", wantParams: map[string]string{"reason": "abuse_review"},
		},
		"restricted without a code": {err: transfer.AccountRestrictedError{ReasonCode: "", Cause: nil}, wantKey: "error.accountRestricted"},
		"server away":               {err: fmt.Errorf("pull: %w", sessiondomain.ErrUnreachable), wantKey: "error.unreachable"},
		"a share gone back":         {err: fmt.Errorf("pull: %w", share.ErrRolledBack), wantKey: "error.shareWentBack"},
		"an own reader code":        {err: share.ErrOwnIdentity, wantKey: "error.ownIdentity"},
		"another error":             {err: errors.New("broken"), wantKey: "error.unknown"},
	} {
		if key, params := GetDetail(one.err); key != one.wantKey || !maps.Equal(params, one.wantParams) {
			t.Errorf("%s: GetDetail = %q %v, want %q %v", name, key, params, one.wantKey, one.wantParams)
		}
	}
}

func TestDescribe_AnswersARateLimitWithoutTheWait(t *testing.T) {
	err := sessiondomain.RateLimitedError{RetryAfter: time.Minute, Cause: errors.New("resource_exhausted: too many requests")}

	failure := NewFailures().Describe(t.Context(), "list-plans", err)

	if failure.Code != server.CodeUnavailable || failure.Message != "error.serverBusy" || failure.Params != nil {
		t.Errorf("Describe = %+v, want the busy key", failure)
	}
}
