//go:build multiuser

package process

import (
	"testing"

	"github.com/stretchr/testify/require"
	"golang.org/x/sys/unix"
)

func TestParseFDs(t *testing.T) {
	for _, tc := range []struct {
		name string
		oob  []byte
		want []int
	}{
		{"no control data", nil, []int{}},
		{"empty rights", unix.UnixRights(), []int{}},
		{"three", unix.UnixRights(4, 5, 6), []int{4, 5, 6}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fds, err := ParseFDs(tc.oob)
			require.NoError(t, err)
			require.Equal(t, tc.want, fds)
		})
	}
	_, err := ParseFDs([]byte{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13})
	require.Error(t, err)
}

func TestValidateCommandRequest(t *testing.T) {
	args := []string{"true"}
	require.NoError(t, (&CommandRequest{Args: args}).Validate(0))
	require.NoError(t, (&CommandRequest{Args: args, Stdout: true, Stderr: true}).Validate(2))
	require.Error(t, (&CommandRequest{}).Validate(0))
	require.Error(t, (&CommandRequest{Args: args, Stdin: true}).Validate(0))
	require.Error(t, (&CommandRequest{Args: args, Stdout: true}).Validate(2))
}
