//go:build windows

package main

import (
	"net"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/sys/windows"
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

func TestWindowsVerifierAuthorizeSIDDecision(t *testing.T) {
	allowedUserSID, err := windows.StringToSid("S-1-5-21-1111111111-2222222222-3333333333-1001")
	require.NoError(t, err)
	foreignUserSID, err := windows.StringToSid("S-1-5-21-1111111111-2222222222-3333333333-1002")
	require.NoError(t, err)
	systemSID, err := windows.StringToSid("S-1-5-18")
	require.NoError(t, err)

	t.Run("foreign user rejected", func(t *testing.T) {
		verifier := &windowsVerifier{allowedSID: allowedUserSID, username: "allowed-user"}
		worker, authorizeErr := verifier.authorize(foreignUserSID, "127.0.0.1:12345")
		assert.False(t, worker)
		require.Error(t, authorizeErr)
		unauthorized, ok := authorizeErr.(*ErrUnauthorizedConnection)
		require.True(t, ok, "expected *ErrUnauthorizedConnection, got %T", authorizeErr)
		assert.Equal(t, "allowed-user", unauthorized.ExpectedUser)
		assert.Equal(t, foreignUserSID.String(), unauthorized.ActualUID)
		assert.Equal(t, "127.0.0.1:12345", unauthorized.RemoteAddr)
	})

	t.Run("allowed user itself admitted", func(t *testing.T) {
		verifier := &windowsVerifier{allowedSID: allowedUserSID, username: "allowed-user"}
		worker, authorizeErr := verifier.authorize(allowedUserSID, "127.0.0.1:12345")
		require.NoError(t, authorizeErr)
		assert.False(t, worker)
	})

	t.Run("SYSTEM admitted as worker", func(t *testing.T) {
		verifier := &windowsVerifier{allowedSID: allowedUserSID, username: "allowed-user"}
		worker, authorizeErr := verifier.authorize(systemSID, "127.0.0.1:12345")
		require.NoError(t, authorizeErr)
		assert.True(t, worker)
	})

	t.Run("allowed user SYSTEM keeps allowed-check result", func(t *testing.T) {
		verifier := &windowsVerifier{allowedSID: systemSID, username: "SYSTEM"}
		worker, authorizeErr := verifier.authorize(systemSID, "127.0.0.1:12345")
		require.NoError(t, authorizeErr)
		assert.False(t, worker)
	})
}

func TestWindowsVerifierVerifyForeignAllowedUserEndToEnd(t *testing.T) {
	currentSID, err := getProcessUserSID(uint32(os.Getpid()))
	require.NoError(t, err)
	systemSID, err := windows.StringToSid("S-1-5-18")
	require.NoError(t, err)

	// Pick a valid SID that is not the current process user, so this test is
	// meaningful whether CI runs as a regular user, a service account or SYSTEM.
	candidateSIDs := []string{
		"S-1-5-19",
		"S-1-5-20",
		"S-1-5-32-544",
		"S-1-5-21-1111111111-2222222222-3333333333-1001",
	}
	var allowedSID *windows.SID
	for _, candidate := range candidateSIDs {
		sid, sidErr := windows.StringToSid(candidate)
		require.NoError(t, sidErr)
		if !sid.Equals(currentSID) {
			allowedSID = sid
			break
		}
	}
	require.NotNil(t, allowedSID, "could not find a SID different from the current user")

	verifier := &windowsVerifier{allowedSID: allowedSID, username: "some-other-user"}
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

	worker, verifyErr := verifier.Verify(server)
	if currentSID.Equals(systemSID) {
		// SYSTEM is always admitted as the worker, regardless of allowed user.
		require.NoError(t, verifyErr)
		assert.True(t, worker)
		return
	}

	// On any non-SYSTEM account, a connection owned by the current user does
	// not match the allowed user and is rejected.
	require.Error(t, verifyErr)
	assert.False(t, worker)
	unauthorized, ok := verifyErr.(*ErrUnauthorizedConnection)
	require.True(t, ok, "expected *ErrUnauthorizedConnection, got %T", verifyErr)
	assert.Equal(t, "some-other-user", unauthorized.ExpectedUser)
	assert.Equal(t, currentSID.String(), unauthorized.ActualUID)
}
