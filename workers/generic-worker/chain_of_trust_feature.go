//go:build multiuser

package main

import (
	"bytes"
	"crypto/ed25519"
	"crypto/mldsa"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"os"
	"path/filepath"

	"github.com/peterbourgon/mergemap"
	"github.com/taskcluster/taskcluster/v118/clients/client-go/tcqueue"
	"github.com/taskcluster/taskcluster/v118/internal/scopes"
	"github.com/taskcluster/taskcluster/v118/workers/generic-worker/artifacts"
	"github.com/taskcluster/taskcluster/v118/workers/generic-worker/safefs"
)

const (
	// ChainOfTrustKeyNotSecureMessage contains message to log when chain of
	// trust key is discovered at runtime not to be secure
	ChainOfTrustKeyNotSecureMessage = "was expecting attempt to read private chain of trust key as task user to fail - however, it did not"
)

var (
	certifiedLogFileName      = "certified.log"
	certifiedLogName          = "public/logs/certified.log"
	unsignedCertFileName      = "chain-of-trust.json"
	unsignedCertName          = "public/chain-of-trust.json"
	ed25519SignedCertFileName = "chain-of-trust.json.sig"
	ed25519SignedCertName     = "public/chain-of-trust.json.sig"
	mldsa65SignedCertFileName = "chain-of-trust.json.mldsa65.sig"
	mldsa65SignedCertName     = "public/chain-of-trust.json.mldsa65.sig"

	additionalDataPath = "chain-of-trust-additional-data.json"
)

type (
	ChainOfTrustFeature struct {
		Ed25519PrivateKey ed25519.PrivateKey
		// MLDSA65PrivateKey is nil if no ML-DSA-65 key is configured.
		MLDSA65PrivateKey *mldsa.PrivateKey
		// privateKeyFiles are the files of all private keys in use.
		privateKeyFiles []string
	}

	ArtifactHash struct {
		SHA256 string `json:"sha256"`
	}

	CoTEnvironment struct {
		PublicIPAddress  string `json:"publicIpAddress,omitempty"`
		PrivateIPAddress string `json:"privateIpAddress"`
		InstanceID       string `json:"instanceId"`
		InstanceType     string `json:"instanceType"`
		Region           string `json:"region"`
	}

	ChainOfTrustData struct {
		Version     int                            `json:"chainOfTrustVersion"`
		Artifacts   map[string]ArtifactHash        `json:"artifacts"`
		Task        tcqueue.TaskDefinitionResponse `json:"task"`
		TaskID      string                         `json:"taskId"`
		RunID       uint                           `json:"runId"`
		WorkerGroup string                         `json:"workerGroup"`
		WorkerID    string                         `json:"workerId"`
		Environment CoTEnvironment                 `json:"environment"`
	}

	ChainOfTrustTaskFeature struct {
		task           *TaskRun
		ed25519PrivKey ed25519.PrivateKey
		mldsa65PrivKey *mldsa.PrivateKey
		// privateKeyFiles must not be readable by the task user.
		privateKeyFiles []string
		disabled        bool
	}

	MissingED25519PrivateKey struct {
		Err error
	}

	InvalidMLDSA65PrivateKey struct {
		Err error
	}

	// InsecurePrivateKey means a Chain of Trust private key, or a directory
	// above it, could be read, created or replaced by unprivileged users.
	InsecurePrivateKey struct {
		Err error
	}
)

func (m *MissingED25519PrivateKey) Error() string {
	return fmt.Sprintf("Missing ED25519 Private Key: %v", m.Err)
}

func (m *InvalidMLDSA65PrivateKey) Error() string {
	return fmt.Sprintf("Invalid ML-DSA-65 Private Key: %v", m.Err)
}

func (m *InsecurePrivateKey) Error() string {
	return fmt.Sprintf("Chain of Trust private key isn't protected from unprivileged users: %v", m.Err)
}

func (m *InsecurePrivateKey) Unwrap() error {
	return m.Err
}

func (feature *ChainOfTrustFeature) Name() string {
	return "Chain of Trust"
}

