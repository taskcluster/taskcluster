//go:build darwin || linux

package genericworker

import (
	"fmt"
)

func newServiceRunMethod() (runMethod, error) {
	return nil, fmt.Errorf("worker.service is only supported on Windows")
}

func serviceBinary(name string) (string, error) {
	return "", fmt.Errorf("worker.service is only supported on Windows")
}
