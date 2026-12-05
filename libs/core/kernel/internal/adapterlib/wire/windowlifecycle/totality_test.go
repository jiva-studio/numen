package windowlifecycle

import (
	"testing"

	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/work"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
)

func TestEveryUnitIsSavedFromOne(t *testing.T) {
	testsupport.CheckProduced(t, map[v1.Unit]work.Unit{
		v1.Unit_UNIT_THINGS:  work.Things,
		v1.Unit_UNIT_BYTES:   work.Bytes,
		v1.Unit_UNIT_SECONDS: work.Seconds,
	}, convertUnit)
}

func TestConvertKindMapsEveryTaskKind(t *testing.T) {
	testsupport.CheckProduced(t, map[v1.TaskKind]work.Kind{
		v1.TaskKind_TASK_KIND_UNSPECIFIED: work.KindWork,
		v1.TaskKind_TASK_KIND_NOTICE:      work.KindNotice,
	}, convertKind)
}

// A page that reported nothing is unanswered, and the round waits its bound for
// unanswered pages. Every answer the schema defines counts as an answer.
func TestEveryFlushResultIsAnAnswer(t *testing.T) {
	testsupport.CheckHandled(t, func(response v1.FlushResult) bool { return parseFlushResult(response) != flushUnanswered })
}
