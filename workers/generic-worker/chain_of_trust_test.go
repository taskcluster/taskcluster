//go:build multiuser

package main

import (
	"bytes"
	"crypto/ed25519"
	"crypto/mldsa"
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/mcuadros/go-defaults"
	tcclient "github.com/taskcluster/taskcluster/v118/clients/client-go"
	"github.com/taskcluster/taskcluster/v118/workers/generic-worker/fileutil"
	"github.com/taskcluster/taskcluster/v118/workers/generic-worker/safefs"
)

func TestExitCodeMissingChainOfTrustKey(t *testing.T) {
	setup(t)
	config.Ed25519SigningKeyLocation = filepath.Join(trustedKeysDir(t), "missing")
	exitCode := RunWorker()
	if exitCode != MISSING_ED25519_PRIVATE_KEY {
		t.Fatalf("Was expecting exit code %v but got exit code %v", MISSING_ED25519_PRIVATE_KEY, exitCode)
	}
}

func TestExitCodeMissingChainOfTrustKeyInSigningKeysDir(t *testing.T) {
	setup(t)
	config.Ed25519SigningKeyLocation = ""
	config.SigningKeysDir = trustedKeysDir(t)
	exitCode := RunWorker()
	if exitCode != MISSING_ED25519_PRIVATE_KEY {
		t.Fatalf("Was expecting exit code %v but got exit code %v", MISSING_ED25519_PRIVATE_KEY, exitCode)
	}
}

func TestExitCodeInvalidMLDSA65Key(t *testing.T) {
	setup(t)
	config.SigningKeysDir = trustedKeysDir(t)
	if err := writePrivateFile(filepath.Join(config.SigningKeysDir, "mldsa65.key"), []byte("not a valid key"), false); err != nil {
		t.Fatal(err)
	}
	exitCode := RunWorker()
	if exitCode != INVALID_MLDSA65_PRIVATE_KEY {
		t.Fatalf("Was expecting exit code %v but got exit code %v", INVALID_MLDSA65_PRIVATE_KEY, exitCode)
	}
}

// TestExitCodeReadableChainOfTrustKey tests that the worker refuses to start,
// rather than fixing the permissions, if others can read the key.
func TestExitCodeReadableChainOfTrustKey(t *testing.T) {
	setup(t)
	makeReadableByOthers(t, config.Ed25519SigningKeyLocation)
	if exitCode := RunWorker(); exitCode != INSECURE_PRIVATE_KEY {
		t.Fatalf("Was expecting exit code %v but got exit code %v", INSECURE_PRIVATE_KEY, exitCode)
	}
}

// TestExitCodeChainOfTrustKeyInWritableDir tests that the worker refuses to
// use a key that others could have replaced.
func TestExitCodeChainOfTrustKeyInWritableDir(t *testing.T) {
	setup(t)
	config.Ed25519SigningKeyLocation = copyTestKey(t, config.Ed25519SigningKeyLocation, worldWritableTempDir(t, "cot-key"))
	if exitCode := RunWorker(); exitCode != INSECURE_PRIVATE_KEY {
		t.Fatalf("Was expecting exit code %v but got exit code %v", INSECURE_PRIVATE_KEY, exitCode)
	}
}

// TestExitCodePlantableMLDSA65Key tests that a missing ML-DSA-65 key is only
// accepted if nobody else could create it.
func TestExitCodePlantableMLDSA65Key(t *testing.T) {
	setup(t)
	config.SigningKeysDir = worldWritableTempDir(t, "cot-keys")
	if exitCode := RunWorker(); exitCode != INSECURE_PRIVATE_KEY {
		t.Fatalf("Was expecting exit code %v but got exit code %v", INSECURE_PRIVATE_KEY, exitCode)
	}
}

// TestExitCodeSigningKeysDirNotADirectory tests that a misconfigured
// signingKeysDir is reported as invalid, not as insecure.
func TestExitCodeSigningKeysDirNotADirectory(t *testing.T) {
	setup(t)
	notADir := filepath.Join(trustedKeysDir(t), "file")
	if err := writePrivateFile(notADir, []byte("x"), false); err != nil {
		t.Fatal(err)
	}
	config.SigningKeysDir = notADir
	if exitCode := RunWorker(); exitCode != INVALID_MLDSA65_PRIVATE_KEY {
		t.Fatalf("Was expecting exit code %v but got exit code %v", INVALID_MLDSA65_PRIVATE_KEY, exitCode)
	}
}