func (feature *ChainOfTrustFeature) Initialise() error {
	ed25519KeyFile, err := filepath.Abs(ed25519SigningKeyPath())
	if err != nil {
		return &MissingED25519PrivateKey{Err: err}
	}
	if err := safefs.CheckPrivateFile(ed25519KeyFile); err != nil {
		if _, ok := errors.AsType[*safefs.UntrustedError](err); ok {
			return &InsecurePrivateKey{Err: err}
		}
		return &MissingED25519PrivateKey{Err: err}
	}
	feature.Ed25519PrivateKey, err = readEd25519PrivateKeyFromFile(ed25519KeyFile)
	if err != nil {
		return &MissingED25519PrivateKey{Err: err}
	}
	feature.privateKeyFiles = []string{ed25519KeyFile}

	// The ML-DSA-65 key is optional, so that it can be rolled out to
	// workers gradually. It may only be missing if nobody else could
	// create it.
	if path := mldsa65SigningKeyPath(); path != "" {
		mldsa65KeyFile, err := filepath.Abs(path)
		if err != nil {
			return &InvalidMLDSA65PrivateKey{Err: err}
		}
		err = safefs.CheckPrivateFile(mldsa65KeyFile)
		switch {
		case errors.Is(err, fs.ErrNotExist):
			log.Printf("WARNING: No ML-DSA-65 Chain of Trust signing key found at %v, so Chain of Trust artifacts will only be signed with ed25519", mldsa65KeyFile)
			return nil
		case err != nil:
			if _, ok := errors.AsType[*safefs.UntrustedError](err); ok {
				return &InsecurePrivateKey{Err: err}
			}
			return &InvalidMLDSA65PrivateKey{Err: err}
		}
		feature.MLDSA65PrivateKey, err = readMLDSA65PrivateKeyFromFile(mldsa65KeyFile)
		if err != nil {
			return &InvalidMLDSA65PrivateKey{Err: err}
		}
		feature.privateKeyFiles = append(feature.privateKeyFiles, mldsa65KeyFile)
	}
	return nil
}

func (feature *ChainOfTrustFeature) IsEnabled() bool {
	return config.EnableChainOfTrust
}

func (feature *ChainOfTrustFeature) IsRequested(task *TaskRun) bool {
	return task.Payload.Features.ChainOfTrust
}

func (feature *ChainOfTrustFeature) NewTaskFeature(task *TaskRun) TaskFeature {
	return &ChainOfTrustTaskFeature{
		task:            task,
		ed25519PrivKey:  feature.Ed25519PrivateKey,
		mldsa65PrivKey:  feature.MLDSA65PrivateKey,
		privateKeyFiles: feature.privateKeyFiles,
	}
}

func (feature *ChainOfTrustTaskFeature) ReservedArtifacts() []string {
	return []string{
		unsignedCertName,
		ed25519SignedCertName,
		mldsa65SignedCertName,
		certifiedLogName,
	}
}

func (feature *ChainOfTrustTaskFeature) RequiredScopes() scopes.Required {
	// let's not require any scopes, as I see no reason to control access to this feature
	return scopes.Required{}
}

func (feature *ChainOfTrustTaskFeature) Start() *CommandExecutionError {
	err := feature.ensureTaskUserCantReadPrivateCotKey()
	if err != nil {
		feature.disabled = true
	}
	return err
}

func (feature *ChainOfTrustTaskFeature) Stop(err *ExecutionErrors) {
	if feature.disabled {
		return
	}
	reservedArtifactsDir := feature.task.ReservedArtifactsDir()
	logFile := filepath.Join(reservedArtifactsDir, logFileName)
	certifiedLogFile := filepath.Join(reservedArtifactsDir, certifiedLogFileName)
	unsignedCert := filepath.Join(reservedArtifactsDir, unsignedCertFileName)
	if copyErr := safefs.CopyFile(logFile, certifiedLogFile, 0644); copyErr != nil {
		err.add(executionError(internalError, errored, fmt.Errorf("could not create certified log: %w", copyErr)))
		return
	}
	err.add(feature.task.uploadLog(certifiedLogName, certifiedLogFile))
	artifactHashes := map[string]ArtifactHash{}
	feature.task.artifactsMux.RLock()
	for _, artifact := range feature.task.Artifacts {
		switch artifact.(type) {
		case *artifacts.S3Artifact, *artifacts.ObjectArtifact:
			base := artifact.Base()
			if base.SHA256 == "" {
				feature.task.Warnf("Leaving `%v` out of the CoT certificate as it was not uploaded", base.Name)
				continue
			}
			artifactHashes[base.Name] = ArtifactHash{
				SHA256: base.SHA256,
			}
		}
	}
	feature.task.artifactsMux.RUnlock()

	cotCert := &ChainOfTrustData{
		Version:     1,
		Artifacts:   artifactHashes,
		Task:        feature.task.TaskClaimResponse.Task,
		TaskID:      feature.task.TaskID,
		RunID:       feature.task.RunID,
		WorkerGroup: config.WorkerGroup,
		WorkerID:    config.WorkerID,
		Environment: CoTEnvironment{
			PrivateIPAddress: config.PrivateIP.String(),
			InstanceID:       config.InstanceID,
			InstanceType:     config.InstanceType,
			Region:           config.Region,
		},
	}

	if config.PublicIP != nil {
		cotCert.Environment.PublicIPAddress = config.PublicIP.String()
	}

	certBytes, e := json.MarshalIndent(cotCert, "", "  ")
	if e != nil {
		panic(e)
	}

	certBytes, e = feature.MergeAdditionalData(certBytes)
	if e != nil {
		panic(e)
	}

	// create unsigned chain-of-trust.json
	if e := safefs.WriteFile(unsignedCert, certBytes, 0644); e != nil {
		err.add(executionError(internalError, errored, fmt.Errorf("could not write unsigned chain of trust certificate: %w", e)))
		return
	}
	err.add(feature.task.uploadLog(unsignedCertName, unsignedCert))

	// create detached ed25519 chain-of-trust.json.sig
	err.add(feature.uploadSignature(ed25519SignedCertFileName, ed25519SignedCertName, ed25519.Sign(feature.ed25519PrivKey, certBytes)))

	// create detached ML-DSA-65 chain-of-trust.json.mldsa65.sig, if configured
	if feature.mldsa65PrivKey != nil {
		sig, e := signMLDSA65(feature.mldsa65PrivKey, certBytes)
		if e != nil {
			err.add(executionError(internalError, errored, fmt.Errorf("could not create ML-DSA-65 signature: %w", e)))
			return
		}
		err.add(feature.uploadSignature(mldsa65SignedCertFileName, mldsa65SignedCertName, sig))
	}
}

