package operationresult_test

import (
	"os"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport/indexfile"
)

func TestMain(m *testing.M) {
	os.Exit(indexfile.RunTests(m))
}