// TestNewKeypairsRefusesInsecureExistingKey tests that new-keypairs checks
// existing keys before adding any, so it doesn't leave a half populated
// directory next to a key the worker would refuse.
func TestNewKeypairsRefusesInsecureExistingKey(t *testing.T) {
	dir := trustedKeysDir(t)
	existing := filepath.Join(dir, mldsa65PrivateKeyFileName)
	if err := os.WriteFile(existing, []byte(base64.StdEncoding.EncodeToString(make([]byte, 32))), 0644); err != nil {
		t.Fatal(err)
	}
	makeReadableByOthers(t, existing)
	if err := generateKeypairs(dir, &bytes.Buffer{}); err == nil {
		t.Fatal("new-keypairs accepted an existing key that others can read")
	}
	if _, err := os.Stat(filepath.Join(dir, ed25519PrivateKeyFileName)); err == nil {
		t.Fatal("new-keypairs created an ed25519 key next to an insecure ML-DSA-65 key")
	}
}

// TestNewEd25519KeypairReplacesKeyPrivately tests that new-ed25519-keypair
// replaces an existing key with a new file that only privileged users can
// read, rather than keeping the old file's permissions.
func TestNewEd25519KeypairReplacesKeyPrivately(t *testing.T) {
	key := filepath.Join(trustedKeysDir(t), "ed25519_private_key")
	if err := os.WriteFile(key, []byte("old"), 0644); err != nil {
		t.Fatal(err)
	}
	makeReadableByOthers(t, key)
	if err := generateEd25519Keypair(key); err != nil {
		t.Fatalf("Could not generate key: %v", err)
	}
	if err := safefs.CheckPrivateFile(key); err != nil {
		t.Fatalf("Generated key isn't private: %v", err)
	}
	if _, err := readEd25519PrivateKeyFromFile(key); err != nil {
		t.Fatalf("Generated key is invalid: %v", err)
	}
}

// TestNewKeypairsRefusesWritableDir tests that the key generators don't write
// keys where others could replace them.
func TestNewKeypairsRefusesWritableDir(t *testing.T) {
	dir := worldWritableTempDir(t, "cot-keys")
	if err := generateKeypairs(dir, &bytes.Buffer{}); err == nil {
		t.Fatal("new-keypairs wrote keys to a world writable directory")
	}
	if err := generateEd25519Keypair(filepath.Join(dir, "ed25519_private_key")); err == nil {
		t.Fatal("new-ed25519-keypair wrote a key to a world writable directory")
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("Expected no files in %v, but found %v", dir, entries)
	}
}

// TestChainOfTrustDisabledNeedsNoKey tests that a worker with Chain of Trust
// disabled neither needs nor checks signing keys.
func TestChainOfTrustDisabledNeedsNoKey(t *testing.T) {
	setup(t)
	testKey := config.Ed25519SigningKeyLocation
	for name, keys := range map[string]struct{ location, dir string }{
		"no key configured":         {"", ""},
		"missing key":               {filepath.Join(t.TempDir(), "missing"), ""},
		"key in writable dir":       {copyTestKey(t, testKey, worldWritableTempDir(t, "cot-key")), ""},
		"writable signing keys dir": {"", worldWritableTempDir(t, "cot-keys")},
	} {
		config.EnableChainOfTrust = false
		config.Ed25519SigningKeyLocation = keys.location
		config.SigningKeysDir = keys.dir
		if err := config.Validate(); err != nil {
			t.Errorf("%v: expected valid config with Chain of Trust disabled, got: %v", name, err)
		}
		if err := initialiseEnabledFeatures([]Feature{&ChainOfTrustFeature{}}); err != nil {
			t.Errorf("%v: expected no error with Chain of Trust disabled, got: %v", name, err)
		}
	}
}

// TestChainOfTrustUpload tests Chain of Trust artifacts signed with both
// ed25519 and ML-DSA-65.
func TestChainOfTrustUpload(t *testing.T) {
	testChainOfTrustUpload(t, filepath.Join(testdataDir, "signing-keys"))
}

// TestChainOfTrustUploadEd25519Only tests Chain of Trust artifacts signed
// only with ed25519, when no ML-DSA-65 key is configured.
func TestChainOfTrustUploadEd25519Only(t *testing.T) {
	testChainOfTrustUpload(t, "")
}