// uploadSignature writes the detached signature sig to fileName in the
// reserved artifacts directory, and uploads it as artifact name.
func (feature *ChainOfTrustTaskFeature) uploadSignature(fileName, name string, sig []byte) *CommandExecutionError {
	file := filepath.Join(feature.task.ReservedArtifactsDir(), fileName)
	if e := safefs.WriteFile(file, sig, 0644); e != nil {
		return executionError(internalError, errored, fmt.Errorf("could not write signature %v: %w", fileName, e))
	}
	return feature.task.uploadReservedArtifact(
		createDataArtifact(
			&artifacts.BaseArtifact{
				Name:    name,
				Expires: feature.task.TaskClaimResponse.Task.Expires,
			},
			file,
			reservedContentSource(file),
			"application/octet-stream",
			"gzip",
		),
	)
}

// ensureTaskUserCantReadPrivateCotKey returns an error unless attempts to
// read the private keys as the task user fail because the files can't be read.
// If the task user can read a private key, it returns a MalformedPayloadError,
// as it could be a problem with the task definition (for example, enabling
// chainOfTrust when runTaskAsCurrentUser is enabled). If the check itself
// couldn't be carried out, it returns an internal error.
func (cot *ChainOfTrustTaskFeature) ensureTaskUserCantReadPrivateCotKey() *CommandExecutionError {
	for _, keyFile := range cot.privateKeyFiles {
		_, err := catFileAsTaskUser(keyFile, io.Discard, cot.task.pd, cwd)
		var contentErr artifacts.ContentError
		switch {
		case err == nil:
			return MalformedPayloadError(errors.New(ChainOfTrustKeyNotSecureMessage))
		case errors.As(err, &contentErr):
			continue
		default:
			return executionError(internalError, errored, fmt.Errorf("could not check that the task user can't read private chain of trust key %v: %w", keyFile, err))
		}
	}
	return nil
}

func (cot *ChainOfTrustTaskFeature) MergeAdditionalData(certBytes []byte) (mergedCert []byte, err error) {
	additionalDataFile := filepath.Join(cot.task.TaskDir(), additionalDataPath)

	// Additional data is optional, if file hasn't been created by task, just return the original data
	if _, err = os.Stat(additionalDataFile); errors.Is(err, os.ErrNotExist) {
		return certBytes, nil
	}

	var additionalDataBuf bytes.Buffer
	if _, err = catFileAsTaskUser(additionalDataFile, &additionalDataBuf, cot.task.pd, cot.task.TaskDir()); err != nil {
		return
	}
	additionalDataBytes := additionalDataBuf.Bytes()

	initialCert := map[string]any{}
	additionalData := map[string]any{}

	err = json.Unmarshal(additionalDataBytes, &additionalData)
	if err != nil {
		// If for any reason the task-generated file isn't valid json, this should generate an error
		return
	}

	err = json.Unmarshal(certBytes, &initialCert)
	if err != nil {
		return
	}

	// the order is important here - initialCert takes precedence over
	// additionalData, in the case that they both contain the same property
	mergedMap := mergemap.Merge(additionalData, initialCert)

	return json.MarshalIndent(mergedMap, "", "  ")
}
