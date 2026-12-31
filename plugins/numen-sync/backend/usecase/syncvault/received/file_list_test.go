package received_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/restore"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/share"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/pulltest"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/missingfiles"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/syncvault/filelist"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/syncvault/received"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/syncvault/syncvaulttest"
)

const recipes domain.VaultID = "recipes"

var errAway = errors.New("the server is away")

// slowShare answers a pull with result and err a minute after it started.
type slowShare struct {
	clock  *syncvaulttest.Clock
	result restore.PullResult
	err    error
}

func (s *slowShare) Execute(context.Context, domain.VaultID) (restore.PullResult, error) {
	s.clock.Time = s.clock.Time.Add(time.Minute)
	return s.result, s.err
}

func TestSyncReceivedShares_StatesTheListOfFilesOnlyAfterACompletePull(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		result    restore.PullResult
		pullErr   error
		statusErr error
		wantErr   error
		want      bool
	}{
		"every change was read":      {result: restore.PullResult{IsComplete: true}, want: true},
		"a change was left out":      {result: restore.PullResult{Conflicts: []string{"Soup.md"}}},
		"the pull failed":            {result: restore.PullResult{IsComplete: true}, pullErr: errAway, wantErr: errAway},
		"the owner ended the share":  {pullErr: share.ErrEnded, wantErr: share.ErrEnded},
		"the status was not written": {result: restore.PullResult{IsComplete: true}, statusErr: errAway, wantErr: errAway},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			startedAt := time.Date(2026, time.March, 15, 10, 0, 0, 0, time.UTC)
			clock, absent := &syncvaulttest.Clock{Time: startedAt}, &pulltest.Absent{}
			// Scan.pdf was deleted on this device: it has a record and no file.
			state := &syncvaulttest.State{Records: []transfer.FileRecord{{FileID: []byte{1}, Path: "Scan.pdf", BaseHash: "the scan"}}}
			vault := &pulltest.Host{Absent: absent, Files: &pulltest.Files{}}
			files := filelist.NewReportCompleteList(filelist.Deps{
				Host: vault, Records: state, Links: state, Missing: missingfiles.NewListMissingFiles(vault, nil),
			})
			pass := received.NewSyncReceivedShares(received.Deps{
				Receive: &slowShare{clock: clock, result: tc.result, err: tc.pullErr}, Files: files,
				Health: syncvaulttest.NewHealth(), Progress: &syncvaulttest.Progress{WriteErr: tc.statusErr}, Clock: clock,
			})

			if err := pass.Execute(t.Context(), recipes); !errors.Is(err, tc.wantErr) {
				t.Fatalf("Execute() = %v, want %v", err, tc.wantErr)
			}

			var want []time.Time
			if tc.want {
				want = []time.Time{startedAt}
			}
			if !slices.Equal(absent.CompletedAt, want) {
				t.Errorf("the list was stated complete at %v, want %v", absent.CompletedAt, want)
			}
		})
	}
}

func TestSyncReceivedShares_ReturnsTheErrorOfTheListOfFiles(t *testing.T) {
	t.Parallel()
	clock := &syncvaulttest.Clock{}
	pass := received.NewSyncReceivedShares(received.Deps{
		Receive: &slowShare{clock: clock, result: restore.PullResult{IsComplete: true}}, Files: closedVault{},
		Health: syncvaulttest.NewHealth(), Progress: &syncvaulttest.Progress{}, Clock: clock,
	})

	if err := pass.Execute(t.Context(), recipes); !errors.Is(err, host.ErrNotExist) {
		t.Errorf("Execute() = %v, want the error of the host", err)
	}
}

type closedVault struct{}

func (closedVault) ExecuteReceived(context.Context, domain.VaultID, time.Time) error {
	return host.ErrNotExist
}