func testChainOfTrustUpload(t *testing.T, signingKeysDir string) {
	t.Helper()
	if os.Getenv("GW_IN_DOCKER") == "1" {
		t.Skip("Skipping in Docker: CoT key permission isolation requires a non-root environment")
	}

	setup(t)
	config.SigningKeysDir = ""
	if signingKeysDir != "" {
		config.SigningKeysDir = trustedKeysDir(t)
		entries, err := os.ReadDir(signingKeysDir)
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range entries {
			copyTestKey(t, filepath.Join(signingKeysDir, e.Name()), config.SigningKeysDir)
		}
	}

	expires := tcclient.Time(time.Now().Add(time.Minute * 30))

	command := helloGoodbye()
	command = append(command, copyTestdataFile("SampleArtifacts/_/X.txt")...)
	command = append(command, copyTestdataFile("SampleArtifacts/b/c/d.jpg")...)

	payload := GenericWorkerPayload{
		Command:    command,
		MaxRunTime: 30,
		Artifacts: []Artifact{
			{
				Path:    "SampleArtifacts/_/X.txt",
				Expires: expires,
				Type:    "file",
				Name:    "public/build/X.txt",
			},
			{
				Path:    "SampleArtifacts/b/c/d.jpg",
				Expires: expires,
				Type:    "file",
			},
		},
		Features: FeatureFlags{
			ChainOfTrust: true,
		},
	}
	defaults.SetDefaults(&payload)
	td := testTask(t)

	taskID := submitAndAssert(t, td, payload, "completed", "completed")

	// some required substrings - not all, just a selection
	expectedArtifacts := ExpectedArtifacts{
		"public/logs/live_backing.log": {
			Extracts: []string{
				"hello world!",
				"goodbye world!",
			},
			ContentType:     "text/plain; charset=utf-8",
			ContentEncoding: "gzip",
			Expires:         td.Expires,
		},
		"public/logs/live.log": {
			Extracts: []string{
				"hello world!",
				"goodbye world!",
				"=== Task Finished ===",
				"Exit Code: 0",
			},
			ContentType:     "text/plain; charset=utf-8",
			ContentEncoding: "gzip",
			Expires:         td.Expires,
		},
		"public/logs/certified.log": {
			Extracts: []string{
				"hello world!",
				"goodbye world!",
				"=== Task Finished ===",
				"Exit Code: 0",
			},
			ContentType:     "text/plain; charset=utf-8",
			ContentEncoding: "gzip",
			Expires:         td.Expires,
		},
		"public/chain-of-trust.json": {
			// e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855  ./%%%/v/X
			// 8308d593eb56527137532595a60255a3fcfbe4b6b068e29b22d99742bad80f6f  ./_/X.txt
			// a0ed21ab50992121f08da55365da0336062205fd6e7953dbff781a7de0d625b7  ./b/c/d.jpg
			Extracts: []string{
				"8308d593eb56527137532595a60255a3fcfbe4b6b068e29b22d99742bad80f6f",
			},
			ContentType:     "text/plain; charset=utf-8",
			ContentEncoding: "gzip",
			Expires:         td.Expires,
		},
		"public/chain-of-trust.json.sig": {
			ContentType:     "application/octet-stream",
			ContentEncoding: "gzip",
			Expires:         td.Expires,
		},
		"public/build/X.txt": {
			Extracts: []string{
				"test artifact",
			},
			ContentType:     "text/plain; charset=utf-8",
			ContentEncoding: "gzip",
			Expires:         payload.Artifacts[0].Expires,
		},
		"SampleArtifacts/b/c/d.jpg": {
			Extracts:        []string{},
			ContentType:     "image/jpeg",
			ContentEncoding: "identity", // jpg files are blacklisted against gzip compression
			Expires:         payload.Artifacts[0].Expires,
		},
	}

	if signingKeysDir != "" {
		expectedArtifacts["public/chain-of-trust.json.mldsa65.sig"] = ArtifactTraits{
			ContentType:     "application/octet-stream",
			ContentEncoding: "gzip",
			Expires:         td.Expires,
		}
	}

	expectedArtifacts.Validate(t, taskID, 0)

	cotUnsignedBytes := getArtifactContent(t, taskID, "public/chain-of-trust.json")
	var cotCert ChainOfTrustData
	err := json.Unmarshal(cotUnsignedBytes, &cotCert)
	if err != nil {
		t.Fatalf("Could not interpret public/chain-of-trust.json as json")
	}
	cotSignature := getArtifactContent(t, taskID, "public/chain-of-trust.json.sig")
	var ed25519Pubkey ed25519.PublicKey
	base64Ed25519Pubkey, err := os.ReadFile(filepath.Join("testdata", "ed25519_public_key"))
	if err != nil {
		t.Fatalf("Error opening ed25519 public key file")
	}
	ed25519Pubkey, err = base64.StdEncoding.DecodeString(string(base64Ed25519Pubkey))
	if err != nil {
		t.Fatalf("Error converting ed25519 public key to a valid pubkey")
	}
	ed25519Verified := ed25519.Verify(ed25519Pubkey, cotUnsignedBytes, cotSignature)
	if ed25519Verified != true {
		t.Fatalf("Could not verify public/chain-of-trust.json.sig signature against public/chain-of-trust.json")
	}

	if signingKeysDir != "" {
		mldsa65Signature := getArtifactContent(t, taskID, "public/chain-of-trust.json.mldsa65.sig")
		base64MLDSA65Pubkey, err := os.ReadFile(filepath.Join(signingKeysDir, "mldsa65.pub"))
		if err != nil {
			t.Fatalf("Error opening ML-DSA-65 public key file: %v", err)
		}
		mldsa65PubkeyBytes, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(base64MLDSA65Pubkey)))
		if err != nil {
			t.Fatalf("Error base64-decoding ML-DSA-65 public key: %v", err)
		}
		mldsa65Pubkey, err := mldsa.NewPublicKey(mldsa.MLDSA65(), mldsa65PubkeyBytes)
		if err != nil {
			t.Fatalf("Error converting ML-DSA-65 public key to a valid pubkey: %v", err)
		}
		err = mldsa.Verify(mldsa65Pubkey, cotUnsignedBytes, mldsa65Signature, &mldsa.Options{Context: "taskcluster-chain-of-trust-v1"})
		if err != nil {
			t.Fatalf("Could not verify public/chain-of-trust.json.mldsa65.sig signature against public/chain-of-trust.json: %v", err)
		}
	}

	// Read the task back from the queue for validation
	queue := serviceFactory.Queue(config.Credentials(), config.RootURL)
	tdRes, err := queue.Task(taskID)
	if err != nil {
		t.Fatalf("Cannot get task %v from the queue", taskID)
	}

	// The Payload, Tags and Extra fields are raw bytes, so differences may not
	// be valid. Since we are comparing the rest, let's skip these three fields,
	// as the rest should give us good enough coverage already.
	cotCert.Task.Payload = nil
	cotCert.Task.Tags = nil
	cotCert.Task.Extra = nil
	tdRes.Payload = nil
	tdRes.Tags = nil
	tdRes.Extra = nil
	if !reflect.DeepEqual(cotCert.Task, *tdRes) {
		t.Fatalf("Did not get back expected task definition in chain of trust certificate:\n%#v\n ** vs **\n%#v", cotCert.Task, tdRes)
	}
	if len(cotCert.Artifacts) != 3 {
		t.Fatalf("Expected 3 artifact hashes to be listed, but found %v", len(cotCert.Artifacts))
	}
	if cotCert.TaskID != taskID {
		t.Fatalf("Expected taskId to be %q but was %q", taskID, cotCert.TaskID)
	}
	if cotCert.RunID != 0 {
		t.Fatalf("Expected runId to be 0 but was %v", cotCert.RunID)
	}
	if cotCert.WorkerGroup != "test-worker-group" {
		t.Fatalf("Expected workerGroup to be \"test-worker-group\" but was %q", cotCert.WorkerGroup)
	}
	if cotCert.WorkerID != "test-worker-id" {
		t.Fatalf("Expected workerGroup to be \"test-worker-id\" but was %q", cotCert.WorkerID)
	}
	if cotCert.Environment.PublicIPAddress != "12.34.56.78" {
		t.Fatalf("Expected publicIpAddress to be 12.34.56.78 but was %v", cotCert.Environment.PublicIPAddress)
	}
	if cotCert.Environment.PrivateIPAddress != "87.65.43.21" {
		t.Fatalf("Expected privateIpAddress to be 87.65.43.21 but was %v", cotCert.Environment.PrivateIPAddress)
	}
	if cotCert.Environment.InstanceID != "test-instance-id" {
		t.Fatalf("Expected instanceId to be \"test-instance-id\" but was %v", cotCert.Environment.InstanceID)
	}
	if cotCert.Environment.InstanceType != "p3.enormous" {
		t.Fatalf("Expected instanceType to be \"p3.enormous\" but was %v", cotCert.Environment.InstanceType)
	}
	if cotCert.Environment.Region != "test-worker-group" {
		t.Fatalf("Expected region to be \"test-worker-group\" but was %v", cotCert.Environment.Region)
	}

	// Check artifact list in CoT includes the names (not paths) of all
	// expected artifacts...

	// blacklist is for artifacts that by design should not be included in
	// chain of trust artifact list
	blacklist := map[string]bool{
		"public/logs/live.log":                   true,
		"public/logs/live_backing.log":           true,
		"public/chain-of-trust.json":             true,
		"public/chain-of-trust.json.sig":         true,
		"public/chain-of-trust.json.mldsa65.sig": true,
	}
	for artifactName := range expectedArtifacts {
		if _, inBlacklist := blacklist[artifactName]; !inBlacklist {
			if _, inCotManifest := cotCert.Artifacts[artifactName]; !inCotManifest {
				t.Fatalf("Artifact not listed in chain of trust manifest: %v", artifactName)
			}
		}
	}
}

