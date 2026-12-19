//go:build windows

package main

import (
	"net"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLookupPIDFromTcpTableSelf(t *testing.T) {
	// Create a TCP connection pair and verify lookupPIDFromTcpTable returns
	// the current process's PID for the client side of the connection.
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	require.NoError(t, err)
	defer ln.Close()

	done := make(chan net.Conn, 1)
	go func() {
		conn, _ := ln.Accept()
		done <- conn
	}()

	client, err := net.Dial("tcp4", ln.Addr().String())
	require.NoError(t, err)
	defer client.Close()

	server := <-done
	defer server.Close()

	clientAddr := server.RemoteAddr().(*net.TCPAddr)
	pid, err := lookupPIDFromTcpTable(clientAddr)
	require.NoError(t, err)
	assert.Equal(t, uint32(os.Getpid()), pid)
}

func TestLookupPIDFromTcpTableRejectsIPv6(t *testing.T) {
	_, err := lookupPIDFromTcpTable(&net.TCPAddr{IP: net.ParseIP("::1"), Port: 12345})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "IPv6 not yet supported")
}

func TestWindowsVerifierSelfConnection(t *testing.T) {
	verifier, err := newPlatformVerifier(currentUsername(t))
	require.NoError(t, err)

	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	require.NoError(t, err)
	defer ln.Close()

	done := make(chan net.Conn, 1)
	go func() {
		conn, _ := ln.Accept()
		done <- conn
	}()

	client, err := net.Dial("tcp4", ln.Addr().String())
	require.NoError(t, err)
	defer client.Close()

	server := <-done
	defer server.Close()

	worker, err := verifier.Verify(server)
	require.NoError(t, err)
	assert.False(t, worker)
}

func TestWindowsVerifierCurrentUserSID(t *testing.T) {
	verifier, err := newPlatformVerifier(currentUsername(t))
	require.NoError(t, err)
	windowsV, ok := verifier.(*windowsVerifier)
	require.True(t, ok)
	require.NotNil(t, windowsV.allowedSID)

	sid, err := getProcessUserSID(uint32(os.Getpid()))
	require.NoError(t, err)
	assert.True(t, windowsV.allowedSID.Equals(sid))
}

func TestWindowsVerifierRejectsNonTCPConnection(t *testing.T) {
	verifier := &windowsVerifier{username: "someone"}
	conn := &fakeRemoteAddrConn{remote: &net.UnixAddr{Name: "not-tcp", Net: "unix"}}
	_, err := verifier.Verify(conn)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "connection is not TCP")
}

func TestNewPlatformVerifierBadUsername(t *testing.T) {
	_, err := newPlatformVerifier("nonexistent-user-abc123xyz")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "failed to look up user")
}
