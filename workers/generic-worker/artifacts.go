package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net"
	"net/url"
	"strconv"

	"github.com/taskcluster/httpbackoff/v3"
	tcurls "github.com/taskcluster/taskcluster-lib-urls"
	tcclient "github.com/taskcluster/taskcluster/v120/clients/client-go"
	"github.com/taskcluster/taskcluster/v120/clients/client-go/tcqueue"
	"github.com/taskcluster/taskcluster/v120/workers/generic-worker/artifacts"
)

var (
	// for overriding/complementing system mime type mappings
	customMimeMappings = map[string]string{

		// keys *must* be lower-case

		".log":   "text/plain",
		".jsonl": "application/jsonl",
	}
)

// createDataArtifact creates a TaskArtifact for the given data, according to
// the CreateObjectArtifacts configuration.
//
// The contentEncoding is a suggestion as to the encoding to use for the data.
// The data in the file at 'path' must _not_ already have this encoding applied.
func createDataArtifact(
	base *artifacts.BaseArtifact,
	path string,
	content artifacts.ContentSource,
	contentType string,
	contentEncoding string,
) artifacts.TaskArtifact {
	if config.CreateObjectArtifacts {
		// note that contentEncoding is currently ignored for object artifacts
		return &artifacts.ObjectArtifact{
			BaseArtifact: base,
			Path:         path,
			Content:      content,
			ContentType:  contentType,
		}
	}

	return &artifacts.S3Artifact{
		BaseArtifact:    base,
		Path:            path,
		Content:         content,
		ContentType:     contentType,
		ContentEncoding: contentEncoding,
	}
}

// uploadReservedArtifact uploads an artifact the worker created, reading it
// as the worker user.
//
// Reserved artifacts (e.g. the backing log and Chain of Trust files) are part
// of every run, so failing to upload one is a worker problem, not a task
// problem, even if the task had already failed. The failure is reported to
// Sentry. If the artifact's content couldn't be uploaded (an
// artifacts.ContentUploadError, e.g. the S3 PUT failed), the worker is marked
// as broken, so it exits once its running tasks finish, and the run resolves
// as exception/worker-shutdown so that the Queue retries the task on another
// worker (see TaskRun.resolve). Otherwise (e.g. a Queue API failure), the run
// resolves as exception/internal-error.
func (task *TaskRun) uploadReservedArtifact(artifact artifacts.TaskArtifact) *CommandExecutionError {
	defer artifact.DiscardContent()
	if err := artifact.PrepareContent(); err != nil {
		return executionError(internalError, errored, fmt.Errorf("could not read reserved artifact %v: %w", artifact.SourcePath(), err))
	}
	cee := task.createArtifact(artifact, true)
	// A malformed payload (e.g. an invalid backing log name) is the task's
	// problem, so leave it as it is.
	if cee == nil || cee.Reason == malformedPayload {
		return cee
	}
	uploadErr := &reservedArtifactUploadError{name: artifact.Base().Name, err: cee.Cause}
	log.Printf("ERROR: task %v/%v: %v", task.TaskID, task.RunID, uploadErr)
	reportToSentryInBackground(uploadErr)
	if _, ok := errors.AsType[*artifacts.ContentUploadError](cee.Cause); ok {
		log.Print("Worker can no longer upload artifacts, so will exit once running tasks finish")
		workerBroken.Store(true)
		return executionError(workerShutdown, errored, uploadErr)
	}
	return executionError(internalError, errored, uploadErr)
}

// reservedArtifactUploadError is a failure to upload a reserved artifact.
type reservedArtifactUploadError struct {
	name string
	err  error
}

func (e *reservedArtifactUploadError) Error() string {
	return fmt.Sprintf("could not upload reserved artifact %v: %v", e.name, e.err)
}

func (e *reservedArtifactUploadError) Unwrap() error {
	return e.err
}

func (task *TaskRun) uploadLog(name, path string) *CommandExecutionError {
	return task.uploadReservedArtifact(
		createDataArtifact(
			&artifacts.BaseArtifact{
				Name: name,
				// logs expire when task expires
				Expires: task.Definition.Expires,
			},
			path,
			reservedContentSource(path),
			"text/plain; charset=utf-8",
			"gzip",
		),
	)
}

func (task *TaskRun) uploadArtifact(artifact artifacts.TaskArtifact) *CommandExecutionError {
	return task.createArtifact(artifact, false)
}

