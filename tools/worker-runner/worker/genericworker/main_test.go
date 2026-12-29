package genericworker

import (
	"os"
	"testing"

	"github.com/taskcluster/taskcluster/v120/tools/worker-runner/trust/trusttest"
)

func TestMain(m *testing.M) {
	trusttest.Setup()
	os.Exit(m.Run())
}