func TestChainOfTrustUploadAsCurrentUser(t *testing.T) {

	setup(t)

	expires := tcclient.Time(time.Now().Add(time.Minute * 30))

	command := helloGoodbye()
	command = append(command, copyTestdataFile("SampleArtifacts/_/X.txt")...)
	command = append(command, copyTestdataFile("SampleArtifacts/b/c/d.jpg")...)

	payload := GenericWorkerPayload{
		Command:    command,
		MaxRunTime: 30,
		Artifacts: []Artifact{
			{
				Path:    "SampleArtifacts/_/X.txt",
				Expires: expires,
				Type:    "file",
				Name:    "public/build/X.txt",
			},
			{
				Path:    "SampleArtifacts/b/c/d.jpg",
				Expires: expires,
				Type:    "file",
			},
		},
		Features: FeatureFlags{
			ChainOfTrust:         true,
			RunTaskAsCurrentUser: true,
		},
		OnExitStatus: ExitCodeHandling{
			// This tests that OnExitStatus does not
			// break when no task commands run, since
			// task is resolved exception/malformed-payload
			PurgeCaches: []int64{1234567},
		},
	}
	defaults.SetDefaults(&payload)
	td := testTask(t)
	td.Scopes = append(td.Scopes,
		"generic-worker:run-task-as-current-user:"+td.ProvisionerID+"/"+td.WorkerType,
	)

	// Chain of trust is not allowed when running as current user
	// since signing key cannot be secured
	expectChainOfTrustKeyNotSecureMessage(t, td, payload)
}

