package genericworker

import (
	"os"
	"testing"

	"github.com/taskcluster/taskcluster/v118/tools/worker-runner/trust/trusttest"
)

func TestMain(m *testing.M) {
	trusttest.Setup()
	os.Exit(m.Run())
}
