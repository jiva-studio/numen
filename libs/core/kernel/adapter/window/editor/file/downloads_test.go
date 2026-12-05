package file_test

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"connectrpc.com/connect"

	"github.com/jiva-studio/numen/libs/shared/note/domain"
	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"

	filewindow "github.com/jiva-studio/numen/libs/core/kernel/adapter/window/editor/file"
	plugindomain "github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	vaultdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/vault"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/file"
)

// provider is the file provider plugin, at the edge of the core: it records what it is asked and answers
// with a failure set by the test.
type provider struct {
	calls    []string
	err      error
	progress vaultdomain.DownloadProgress
}

func (p *provider) GetDownloadProgress(_ context.Context, v domain.Vault, path string) (vaultdomain.DownloadProgress, error) {
	p.calls = append(p.calls, "progress "+string(v.ID)+" "+path)
	return p.progress, p.err
}

func (p *provider) FetchFile(_ context.Context, v domain.Vault, path string) error {
	p.calls = append(p.calls, "fetch "+string(v.ID)+" "+path)
	return p.err
}

func (p *provider) DropDownload(_ context.Context, v domain.Vault, path string) error {
	p.calls = append(p.calls, "drop "+string(v.ID)+" "+path)
	return p.err
}

func newDownloadsHandler(shown window, p *provider) *filewindow.Handler {
	return filewindow.NewHandler(nil, nil, filewindow.NewDownloads(shown, file.NewFetchFile(p), file.NewDropDownload(p), file.NewGetDownloadProgress(p)), nil)
}

func TestFetchingAFileAsksTheProviderForTheFileOfTheShownVault(t *testing.T) {
	p := &provider{}
	handler := newDownloadsHandler(window{vault: domain.Vault{ID: "v-1"}}, p)

	_, err := handler.FetchFile(t.Context(), connect.NewRequest(&v1.FetchFileRequest{Path: "Books/Guide.pdf"}))

	if err != nil {
		t.Fatal(err)
	}
	if len(p.calls) != 1 || p.calls[0] != "fetch v-1 Books/Guide.pdf" {
		t.Errorf("the provider was asked %q", p.calls)
	}
}

func TestDroppingADownloadAsksTheProviderForTheFileOfTheShownVault(t *testing.T) {
	p := &provider{}
	handler := newDownloadsHandler(window{vault: domain.Vault{ID: "v-1"}}, p)

	_, err := handler.DropDownload(t.Context(), connect.NewRequest(&v1.DropDownloadRequest{Path: "Books/Guide.pdf"}))

	if err != nil {
		t.Fatal(err)
	}
	if len(p.calls) != 1 || p.calls[0] != "drop v-1 Books/Guide.pdf" {
		t.Errorf("the provider was asked %q", p.calls)
	}
}

func TestADownloadRefusedByTheProviderKeepsItsCodeAndMessage(t *testing.T) {
	refusal := connect.NewError(connect.CodeFailedPrecondition, errors.New("The file has changes that are not sent"))
	handler := newDownloadsHandler(window{vault: domain.Vault{ID: "v-1"}}, &provider{err: refusal})

	_, err := handler.DropDownload(t.Context(), connect.NewRequest(&v1.DropDownloadRequest{Path: "a.pdf"}))

	var failure *connect.Error
	if !errors.As(err, &failure) || failure.Code() != connect.CodeFailedPrecondition || failure.Message() != "The file has changes that are not sent" {
		t.Errorf("the call failed with %v", err)
	}
}

func TestFetchFile_NoProviderPlugin_FailedPrecondition(t *testing.T) {
	missing := &plugindomain.UnavailableError{Capability: "files.provider", Reason: plugindomain.NotInstalled}
	handler := newDownloadsHandler(window{vault: domain.Vault{ID: "v-1"}}, &provider{err: missing})

	_, err := handler.FetchFile(t.Context(), connect.NewRequest(&v1.FetchFileRequest{Path: "a.pdf"}))

	if connect.CodeOf(err) != connect.CodeFailedPrecondition {
		t.Errorf("the call failed with %v", err)
	}
}

func TestADownloadInAWindowWithoutAVaultFails(t *testing.T) {
	p := &provider{}
	handler := newDownloadsHandler(window{}, p)

	_, err := handler.FetchFile(t.Context(), connect.NewRequest(&v1.FetchFileRequest{Path: "a.pdf"}))

	if connect.CodeOf(err) != connect.CodeFailedPrecondition || len(p.calls) != 0 {
		t.Errorf("the call failed with %v and asked the provider %q", err, p.calls)
	}
}