func TestProtectedArtifactsReplaced(t *testing.T) {
	if os.Getenv("GW_IN_DOCKER") == "1" {
		t.Skip("Skipping in Docker: CoT key permission isolation requires a non-root environment")
	}

	setup(t)

	expires := tcclient.Time(time.Now().Add(time.Minute * 30))

	command := helloGoodbye()
	command = append(command, copyTestdataFileTo("SampleArtifacts/_/X.txt", "public/logs/live.log")...)
	command = append(command, copyTestdataFileTo("SampleArtifacts/_/X.txt", "public/logs/live_backing.log")...)
	command = append(command, copyTestdataFileTo("SampleArtifacts/_/X.txt", "public/logs/certified.log")...)
	command = append(command, copyTestdataFileTo("SampleArtifacts/_/X.txt", "public/chain-of-trust.json")...)
	command = append(command, copyTestdataFileTo("SampleArtifacts/_/X.txt", "public/chain-of-trust.json.sig")...)
	command = append(command, copyTestdataFileTo("SampleArtifacts/_/X.txt", "public/X.txt")...)
	command = append(command, copyTestdataFileTo("SampleArtifacts/_/X.txt", "public/Y.txt")...)

	payload := GenericWorkerPayload{
		Command:    command,
		MaxRunTime: 30,
		Artifacts: []Artifact{
			{
				Path:    "public/logs/live.log",
				Expires: expires,
				Type:    "file",
			},
			{
				Path:    "public/logs/live_backing.log",
				Expires: expires,
				Type:    "file",
			},
			{
				Path:    "public/logs/certified.log",
				Expires: expires,
				Type:    "file",
			},
			{
				Path:    "public/chain-of-trust.json",
				Expires: expires,
				Type:    "file",
			},
			{
				Path:    "public/chain-of-trust.json.sig",
				Expires: expires,
				Type:    "file",
			},
			{
				Path:    "public/X.txt",
				Expires: expires,
				Type:    "file",
			},
			{
				Path:    "public/Y.txt",
				Expires: expires,
				Type:    "file",
			},
		},
		Features: FeatureFlags{
			ChainOfTrust: true,
		},
	}
	defaults.SetDefaults(&payload)
	td := testTask(t)

	taskID := submitAndAssert(t, td, payload, "completed", "completed")

	queue := serviceFactory.Queue(nil, config.RootURL)
	artifacts, err := queue.ListArtifacts(taskID, "0", "", "")

	if err != nil {
		t.Fatalf("Error listing artifacts: %v", err)
	}

	if l := len(artifacts.Artifacts); l != 7 {
		t.Fatalf("Was expecting 7 artifacts, but got %v", l)
	}

	// use the artifact names as keys in a map, so we can look up that each key exists
	a := map[string]bool{}
	for _, j := range artifacts.Artifacts {
		a[j.Name] = true
	}

	x := getArtifactContent(t, taskID, "public/X.txt")
	y := getArtifactContent(t, taskID, "public/Y.txt")

	if string(x) != string(y) {
		t.Fatalf("Artifacts X.txt and Y.txt should have identical content in task %v, but they do not", taskID)
	}

	for _, artifactName := range []string{
		"public/logs/live.log",
		"public/logs/live_backing.log",
		"public/logs/certified.log",
		"public/chain-of-trust.json",
		"public/chain-of-trust.json.sig",
	} {
		if !a[artifactName] {
			t.Fatalf("Artifact %v missing in task %v", artifactName, taskID)
		}
		// make sure artifact content isn't from copied file
		b := getArtifactContent(t, taskID, artifactName)
		if string(b) == string(x) {
			t.Fatalf("Protected artifact %v seems to have overridden content from X.txt in task %v", artifactName, taskID)
		}
	}
}

