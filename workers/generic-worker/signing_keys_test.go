package main

import (
	"bytes"
	"crypto/ed25519"
	"crypto/mldsa"
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/taskcluster/taskcluster/v118/workers/generic-worker/gwconfig"
)

func readBase64File(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("Could not read %v: %v", path, err)
	}
	decoded, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(data)))
	if err != nil {
		t.Fatalf("Could not base64-decode %v: %v", path, err)
	}
	return decoded
}

// checkKeypairs checks that dir contains valid ed25519 and ML-DSA-65 key
// pairs, by signing a message with each private key and verifying the
// signature with the corresponding public key file.
func checkKeypairs(t *testing.T, dir string) {
	t.Helper()
	message := []byte(`{"chainOfTrustVersion": 1}`)

	ed25519Key, err := readEd25519PrivateKeyFromFile(filepath.Join(dir, ed25519PrivateKeyFileName))
	if err != nil {
		t.Fatalf("Could not read ed25519 private key: %v", err)
	}
	ed25519Pub := ed25519.PublicKey(readBase64File(t, filepath.Join(dir, ed25519PublicKeyFileName)))
	if !ed25519.Verify(ed25519Pub, message, ed25519.Sign(ed25519Key, message)) {
		t.Fatal("ed25519 signature did not verify against ed25519.pub")
	}

	mldsa65Key, err := readMLDSA65PrivateKeyFromFile(filepath.Join(dir, mldsa65PrivateKeyFileName))
	if err != nil {
		t.Fatalf("Could not read ML-DSA-65 private key: %v", err)
	}
	mldsa65Pub, err := mldsa.NewPublicKey(mldsa.MLDSA65(), readBase64File(t, filepath.Join(dir, mldsa65PublicKeyFileName)))
	if err != nil {
		t.Fatalf("Could not parse mldsa65.pub: %v", err)
	}
	sig, err := signMLDSA65(mldsa65Key, message)
	if err != nil {
		t.Fatalf("Could not create ML-DSA-65 signature: %v", err)
	}
	if err := mldsa.Verify(mldsa65Pub, message, sig, &mldsa.Options{Context: mldsa65SignatureContext}); err != nil {
		t.Fatalf("ML-DSA-65 signature did not verify against mldsa65.pub: %v", err)
	}
	// The context string is part of the signature, so verifiers must use it.
	if err := mldsa.Verify(mldsa65Pub, message, sig, nil); err == nil {
		t.Fatal("ML-DSA-65 signature unexpectedly verified without the context string")
	}
}

func TestGenerateKeypairs(t *testing.T) {
	dir := filepath.Join(keysTestDir(t), "does", "not", "exist", "yet")
	var out bytes.Buffer
	if err := generateKeypairs(dir, &out); err != nil {
		t.Fatalf("Could not generate keypairs: %v", err)
	}
	checkKeypairs(t, dir)
	if got := strings.Count(out.String(), "Created"); got != 2 {
		t.Fatalf("Expected 2 keys to be reported as created, but got output:\n%v", out.String())
	}
}

// TestGenerateKeypairsKeepsExistingKeys tests that new-keypairs only adds
// missing keys, e.g. when an existing ed25519 key is upgraded to also have an
// ML-DSA-65 key, and that running it again changes nothing.
func TestGenerateKeypairsKeepsExistingKeys(t *testing.T) {
	dir := keysTestDir(t)
	existingPub, existingKey, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	ed25519KeyFile := filepath.Join(dir, ed25519PrivateKeyFileName)
	if err := writePrivateFile(ed25519KeyFile, []byte(base64.StdEncoding.EncodeToString(existingKey.Seed())+"\n"), false); err != nil {
		t.Fatal(err)
	}

	var out bytes.Buffer
	if err := generateKeypairs(dir, &out); err != nil {
		t.Fatalf("Could not generate keypairs: %v", err)
	}
	checkKeypairs(t, dir)
	if !strings.Contains(out.String(), "Kept existing ed25519") || !strings.Contains(out.String(), "Created ML-DSA-65") {
		t.Fatalf("Unexpected output:\n%v", out.String())
	}
	if got := readBase64File(t, filepath.Join(dir, ed25519PublicKeyFileName)); !bytes.Equal(got, existingPub) {
		t.Fatalf("ed25519.pub doesn't match the existing private key")
	}

	before := map[string][]byte{}
	for _, f := range []string{ed25519PrivateKeyFileName, mldsa65PrivateKeyFileName} {
		before[f], _ = os.ReadFile(filepath.Join(dir, f))
	}
	out.Reset()
	if err := generateKeypairs(dir, &out); err != nil {
		t.Fatalf("Could not rerun new-keypairs: %v", err)
	}
	for f, content := range before {
		after, _ := os.ReadFile(filepath.Join(dir, f))
		if !bytes.Equal(content, after) {
			t.Fatalf("%v was modified by rerunning new-keypairs", f)
		}
	}
	if strings.Contains(out.String(), "Created") {
		t.Fatalf("Expected no keys to be created on rerun, but got output:\n%v", out.String())
	}
}

