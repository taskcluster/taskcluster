package main

import (
	"bytes"
	"crypto/ed25519"
	"crypto/mldsa"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
)

// Chain of Trust signing keys are stored as base64-encoded 32 byte seeds, one
// file per algorithm. The `new-keypairs` target writes them into a directory
// using the file names below, and the worker reads them from config setting
// signingKeysDir.
const (
	ed25519PrivateKeyFileName = "ed25519.key"
	ed25519PublicKeyFileName  = "ed25519.pub"
	mldsa65PrivateKeyFileName = "mldsa65.key"
	mldsa65PublicKeyFileName  = "mldsa65.pub"

	// mldsa65SignatureContext is the FIPS 204 context string used when
	// creating and verifying ML-DSA-65 Chain of Trust signatures. It
	// prevents the signatures being valid in any other protocol.
	mldsa65SignatureContext = "taskcluster-chain-of-trust-v1"
)

func generateEd25519Keypair(privateKeyFile string) error {
	privateKeyFile, err := filepath.Abs(privateKeyFile)
	if err != nil {
		return err
	}
	if err := checkKeyDir(filepath.Dir(privateKeyFile)); err != nil {
		return err
	}
	publicKey, privateKey, err := ed25519.GenerateKey(nil)
	if err != nil {
		return err
	}
	// This target has always replaced an existing key.
	if err := writePrivateFile(privateKeyFile, []byte(base64.StdEncoding.EncodeToString(privateKey.Seed())), true); err != nil {
		return err
	}
	if err := checkPrivateKey(privateKeyFile); err != nil {
		return err
	}
	_, _ = io.WriteString(os.Stdout, base64.StdEncoding.EncodeToString(publicKey))
	return nil
}

// readBase64Seed reads a base64-encoded seed of the given size from path.
// Surrounding whitespace (such as a trailing newline added by a provisioning
// script) is ignored.
func readBase64Seed(path string, size int) ([]byte, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	seed, err := base64.StdEncoding.DecodeString(string(bytes.TrimSpace(data)))
	if err != nil {
		return nil, fmt.Errorf("could not base64-decode %v: %w", path, err)
	}
	if len(seed) != size {
		return nil, fmt.Errorf("%v should contain a base64-encoded %v byte seed, but it contains %v bytes", path, size, len(seed))
	}
	return seed, nil
}

func readEd25519PrivateKeyFromFile(path string) (ed25519.PrivateKey, error) {
	seed, err := readBase64Seed(path, ed25519.SeedSize)
	if err != nil {
		return nil, err
	}
	return ed25519.NewKeyFromSeed(seed), nil
}

func readMLDSA65PrivateKeyFromFile(path string) (*mldsa.PrivateKey, error) {
	seed, err := readBase64Seed(path, mldsa.PrivateKeySize)
	if err != nil {
		return nil, err
	}
	return mldsa.NewPrivateKey(mldsa.MLDSA65(), seed)
}

// signMLDSA65 signs message with key, using the Chain of Trust context string.
func signMLDSA65(key *mldsa.PrivateKey, message []byte) ([]byte, error) {
	return key.Sign(rand.Reader, message, &mldsa.Options{Context: mldsa65SignatureContext})
}

// keypair describes how to create, load and encode one kind of signing key
// written by the `new-keypairs` target.
type keypair struct {
	name           string
	privateKeyFile string
	publicKeyFile  string
	seedSize       int
	// publicKey returns the raw public key bytes for the given seed.
	publicKey func(seed []byte) ([]byte, error)
}

var keypairs = []keypair{
	{
		name:           "ed25519",
		privateKeyFile: ed25519PrivateKeyFileName,
		publicKeyFile:  ed25519PublicKeyFileName,
		seedSize:       ed25519.SeedSize,
		publicKey: func(seed []byte) ([]byte, error) {
			return ed25519.NewKeyFromSeed(seed).Public().(ed25519.PublicKey), nil
		},
	},
	{
		name:           "ML-DSA-65",
		privateKeyFile: mldsa65PrivateKeyFileName,
		publicKeyFile:  mldsa65PublicKeyFileName,
		seedSize:       mldsa.PrivateKeySize,
		publicKey: func(seed []byte) ([]byte, error) {
			key, err := mldsa.NewPrivateKey(mldsa.MLDSA65(), seed)
			if err != nil {
				return nil, err
			}
			return key.PublicKey().Bytes(), nil
		},
	},
}

// generateKeypairs creates every supported Chain of Trust signing key in dir
// that doesn't already exist there. Existing private keys are never
// overwritten, so it is safe to run again, e.g. after upgrading the worker,
// to add keys for newly supported algorithms. Public key files are always
// rewritten from the private keys. A summary is written to out.
func generateKeypairs(dir string, out io.Writer) error {
	dir, err := filepath.Abs(dir)
	if err != nil {
		return err
	}
	if err := mkdirPrivate(dir); err != nil {
		return err
	}
	if err := checkKeyDir(dir); err != nil {
		return err
	}
	// Check all existing keys before creating any, so that an invalid key
	// doesn't leave the directory half populated.
	seeds := make([][]byte, len(keypairs))
	for i, kp := range keypairs {
		path := filepath.Join(dir, kp.privateKeyFile)
		if err := checkPrivateKey(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		seed, err := readBase64Seed(path, kp.seedSize)
		switch {
		case errors.Is(err, fs.ErrNotExist):
		case err != nil:
			return fmt.Errorf("existing %v private key is invalid: %w", kp.name, err)
		default:
			seeds[i] = seed
		}
	}
	for i, kp := range keypairs {
		privateKeyPath := filepath.Join(dir, kp.privateKeyFile)
		publicKeyPath := filepath.Join(dir, kp.publicKeyFile)
		action := "Kept existing"
		seed := seeds[i]
		if seed == nil {
			action = "Created"
			seed = make([]byte, kp.seedSize)
			_, _ = rand.Read(seed)
			if err := writePrivateFile(privateKeyPath, []byte(base64.StdEncoding.EncodeToString(seed)), false); err != nil {
				return err
			}
		}
		if err := checkPrivateKey(privateKeyPath); err != nil {
			return err
		}
		publicKey, err := kp.publicKey(seed)
		if err != nil {
			return err
		}
		if err := os.WriteFile(publicKeyPath, []byte(base64.StdEncoding.EncodeToString(publicKey)+"\n"), 0644); err != nil {
			return err
		}
		_, _ = fmt.Fprintf(out, "%v %v private key %v (public key: %v)\n", action, kp.name, privateKeyPath, publicKeyPath)
	}
	return nil
}

// ed25519SigningKeyPath returns the location of the ed25519 Chain of Trust
// signing key: config setting ed25519SigningKeyLocation if set, otherwise
// ed25519.key in config setting signingKeysDir.
func ed25519SigningKeyPath() string {
	if config.Ed25519SigningKeyLocation != "" {
		return config.Ed25519SigningKeyLocation
	}
	return filepath.Join(config.SigningKeysDir, ed25519PrivateKeyFileName)
}

// mldsa65SigningKeyPath returns the location of the optional ML-DSA-65 Chain
// of Trust signing key, or "" if config setting signingKeysDir isn't set.
func mldsa65SigningKeyPath() string {
	if config.SigningKeysDir == "" {
		return ""
	}
	return filepath.Join(config.SigningKeysDir, mldsa65PrivateKeyFileName)
}