func TestProtectedArtifactsReplacedAsCurrentUser(t *testing.T) {

	setup(t)

	expires := tcclient.Time(time.Now().Add(time.Minute * 30))

	command := helloGoodbye()
	command = append(command, copyTestdataFileTo("SampleArtifacts/_/X.txt", "public/logs/live.log")...)
	command = append(command, copyTestdataFileTo("SampleArtifacts/_/X.txt", "public/logs/live_backing.log")...)
	command = append(command, copyTestdataFileTo("SampleArtifacts/_/X.txt", "public/logs/certified.log")...)
	command = append(command, copyTestdataFileTo("SampleArtifacts/_/X.txt", "public/chain-of-trust.json")...)
	command = append(command, copyTestdataFileTo("SampleArtifacts/_/X.txt", "public/chain-of-trust.json.sig")...)
	command = append(command, copyTestdataFileTo("SampleArtifacts/_/X.txt", "public/X.txt")...)
	command = append(command, copyTestdataFileTo("SampleArtifacts/_/X.txt", "public/Y.txt")...)

	payload := GenericWorkerPayload{
		Command:    command,
		MaxRunTime: 30,
		Artifacts: []Artifact{
			{
				Path:    "public/logs/live.log",
				Expires: expires,
				Type:    "file",
			},
			{
				Path:    "public/logs/live_backing.log",
				Expires: expires,
				Type:    "file",
			},
			{
				Path:    "public/logs/certified.log",
				Expires: expires,
				Type:    "file",
			},
			{
				Path:    "public/chain-of-trust.json",
				Expires: expires,
				Type:    "file",
			},
			{
				Path:    "public/chain-of-trust.json.sig",
				Expires: expires,
				Type:    "file",
			},
			{
				Path:    "public/X.txt",
				Expires: expires,
				Type:    "file",
			},
			{
				Path:    "public/Y.txt",
				Expires: expires,
				Type:    "file",
			},
		},
		Features: FeatureFlags{
			ChainOfTrust:         true,
			RunTaskAsCurrentUser: true,
		},
	}
	defaults.SetDefaults(&payload)
	td := testTask(t)
	td.Scopes = append(td.Scopes,
		"generic-worker:run-task-as-current-user:"+td.ProvisionerID+"/"+td.WorkerType,
	)

	// Chain of trust is not allowed when running as current user
	// since signing key cannot be secured
	expectChainOfTrustKeyNotSecureMessage(t, td, payload)
}