func TestFetchFile_ProviderConnectionBreaksOrTimesOut_AnswersWithTheSentenceOfTheInterruption(t *testing.T) {
	for name, cause := range map[string]error{
		"lost":     connect.NewError(connect.CodeUnknown, errors.New("EOF")),
		"canceled": connect.NewError(connect.CodeCanceled, errors.New("context canceled")),
		"too long": connect.NewError(connect.CodeDeadlineExceeded, errors.New("deadline")),
		"plain":    context.Canceled,
	} {
		handler := newDownloadsHandler(window{vault: domain.Vault{ID: "v-1"}}, &provider{err: cause})

		_, err := handler.FetchFile(t.Context(), connect.NewRequest(&v1.FetchFileRequest{Path: "a.pdf"}))

		var failure *connect.Error
		if !errors.As(err, &failure) || failure.Code() != connect.CodeUnavailable || failure.Message() != "The download was interrupted. Try again." {
			t.Errorf("%s: the call failed with %v", name, err)
		}
	}
}

func TestGetDownloadProgress_RunningDownload_AnswersWithTheBytesOfTheProviderForTheShownVault(t *testing.T) {
	p := &provider{progress: vaultdomain.DownloadProgress{IsKnown: true, BytesDone: 5, BytesTotal: 9}}
	handler := newDownloadsHandler(window{vault: domain.Vault{ID: "v-1"}}, p)

	answer, err := handler.GetDownloadProgress(t.Context(), connect.NewRequest(&v1.GetDownloadProgressRequest{Path: "Books/Guide.pdf"}))

	if err != nil {
		t.Fatal(err)
	}
	if !answer.Msg.GetIsKnown() || answer.Msg.GetBytesDone() != 5 || answer.Msg.GetBytesTotal() != 9 {
		t.Errorf("the answer is %v", answer.Msg)
	}
	if len(p.calls) != 1 || p.calls[0] != "progress v-1 Books/Guide.pdf" {
		t.Errorf("the provider was asked %q", p.calls)
	}
}

func TestGetDownloadProgress_NoProviderPlugin_AnswersNotKnown(t *testing.T) {
	missing := &plugindomain.UnavailableError{Capability: "files.provider", Reason: plugindomain.NotInstalled}
	handler := newDownloadsHandler(window{vault: domain.Vault{ID: "v-1"}}, &provider{err: missing})

	answer, err := handler.GetDownloadProgress(t.Context(), connect.NewRequest(&v1.GetDownloadProgressRequest{Path: "a.pdf"}))

	if err != nil {
		t.Fatal(err)
	}
	if answer.Msg.GetIsKnown() {
		t.Errorf("the answer is %v", answer.Msg)
	}
}

func TestGetDownloadProgress_ProviderFails_ReturnsTheFailure(t *testing.T) {
	refusal := connect.NewError(connect.CodeFailedPrecondition, errors.New("refused"))
	handler := newDownloadsHandler(window{vault: domain.Vault{ID: "v-1"}}, &provider{err: refusal})

	_, err := handler.GetDownloadProgress(t.Context(), connect.NewRequest(&v1.GetDownloadProgressRequest{Path: "a.pdf"}))

	if connect.CodeOf(err) != connect.CodeFailedPrecondition {
		t.Errorf("the call failed with %v", err)
	}
}

func TestGetDownloadProgress_WindowWithoutAVault_Fails(t *testing.T) {
	p := &provider{}
	handler := newDownloadsHandler(window{}, p)

	_, err := handler.GetDownloadProgress(t.Context(), connect.NewRequest(&v1.GetDownloadProgressRequest{Path: "a.pdf"}))

	if connect.CodeOf(err) != connect.CodeFailedPrecondition || len(p.calls) != 0 {
		t.Errorf("the call failed with %v and asked the provider %q", err, p.calls)
	}
}

func TestFetchFile_ProviderNeedsAnUnmetRequirement_NamesItInTheHeader(t *testing.T) {
	unmet := &plugindomain.UnavailableError{
		PluginID: "md.numen.tools.sync", Reason: plugindomain.RequirementUnmet, Requirement: "identity",
		Err: errors.New("it requires identity"),
	}
	handler := newDownloadsHandler(window{vault: domain.Vault{ID: "v-1"}}, &provider{err: fmt.Errorf("fetch file: %w", unmet)})

	_, err := handler.FetchFile(t.Context(), connect.NewRequest(&v1.FetchFileRequest{Path: "a.pdf"}))

	var failure *connect.Error
	if !errors.As(err, &failure) || failure.Code() != connect.CodeFailedPrecondition {
		t.Fatalf("the call failed with %v", err)
	}
	if got := failure.Meta().Get(filewindow.UnmetRequirementHeader); got != "identity" {
		t.Errorf("the header names %q, want identity", got)
	}
}

func TestFetchFile_ProviderUnavailableForAnotherReason_NamesNoRequirement(t *testing.T) {
	disabled := &plugindomain.UnavailableError{PluginID: "md.numen.tools.sync", Reason: plugindomain.Disabled}
	handler := newDownloadsHandler(window{vault: domain.Vault{ID: "v-1"}}, &provider{err: disabled})

	_, err := handler.FetchFile(t.Context(), connect.NewRequest(&v1.FetchFileRequest{Path: "a.pdf"}))

	var failure *connect.Error
	if !errors.As(err, &failure) || failure.Meta().Get(filewindow.UnmetRequirementHeader) != "" {
		t.Errorf("the call failed with %v", err)
	}
}
