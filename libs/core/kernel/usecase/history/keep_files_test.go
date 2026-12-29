package history_test

import (
	"context"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/shared/note/domain"

	historydomain "github.com/jiva-studio/numen/libs/core/kernel/domain/history"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/window"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
	historyusecase "github.com/jiva-studio/numen/libs/core/kernel/usecase/history"
)

type oneVault struct{}

func (oneVault) List() ([]domain.Vault, error) { return []domain.Vault{{ID: "garden"}}, nil }

type passes chan string

func (p passes) Execute(context.Context, domain.Vault, bool) error {
	p <- "write"
	return nil
}

func (p passes) Trim(context.Context, domain.Vault) error {
	p <- "trim"
	return nil
}

type reads passes

func (r reads) Execute(context.Context, domain.Vault, window.ErrorHandler) error {
	r <- "read"
	return nil
}

func TestWakeReadsWithoutWriting(t *testing.T) {
	ran := make(passes, 16)
	clock := testsupport.NewClock()
	keep := historyusecase.NewKeepFiles(oneVault{}, ran, reads(ran), ran, clock)
	ctx, stop := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() {
		defer close(done)
		keep.Execute(ctx, func(err error) { t.Error(err) })
	}()
	defer func() {
		stop()
		<-done
	}()
	expect := func(want ...string) {
		t.Helper()
		for _, step := range want {
			if got := <-ran; got != step {
				t.Fatalf("ran %s, want %s", got, step)
			}
		}
	}
	expect("write", "read", "trim")

	keep.Wake("garden", historydomain.DataID)
	expect("read", "trim")

	clock.Advance(5 * time.Minute)
	expect("write", "read", "trim")
}