func TestChainOfTrustAdditionalData(t *testing.T) {
	if os.Getenv("GW_IN_DOCKER") == "1" {
		t.Skip("Skipping in Docker: CoT key permission isolation requires a non-root environment")
	}

	setup(t)

	command := helloGoodbye()
	command = append(command, copyTestdataFile(additionalDataPath)...)

	payload := GenericWorkerPayload{
		Command:    command,
		MaxRunTime: 30,
		Features: FeatureFlags{
			ChainOfTrust: true,
		},
	}
	defaults.SetDefaults(&payload)
	td := testTask(t)

	taskID := submitAndAssert(t, td, payload, "completed", "completed")

	cotUnsignedBytes := getArtifactContent(t, taskID, "public/chain-of-trust.json")
	cotCert := map[string]any{}
	err := json.Unmarshal(cotUnsignedBytes, &cotCert)
	if err != nil {
		t.Fatalf("Could not interpret public/chain-of-trust.json as json")
	}
	topLevelFoo, topLevelFooExists := cotCert["foo"]
	if !topLevelFooExists {
		t.Fatalf("Chain of trust cert invalid - doesn't contain property foo. Contents: %v", string(cotUnsignedBytes))
	}
	if topLevelFoo != "bar1" {
		t.Fatalf("Was expecting property foo to be \"bar1\" but it is %#v. Contents: %v", topLevelFoo, string(cotUnsignedBytes))
	}
	// check a common ancestor between chain of trust cert and merged cert, to make sure the json was merged
	taskMap, taskExists := cotCert["task"]
	if !taskExists {
		t.Fatalf("Chain of trust cert invalid - doesn't contain property task. Contents: %v", string(cotUnsignedBytes))
	}
	// check it is an object rather than a string or int etc
	task, taskIsMapStringInterface := taskMap.(map[string]any)
	if !taskIsMapStringInterface {
		t.Fatalf("Expected taskMap to be of type map[string]any, but got %T", taskMap)
	}
	// now check it contains a property from the standard chain of trust cert
	provisionerID, provisionerIDExists := task["provisionerId"]
	if !provisionerIDExists {
		t.Fatalf("Chain of trust cert invalid - doesn't contain property task.provisionerId Contents: %v", string(cotUnsignedBytes))
	}
	if provisionerID != "test-provisioner" {
		t.Fatalf("Was expecting property task.provisionerId to be \"test-provisioner\" but it is %#v. Contents: %v", provisionerID, string(cotUnsignedBytes))
	}
	// now check that existing cert properties cannot be overwritten by fake values in chain-of-trust-additional-data.json
	schedulerID, schedulerIDExists := task["schedulerId"]
	if !schedulerIDExists {
		t.Fatalf("Chain of trust cert invalid - doesn't contain property task.schedulerId Contents: %v", string(cotUnsignedBytes))
	}
	if schedulerID != "test-scheduler" {
		t.Fatalf("Was expecting property task.schedulerId to be \"test-scheduler\" but it is %#v. Contents: %v", schedulerID, string(cotUnsignedBytes))
	}
	// now check it contains the property foo that should have been added via
	// the chain-of-trust-additional-data.json file specified in this test
	taskFoo, taskFooExists := task["foo"]
	if !taskFooExists {
		t.Fatalf("Chain of trust cert invalid - doesn't contain property task.foo Contents: %v", string(cotUnsignedBytes))
	}
	if taskFoo != "bar2" {
		t.Fatalf("Was expecting property task.foo to be \"bar2\" but it is %#v. Contents: %v", taskFoo, string(cotUnsignedBytes))
	}
	// now check a property in the cert that isn't in chain-of-trust-additional-data.json is also present
	if _, environmentExists := cotCert["environment"]; !environmentExists {
		t.Fatalf("Chain of trust cert invalid - doesn't contain property environment. Contents: %v", string(cotUnsignedBytes))
	}
}

func TestChainOfTrustAdditionalDataAsCurrentUser(t *testing.T) {

	setup(t)

	command := helloGoodbye()
	command = append(command, copyTestdataFile(additionalDataPath)...)

	payload := GenericWorkerPayload{
		Command:    command,
		MaxRunTime: 30,
		Features: FeatureFlags{
			ChainOfTrust:         true,
			RunTaskAsCurrentUser: true,
		},
	}
	defaults.SetDefaults(&payload)
	td := testTask(t)
	td.Scopes = append(td.Scopes,
		"generic-worker:run-task-as-current-user:"+td.ProvisionerID+"/"+td.WorkerType,
	)

	// Chain of trust is not allowed when running as current user
	// since signing key cannot be secured
	expectChainOfTrustKeyNotSecureMessage(t, td, payload)
}

