//go:build !android || cgo

package service

import (
	"testing"

	"github.com/jiva-studio/numen/plugins/engines-embeddings/backend/domain/model"
)

func TestADeviceWithABatchLimitEmbedsNoMoreTextsInAPass(t *testing.T) {
	t.Parallel()
	for _, one := range []struct{ asked, limit, want int }{{8, 0, 8}, {8, 1, 1}, {1, 4, 1}} {
		if got := limitBatch(model.LocalModel{BatchTexts: one.asked}, one.limit).BatchTexts; got != one.want {
			t.Errorf("%d texts under the limit %d: %d in a pass, want %d", one.asked, one.limit, got, one.want)
		}
	}
}
