//go:build insecure

package main

// The insecure engine runs tasks as the worker's own user, so there is nobody
// to protect the keys from.

func checkKeyDir(string) error { return nil }

func checkPrivateKey(string) error { return nil }