// TestChainOfTrustKeyCheckFailsIfHelperCannotStart tests that the chain of
// trust feature does not treat the private key as secure when the task user
// helper that should try to read it never ran.
func TestChainOfTrustKeyCheckFailsIfHelperCannotStart(t *testing.T) {
	setup(t)
	pd := breakTaskUserHelper(t)
	task := &TaskRun{
		TaskID:  "KTBKfEgxR5GdfIIREQIvFQ",
		Context: taskContext,
		pd:      pd,
	}
	cot := &ChainOfTrustTaskFeature{task: task, privateKeyFiles: []string{config.Ed25519SigningKeyLocation}}

	err := cot.Start()
	if err == nil {
		t.Fatal("Expected chain of trust feature to fail to start when its key check helper cannot start")
	}
	if err.Reason != internalError {
		t.Fatalf("Expected reason %q but got %q: %v", internalError, err.Reason, err.Cause)
	}
}

// TestChainOfTrustKeyCheckPassesIfTaskUserCantReadKey tests that the chain of
// trust feature starts once the private key has been locked down with
// fileutil.SecureFiles, and that it is the file permissions, not the
// directory, that stop the task user from reading the key.
func TestChainOfTrustKeyCheckPassesIfTaskUserCantReadKey(t *testing.T) {
	if os.Getenv("GW_IN_DOCKER") == "1" {
		t.Skip("Skipping in Docker: CoT key permission isolation requires a non-root environment")
	}

	setup(t)
	key := filepath.Join(worldWritableTempDir(t, "cot-key"), "ed25519_private_key")
	if err := os.WriteFile(key, []byte("not a real key"), 0644); err != nil {
		t.Fatalf("Could not write %v: %v", key, err)
	}
	pd, err := platformDataForTaskContext(taskContext)
	if err != nil {
		t.Fatalf("Could not get platform data for task user: %v", err)
	}
	startCot := func() *CommandExecutionError {
		task := &TaskRun{
			TaskID:  "KTBKfEgxR5GdfIIREQIvFQ",
			Context: taskContext,
			pd:      pd,
		}
		cot := &ChainOfTrustTaskFeature{task: task, privateKeyFiles: []string{key}}
		return cot.Start()
	}

	// Before the key is secured, the task user should be able to read it.
	if cotErr := startCot(); cotErr == nil || cotErr.Reason != malformedPayload {
		t.Fatalf("Expected malformed-payload before securing %v, but got %v", key, cotErr)
	}

	if err := fileutil.SecureFiles(key); err != nil {
		t.Fatalf("Could not secure %v: %v", key, err)
	}
	if err := startCot(); err != nil {
		t.Fatalf("Expected chain of trust feature to start, but got %v: %v", err.Reason, err.Cause)
	}
}

// TestChainOfTrustKeyCheckCoversEveryKey tests that the chain of trust feature
// refuses to run a task if the task user can read any of the private keys,
// not just the first one.
func TestChainOfTrustKeyCheckCoversEveryKey(t *testing.T) {
	if os.Getenv("GW_IN_DOCKER") == "1" {
		t.Skip("Skipping in Docker: CoT key permission isolation requires a non-root environment")
	}

	setup(t)
	dir := worldWritableTempDir(t, "cot-keys")
	securedKey := filepath.Join(dir, "ed25519.key")
	readableKey := filepath.Join(dir, "mldsa65.key")
	for _, key := range []string{securedKey, readableKey} {
		if err := os.WriteFile(key, []byte("not a real key"), 0644); err != nil {
			t.Fatalf("Could not write %v: %v", key, err)
		}
	}
	if err := fileutil.SecureFiles(securedKey); err != nil {
		t.Fatalf("Could not secure %v: %v", securedKey, err)
	}
	pd, err := platformDataForTaskContext(taskContext)
	if err != nil {
		t.Fatalf("Could not get platform data for task user: %v", err)
	}
	task := &TaskRun{
		TaskID:  "KTBKfEgxR5GdfIIREQIvFQ",
		Context: taskContext,
		pd:      pd,
	}
	cot := &ChainOfTrustTaskFeature{task: task, privateKeyFiles: []string{securedKey, readableKey}}
	if cotErr := cot.Start(); cotErr == nil || cotErr.Reason != malformedPayload {
		t.Fatalf("Expected malformed-payload since task user can read %v, but got %v", readableKey, cotErr)
	}
}
