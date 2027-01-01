package model_test

import (
	"context"
	"testing"
	"testing/synctest"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/clock"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"

	"github.com/jiva-studio/numen/plugins/engines-speech/backend/domain/language"
	"github.com/jiva-studio/numen/plugins/engines-speech/backend/usecase/model"
)

func TestPendingCheckSkipsCanceledAndClosedRequests(t *testing.T) {
	d := newDevice()
	files := model.NewFiles(d.FetchFile, clock.System{})
	t.Cleanup(files.Close)
	spoken := getLanguage(t, "ru")
	resume := func(context.Context, domain.VaultID) { t.Error("resumed a canceled or closed request") }
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if files.CheckPending(ctx, spoken, "Lectures", resume) {
		t.Error("the canceled request was ready")
	}
	files.Close()
	if files.CheckPending(t.Context(), spoken, "Lectures", resume) {
		t.Error("the closed store was ready")
	}
	if count := d.countFetches(spoken.Model); count != 0 {
		t.Errorf("started %d downloads", count)
	}
}

func TestPendingCheckForgetsARequestCanceledDuringLookup(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		d := newDevice()
		spoken := getLanguage(t, "ru")
		arrive := d.setMissing(spoken.Model)
		files := model.NewFiles(d.FetchFile, clock.System{})
		defer files.Close()
		resume := func(context.Context, domain.VaultID) { t.Error("resumed a canceled request") }
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		ready := make(chan bool, 1)
		go func() { ready <- files.CheckPending(ctx, spoken, "Lectures", resume) }()
		synctest.Wait()
		cancel()
		if <-ready {
			t.Fatal("the canceled request was ready")
		}
		arrive()
		synctest.Wait()
		if !files.CheckPending(t.Context(), spoken, "Lectures", resume) {
			t.Error("the canceled request blocked a new lookup")
		}
	})
}

func TestPendingVaultWaitsForBothFilesInEitherOrder(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		spoken := getLanguage(t, "ru")
		for _, ids := range [][2]string{{spoken.Model, language.Detector}, {language.Detector, spoken.Model}} {
			d := newDevice()
			d.err = errOffline
			files := model.NewFiles(d.FetchFile, clock.System{})
			defer files.Close()
			resumed := make(chan domain.VaultID, 2)
			resume := func(_ context.Context, vault domain.VaultID) { resumed <- vault }
			if files.CheckPending(t.Context(), spoken, "Lectures", resume) {
				t.Fatal("the offline model was ready")
			}
			synctest.Wait()
			d.err = nil
			if _, err := files.Wait(t.Context(), ids[0]); err != nil {
				t.Fatal(err)
			}
			synctest.Wait()
			if len(resumed) != 0 {
				t.Errorf("the first file %s resumed the vault", ids[0])
			}
			if _, err := files.Wait(t.Context(), ids[1]); err != nil {
				t.Fatal(err)
			}
			synctest.Wait()
			if len(resumed) != 1 || <-resumed != "Lectures" {
				t.Errorf("the second file %s did not resume the vault once", ids[1])
			}
		}
	})
}

func TestPendingDownloadRetriesBothFilesAfterOneMinute(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		d := newDevice()
		d.err = errOffline
		files := model.NewFiles(d.FetchFile, clock.System{})
		defer files.Close()
		spoken := getLanguage(t, "ru")
		resumed := make(chan domain.VaultID, 2)
		resume := func(_ context.Context, vault domain.VaultID) { resumed <- vault }
		if files.CheckPending(t.Context(), spoken, "Lectures", resume) {
			t.Fatal("the offline model was ready")
		}
		synctest.Wait()
		d.err = nil
		<-(clock.System{}).StartTimer(time.Minute - time.Millisecond)
		synctest.Wait()
		if len(resumed) != 0 || d.countFetches(spoken.Model) != 1 {
			t.Error("the retry started before one minute")
		}
		<-(clock.System{}).StartTimer(time.Millisecond)
		synctest.Wait()
		if len(resumed) != 1 || d.countFetches(spoken.Model) != 2 || d.countFetches(language.Detector) != 2 {
			t.Errorf("resumes %d, model fetches %d, detector fetches %d", len(resumed), d.countFetches(spoken.Model), d.countFetches(language.Detector))
		}
	})
}
