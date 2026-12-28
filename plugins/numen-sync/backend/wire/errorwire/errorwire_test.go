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

func TestGetCode_MapsTheErrorsOfTheSubscriptionMethodsToTheCodesTheFrontendReads(t *testing.T) {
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
		if got := GetCode(one.err); got != one.want {
			t.Errorf("%s: code = %q, want %q", name, got, one.want)
		}
	}
}

func TestGetCodeAndDescribe_DistinguishShareErrorsFromOtherErrors(t *testing.T) {
	for name, one := range map[string]struct {
		err      error
		wantCode server.ErrorCode
		wantText string
	}{
		"own identity":   {err: fmt.Errorf("add: %w", share.ErrOwnIdentity), wantCode: server.CodeFailedPrecondition, wantText: "That is your own identity"},
		"inside a share": {err: share.ErrInsideShare, wantCode: server.CodeFailedPrecondition, wantText: "A folder inside a shared folder cannot be shared"},
		"a share in the way": {err: fmt.Errorf("share: %w", share.NestingError{Kind: share.ErrHoldsShare, Folder: "", Shared: "Recipes"}),
			wantCode: server.CodeFailedPrecondition, wantText: "The vault cannot be shared while its folder «Recipes» is shared"},
		"a folder inside a share": {err: share.NestingError{Kind: share.ErrInsideShare, Folder: "Home/Food/Fruit", Shared: "Home/Food"},
			wantCode: server.CodeFailedPrecondition, wantText: "«Home/Food/Fruit» is inside the shared folder «Home/Food»"},
		"a folder containing a share": {err: share.NestingError{Kind: share.ErrHoldsShare, Folder: "Home", Shared: "Home/Food"},
			wantCode: server.CodeFailedPrecondition, wantText: "«Home» cannot be shared while its folder «Home/Food» is shared"},
		"share ended":      {err: share.ErrEnded, wantCode: server.CodeFailedPrecondition, wantText: "The owner ended this share"},
		"unavailable link": {err: share.ErrLinkExpired, wantCode: server.CodeFailedPrecondition, wantText: "The link stopped working."},
		"not a code":       {err: fmt.Errorf("%w: base64", share.ErrBadCode), wantCode: server.CodeInvalidArgument, wantText: "This is not a reader code or an invitation."},
		"no such share":    {err: share.ErrUnknownShare, wantCode: server.CodeNotFound, wantText: "This share does not exist or is not meant for you."},
		"another error":    {err: errors.New("broken"), wantCode: server.CodeInternal, wantText: GenericText},
		"a changed file":   {err: fmt.Errorf("drop: %w", host.ErrChanged), wantCode: server.CodeFailedPrecondition, wantText: "The file changed while it was read. Try again."},
		"a folder not left": {err: errors.Join(share.ErrNotLeft, errors.New("disk full")),
			wantCode: server.CodeFailedPrecondition, wantText: "The folder was not left: the change could not be saved on this device"},
		"changed identity": {err: share.ErrChangedIdentity, wantCode: server.CodeFailedPrecondition, wantText: "This person has another identity than before"},
		"the most readers": {err: fmt.Errorf("add: %w", share.ErrShareFull), wantCode: server.CodeFailedPrecondition, wantText: "The folder has the most readers (10,000)"},
		"a full log": {err: fmt.Errorf("rotate: %w", share.ErrShareLogFull),
			wantCode: server.CodeFailedPrecondition, wantText: "This folder has had too many sharing changes; stop sharing it and share it again"},
		"a name over 200 bytes": {err: fmt.Errorf("add: %w", share.ErrLabelTooLong), wantCode: server.CodeFailedPrecondition, wantText: "The name is too long"},
		"refused by the server": {err: share.ErrReaderNotAdded, wantCode: server.CodeFailedPrecondition, wantText: "The reader could not be added; the reader may not have signed in to sync yet"},
	} {
		if got := GetCode(one.err); got != one.wantCode {
			t.Errorf("%s: code = %q, want %q", name, got, one.wantCode)
		}
		if _, got := NewFailures().Describe(t.Context(), name, one.err); got != one.wantText {
			t.Errorf("%s: text = %q, want %q", name, got, one.wantText)
		}
	}
}

func TestDescribe_ReplacesAnUnknownErrorWithTheGenericTextAndLogsTheChain(t *testing.T) {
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
		code, text := NewFailures().Describe(t.Context(), "connect-vault", err)
		if text != GenericText || code != server.CodeInternal {
			t.Errorf("%s: got %q %q, want the generic text", name, code, text)
		}
		if line := logged.String(); !strings.Contains(line, "connect-vault") || !strings.Contains(line, "level=WARN") || !strings.Contains(line, "error=") {
			t.Errorf("%s: log = %q, want a warning with the operation and the chain", name, line)
		}
	}
}

func TestDescribe_HidesFileNames(t *testing.T) {
	wrapped := fmt.Errorf("write journal-catalog.json: %w", host.ErrNotExist)
	_, text := NewFailures().Describe(t.Context(), "connect-vault", wrapped)
	if strings.Contains(text, "journal-catalog.json") || strings.Contains(text, "file does not exist") {
		t.Errorf("text = %q, want no file name and no Go text", text)
	}
}

