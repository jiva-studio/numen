package index

import (
	"os"
	"testing"
)

func TestMain(m *testing.M) {
	os.Exit(newMigratedTemplate().RunTests(m))
}