// createArtifact creates the artifact in the Queue and uploads its content.
// Set reserved for artifacts the worker creates itself (see
// uploadReservedArtifact).
func (task *TaskRun) createArtifact(artifact artifacts.TaskArtifact, reserved bool) *CommandExecutionError {
	task.artifactsMux.Lock()
	task.Artifacts[artifact.Base().Name] = artifact
	task.artifactsMux.Unlock()
	payload, err := json.Marshal(artifact.RequestObject())
	if err != nil {
		panic(err)
	}
	par := tcqueue.PostArtifactRequest(json.RawMessage(payload))
	task.queueMux.RLock()
	queue := task.Queue
	task.queueMux.RUnlock()
	parsp, err := queue.CreateArtifact(
		task.TaskID,
		strconv.Itoa(int(task.RunID)),
		artifact.Base().Name,
		&par,
	)
	if err != nil {
		return task.classifyCreateArtifactError(artifact, payload, err, reserved)
	}
	// unmarshal response into object
	resp := artifact.ResponseObject()
	e := json.Unmarshal(*parsp, resp)
	if e != nil {
		panic(e)
	}
	e = artifact.ProcessResponse(resp, task, serviceFactory, config)
	if e != nil {
		task.Errorf("Error uploading artifact: %v", e)
		return ResourceUnavailable(e)
	}

	e = artifact.FinishArtifact(resp, queue, task.TaskID, strconv.Itoa(int(task.RunID)), artifact.Base().Name)
	if e != nil {
		task.Errorf("Error finishing artifact: %v", e)
		return ResourceUnavailable(e)
	}

	return nil
}

// classifyCreateArtifactError converts an error from the Queue's
// createArtifact method into a task resolution. If reserved is set, the
// artifact is a reserved artifact (see uploadReservedArtifact).
func (task *TaskRun) classifyCreateArtifactError(artifact artifacts.TaskArtifact, payload []byte, err error, reserved bool) *CommandExecutionError {
	switch t := err.(type) {
	case *tcclient.APICallException:
		switch rootCause := t.RootCause.(type) {
		case httpbackoff.BadHttpResponseCode:
			// 5xx, 408 and 429 say nothing about the task payload: the Queue,
			// or something in front of it, could not service the request.
			if rootCause.HttpResponseCode/100 == 5 || rootCause.HttpResponseCode == 408 || rootCause.HttpResponseCode == 429 {
				return ResourceUnavailable(fmt.Errorf("TASK EXCEPTION due to response code %v from Queue when uploading artifact %#v with CreateArtifact payload %v - HTTP response body: %v", rootCause.HttpResponseCode, artifact, string(payload), t.CallSummary.HTTPResponseBody))
			}
			// was artifact already uploaded ( => malformed payload)?
			if rootCause.HttpResponseCode == 409 {
				fullError := fmt.Errorf(
					"there was a conflict uploading artifact %v - this suggests artifact %v was already uploaded to this task with different content earlier on in this task.\n"+
						"Check the artifacts section of the task payload at %v\n"+
						"%v",
					artifact.Base().Name,
					artifact.Base().Name,
					tcurls.API(config.RootURL, "queue", "v1", "task/"+task.TaskID),
					rootCause,
				)
				return MalformedPayloadError(fullError)
			}
			// was task cancelled or deadline exceeded?
			task.StatusManager.UpdateStatus()
			status := task.StatusManager.LastKnownStatus()
			if status == deadlineExceeded || status == cancelled {
				return nil
			}
			// 4xx status code implies Queue rejected this artifact. The
			// Queue's requirements might be stricter than Generic Worker's
			// payload schema. For example, allowed characters in artifact name
			// get tightened on Queue side but Generic Worker is not updated
			// everywhere so Generic Worker payload schema might be looser.
			// 401/403 are excluded here: they signal a worker/credentials
			// problem rather than something the task submitter can fix, so
			// they fall through to the panic below instead.
			if rootCause.HttpResponseCode/100 == 4 && rootCause.HttpResponseCode != 401 && rootCause.HttpResponseCode != 403 {
				return MalformedPayloadError(fmt.Errorf("TASK EXCEPTION due to response code %v from Queue when uploading artifact %#v with CreateArtifact payload %v - HTTP response body: %v", rootCause.HttpResponseCode, artifact, string(payload), t.CallSummary.HTTPResponseBody))
			}
			// assume a genuine worker bug for anything else
			panic(fmt.Errorf("WORKER EXCEPTION due to response code %v from Queue when uploading artifact %#v with CreateArtifact payload %v - HTTP response body: %v", rootCause.HttpResponseCode, artifact, string(payload), t.CallSummary.HTTPResponseBody))
		case *url.Error:
			switch subCause := rootCause.Err.(type) {
			case *net.OpError:
				log.Printf("Got *net.OpError - probably got no network at the moment: %#v", *subCause)
				// A reserved artifact is part of every run, so it can't be
				// skipped.
				if reserved {
					return ResourceUnavailable(fmt.Errorf("could not create artifact %v: %w", artifact.Base().Name, subCause))
				}
				return nil
			default:
				// e.g. a dropped connection or a timeout talking to the Queue
				return ResourceUnavailable(fmt.Errorf("could not create artifact %v: %w", artifact.Base().Name, rootCause))
			}
		default:
			panic(fmt.Errorf("WORKER EXCEPTION due to *tcclient.APICallException error when requesting url from queue to upload artifact to. Root cause: %#v", rootCause))
		}
	default:
		panic(fmt.Errorf("WORKER EXCEPTION due to non-recoverable error when requesting url from queue to upload artifact to: %#v", t))
	}
}