func TestDescribe_ExplainsFirstSyncFailures(t *testing.T) {
	for name, one := range map[string]struct {
		err  error
		want string
	}{
		"folder gone": {
			err:  fmt.Errorf("connect: %w", vaultlink.FolderMissingError{Name: "Recipes", Path: "/home/anna/Recipes"}),
			want: "The folder of the vault «Recipes» is missing: /home/anna/Recipes. Remove the vault from the list or restore the folder.",
		},
		"server away": {err: fmt.Errorf("get catalog: %w", sessiondomain.ErrUnreachable), want: "Can't connect right now. Check your internet connection and try again."},
		"no plan":     {err: fmt.Errorf("append: %w", transfer.ErrWriteNotAllowed), want: "Your plan does not allow syncing: choose a plan."},
		"quota":       {err: fmt.Errorf("append: %w", transfer.QuotaExceededError{Used: 5, Limit: 4}), want: textStorageFull},
		"restricted": {
			err:  fmt.Errorf("append: %w", transfer.AccountRestrictedError{ReasonCode: "abuse_review", Cause: nil}),
			want: "Sync is read-only for this account: writing is limited. Reason: abuse_review. Write to support@numen.md and give this reason.",
		},
		"restricted without a code": {
			err:  transfer.AccountRestrictedError{ReasonCode: "", Cause: nil},
			want: "Sync is read-only for this account: writing is limited. Write to support@numen.md.",
		},
		"no vaults": {err: fmt.Errorf("write: %w", vaultlink.ErrNoVaults), want: "There is no vault with a folder to sync. Add a vault, or restore the folder of one."},
		"catalog not verified": {
			err:  fmt.Errorf("list: %w: entry 1: the signature is not valid", vaultlink.ErrInvalidCatalog),
			want: "The list of synced vaults on the sync server did not pass its check.",
		},
		"no identity":         {err: sessiondomain.ErrNoIdentity, want: "Sync is not set up on this computer. Create an identity or restore one in the settings."},
		"key store":           {err: sessiondomain.ErrKeyStore, want: "Could not read this device's identity. Check the system keychain."},
		"no server":           {err: sessiondomain.ErrNoServer, want: "No sync server is set. Enter the server address in the settings."},
		"account deleted":     {err: fmt.Errorf("sign in: %w", sessiondomain.ErrAccountDeleted), want: "The account was deleted. The notes stay on this computer."},
		"file with no record": {err: fmt.Errorf("download a.pdf: %w", fetchfile.ErrNoRecord), want: "This file is not on the sync server for this vault."},
		"file already here":   {err: fmt.Errorf("download a.pdf: %w", fetchfile.ErrNotAbsent), want: "This file is on this computer already."},
	} {
		code, text := NewFailures().Describe(t.Context(), "connect-vault", one.err)
		if text != one.want {
			t.Errorf("%s: text = %q, want %q", name, text, one.want)
		}
		if code == server.CodeInternal {
			t.Errorf("%s: code = %q, want a code of a known failure", name, code)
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

func TestGetCodeAndDescribe_AnswerAStoppedOrCanceledTransferWithAPlainSentence(t *testing.T) {
	for name, one := range map[string]struct {
		err      error
		wantText string
	}{
		"stalled":   {err: fmt.Errorf("download a range: %w", transfer.ErrTransferStalled), wantText: "The sync server stopped sending. Try again."},
		"cut short": {err: fmt.Errorf("stopped: %w", io.ErrUnexpectedEOF), wantText: "The sync server stopped sending. Try again."},
		"canceled":  {err: fmt.Errorf("download: %w", context.Canceled), wantText: "The transfer was canceled."},
		"too late":  {err: context.DeadlineExceeded, wantText: "The sync server stopped sending. Try again."},
	} {
		if got := GetCode(one.err); got != server.CodeUnavailable {
			t.Errorf("%s: code = %q, want %q", name, got, server.CodeUnavailable)
		}
		if _, got := NewFailures().Describe(t.Context(), name, one.err); got != one.wantText {
			t.Errorf("%s: text = %q, want %q", name, got, one.wantText)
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
		"a failure with no key":     {err: share.ErrOwnIdentity, wantKey: "That is your own identity"},
		"another error":             {err: errors.New("broken"), wantKey: "error.unknown"},
	} {
		if key, params := GetDetail(one.err); key != one.wantKey || !maps.Equal(params, one.wantParams) {
			t.Errorf("%s: GetDetail = %q %v, want %q %v", name, key, params, one.wantKey, one.wantParams)
		}
	}
}

func TestDescribe_AnswersARateLimitWithAPlainSentence(t *testing.T) {
	err := sessiondomain.RateLimitedError{RetryAfter: time.Minute, Cause: errors.New("resource_exhausted: too many requests")}

	code, text := NewFailures().Describe(t.Context(), "list-plans", err)

	if code != server.CodeUnavailable || text != "The sync server is busy. Try again in a minute." {
		t.Errorf("Describe = %q %q, want the busy sentence", code, text)
	}
}