// TestGenerateKeypairsRejectsInvalidKey tests that new-keypairs refuses to
// touch a directory containing an invalid private key.
func TestGenerateKeypairsRejectsInvalidKey(t *testing.T) {
	dir := keysTestDir(t)
	if err := writePrivateFile(filepath.Join(dir, mldsa65PrivateKeyFileName), []byte("not a key"), false); err != nil {
		t.Fatal(err)
	}
	err := generateKeypairs(dir, &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "ML-DSA-65 private key is invalid") {
		t.Fatalf("Expected invalid key error, but got: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, ed25519PrivateKeyFileName)); err == nil {
		t.Fatal("ed25519 key was created even though the existing ML-DSA-65 key is invalid")
	}
}

func TestReadBase64Seed(t *testing.T) {
	seed := bytes.Repeat([]byte{7}, 32)
	encoded := base64.StdEncoding.EncodeToString(seed)
	for name, tc := range map[string]struct {
		content string
		errMsg  string
	}{
		"plain":            {content: encoded},
		"trailing newline": {content: encoded + "\n"},
		"crlf and spaces":  {content: "  " + encoded + "\r\n"},
		"bad base64":       {content: "not base64!", errMsg: "could not base64-decode"},
		"wrong length":     {content: base64.StdEncoding.EncodeToString(seed[:31]), errMsg: "contains 31 bytes"},
	} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "key")
			if err := os.WriteFile(path, []byte(tc.content), 0600); err != nil {
				t.Fatal(err)
			}
			got, err := readBase64Seed(path, 32)
			if tc.errMsg != "" {
				if err == nil || !strings.Contains(err.Error(), tc.errMsg) {
					t.Fatalf("Expected error containing %q, but got: %v", tc.errMsg, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("Unexpected error: %v", err)
			}
			if !bytes.Equal(got, seed) {
				t.Fatalf("Got wrong seed: %x", got)
			}
		})
	}
}

func TestSigningKeyPaths(t *testing.T) {
	origConfig := config
	defer func() { config = origConfig }()

	for name, tc := range map[string]struct {
		ed25519Location string
		signingKeysDir  string
		expectedEd25519 string
		expectedMLDSA65 string
	}{
		"explicit ed25519 key only": {
			ed25519Location: "/keys/ed25519_key",
			expectedEd25519: "/keys/ed25519_key",
			expectedMLDSA65: "",
		},
		"signing keys dir only": {
			signingKeysDir:  "/keys",
			expectedEd25519: filepath.Join("/keys", "ed25519.key"),
			expectedMLDSA65: filepath.Join("/keys", "mldsa65.key"),
		},
		"explicit ed25519 key takes precedence over signing keys dir": {
			ed25519Location: "/other/ed25519_key",
			signingKeysDir:  "/keys",
			expectedEd25519: "/other/ed25519_key",
			expectedMLDSA65: filepath.Join("/keys", "mldsa65.key"),
		},
	} {
		t.Run(name, func(t *testing.T) {
			config = &gwconfig.Config{}
			config.Ed25519SigningKeyLocation = tc.ed25519Location
			config.SigningKeysDir = tc.signingKeysDir
			if got := ed25519SigningKeyPath(); got != tc.expectedEd25519 {
				t.Errorf("Expected ed25519 key path %q but got %q", tc.expectedEd25519, got)
			}
			if got := mldsa65SigningKeyPath(); got != tc.expectedMLDSA65 {
				t.Errorf("Expected ML-DSA-65 key path %q but got %q", tc.expectedMLDSA65, got)
			}
		})
	}
}
