//go:build darwin || linux

package genericworker

import (
	"fmt"
)

func newServiceRunMethod() (runMethod, error) {
	return nil, fmt.Errorf("worker.service is only supported on Windows")
}

func servicePrograms(name string) ([]string, error) {
	return nil, fmt.Errorf("worker.service is only supported on Windows")
}
