//go:build linux

package main

import (
	"fmt"
	"log"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/distribution/reference"
	"golang.org/x/sync/errgroup"
	"golang.org/x/sync/singleflight"

	"github.com/taskcluster/taskcluster/v120/internal/safefs"
	"github.com/taskcluster/taskcluster/v120/internal/scopes"
	"github.com/taskcluster/taskcluster/v120/workers/generic-worker/fileutil"
	"github.com/taskcluster/taskcluster/v120/workers/generic-worker/host"
	"github.com/taskcluster/taskcluster/v120/workers/generic-worker/process"
)

// Concurrency model (capacity > 1):
//
//   - d2gImageLoads is a singleflight.Group keyed by image cache key.
//     Concurrent tasks that resolve to the *same* image key share a
//     single docker load or pull (including retries). Tasks resolving to
//     *different* keys don't wait for each other here, only on
//     d2gTagMutex. Mirrors the fileCacheDownloads pattern in
//     mounts_feature.go.
//
//   - d2gCacheMutex protects the d2g-image-cache.json file. Held only
//     across the read or write to that single shared file, never across
//     a docker invocation, so it doesn't bottleneck unrelated loads.
//
//   - d2gTagMutex is held across an artifact docker load and the docker
//     image inspect of the tag that load reports, so nothing else d2g
//     runs can move that tag in between. Artifact loads hold it
//     exclusively, so loads of different artifacts run one at a time.
//     Registry pulls by tag hold it shared, so they run in parallel
//     with each other but not with an artifact load. Pulls by digest
//     don't take it, as they never create or move a tag.
//
//   - dockerContainerRemovals tracks the removal of finished tasks'
//     containers, which runs in the background since it can take
//     minutes, so tasks resolve without waiting for it.
//
// Lock ordering: d2gCacheMutex, d2gTagMutex and cacheMutex (defined in
// mounts_feature.go) are never held at the same time. garbageCollection
// calls D2GFeature.ReclaimDiskSpace, which takes d2gCacheMutex in
// removeD2GCacheFile, and MountsFeature.ReclaimDiskSpace, which takes
// cacheMutex, one after the other, and
// loadImage takes d2gTagMutex only after loadImageLocked has released
// d2gCacheMutex.
var (
	d2gCacheMutex           sync.Mutex
	d2gTagMutex             sync.RWMutex
	d2gImageLoads           singleflight.Group
	dockerContainerRemovals sync.WaitGroup
)

type (
	D2GFeature struct {
	}

	D2GTaskFeature struct {
		task       *TaskRun
		imageCache ImageCache
	}

	ImageCache map[string]*Image
	Image      struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}
)

func (df *D2GFeature) Name() string {
	return "D2G"
}

// Initialise removes Docker resources leaked by previous worker runs.
func (df *D2GFeature) Initialise() error {
	sweepStaleDockerResources()
	return nil
}

// sweepStaleDockerResources removes per-task Docker containers
// (taskcontainer_*) and networks (gw-task-*) leaked by previous worker runs.
// A SIGKILL / OOM / crash leaves them on the Docker host; the bridge network
// IPAM pool exhausts after ~30 leaked networks (default config), at which
// point new networks fail to create. Containers are removed first, because
// they hold network references.
//
// It is a variable so that tests can replace it.
var sweepStaleDockerResources = func() {
	out, _ := host.Output("docker", "ps", "-aq", "--filter", "name=taskcontainer_")
	for c := range strings.FieldsSeq(out) {
		if rmOut, err := host.Output("docker", "rm", "-f", c); err != nil {
			log.Printf("startup: could not remove stale container %s: %s (output: %s)", c, err, rmOut)
		}
	}
	out, _ = host.Output("docker", "network", "ls", "--filter", "name=gw-task-", "--format", "{{.Name}}")
	for n := range strings.FieldsSeq(out) {
		if rmOut, err := host.Output("docker", "network", "rm", n); err != nil {
			log.Printf("startup: could not remove stale docker network %s: %s (output: %s)", n, err, rmOut)
		}
	}
}

// RemoveUnusedContent does nothing: containers and networks leaked by crashes
// are removed at startup by sweepStaleDockerResources.
func (df *D2GFeature) RemoveUnusedContent() {
}

// ReclaimDiskSpace prunes unused Docker resources when Docker is low on disk
// space. It skips the prune while tasks are running, since it could remove
// images that a task has loaded but not yet started a container for.
func (df *D2GFeature) ReclaimDiskSpace(tasksRunning bool) error {
	if tasksRunning || !dockerLowOnSpace() {
		return nil
	}
	err := host.Run("docker", "volume", "prune", "--all", "--force")
	if err != nil {
		return fmt.Errorf("could not run docker volume prune to garbage collect due to error %#v", err)
	}
	if !dockerLowOnSpace() {
		return nil
	}
	err = host.Run("docker", "system", "prune", "--all", "--force")
	if err != nil {
		return fmt.Errorf("could not run docker system prune to garbage collect due to error %#v", err)
	}
	err = removeD2GCacheFile()
	if err != nil {
		return fmt.Errorf("could not remove d2g-image-cache.json due to error %#v", err)
	}
	return nil
}

func (df *D2GFeature) IsEnabled() bool {
	return config.D2GEnabled()
}

func (df *D2GFeature) IsRequested(task *TaskRun) bool {
	return task.D2GInfo != nil
}

func (df *D2GFeature) NewTaskFeature(task *TaskRun) TaskFeature {
	return &D2GTaskFeature{
		task:       task,
		imageCache: ImageCache{},
	}
}

func (dtf *D2GTaskFeature) ReservedArtifacts() []string {
	return []string{}
}

func (dtf *D2GTaskFeature) RequiredScopes() scopes.Required {
	return scopes.Required{}
}

func (dtf *D2GTaskFeature) Start() *CommandExecutionError {
	taskDir := dtf.task.TaskDir()
	var isImageArtifact bool
	var key string
	if dtf.task.D2GInfo.ImageArtifactSHA256 != "" {
		// DockerImageArtifact or IndexedDockerImage — mounts feature
		// has downloaded the image to the file cache
		isImageArtifact = true
		key = dtf.task.D2GInfo.ImageArtifactSHA256
	} else {
		// DockerImageName or NamedDockerImage — pull from registry
		key = dtf.task.D2GInfo.Image.String()
	}

	loadImage := func() (*Image, *CommandExecutionError) {
		dtf.task.Info("[d2g] Loading docker image")

		if isImageArtifact {
			d2gTagMutex.Lock()
			defer d2gTagMutex.Unlock()
		} else if !hasDigest(key) {
			d2gTagMutex.RLock()
			defer d2gTagMutex.RUnlock()
		}

		var out []byte
		var err error
		if isImageArtifact {
			// Open the cached image file as the worker user (which owns
			// the cache directory). Pipe it to docker load via stdin so
			// the task user process doesn't need file system access.
			cachedImageFile, err := os.Open(dtf.task.D2GInfo.ImageArtifactPath)
			if err != nil {
				return nil, executionError(internalError, errored, fmt.Errorf("[d2g] could not open cached docker image at %v: %v", dtf.task.D2GInfo.ImageArtifactPath, err))
			}
			defer cachedImageFile.Close()

			cmd, err := process.NewCommandNoOutputStreams([]string{
				"docker",
				"load",
				"--quiet",
			}, taskDir, []string{}, dtf.task.pd)
			if err != nil {
				return nil, executionError(internalError, errored, fmt.Errorf("[d2g] could not create process to load docker image: %v", err))
			}
			cmd.Stdin = cachedImageFile
			out, err = cmd.Output()
			if err != nil {
				return nil, executionError(internalError, errored, formatCommandError("[d2g] could not load docker image", err, out))
			}
		} else {
			out, err = dtf.pullImage(key)
			if err != nil {
				return nil, executionError(internalError, errored, err)
			}
		}

		lines := strings.Split(strings.TrimSpace(string(out)), "\n")
		var imageName string
		if isImageArtifact {
			imageNameFound := false
			// Find the first line with "Loaded image: " prefix
			// (see https://github.com/taskcluster/taskcluster/issues/7969)
			for _, line := range lines {
				if name, found := strings.CutPrefix(line, "Loaded image: "); found {
					imageName = name
					imageNameFound = true
					break
				}
			}

			if !imageNameFound {
				return nil, executionError(internalError, errored, fmt.Errorf("[d2g] could not determine docker image name from docker load output:\n%v", string(out)))
			}
		} else {
			imageName, err = pinnedImageRef(key, lines)
			if err != nil {
				return nil, executionError(internalError, errored, err)
			}
		}
		cmd, err := process.NewCommandNoOutputStreams([]string{
			"docker",
			"image",
			"inspect",
			"--format={{.Id}}",
			imageName,
		}, taskDir, []string{}, dtf.task.pd)
		if err != nil {
			return nil, executionError(internalError, errored, fmt.Errorf("[d2g] could not create process to determine docker image ID: %v", err))
		}
		out, err = cmd.Output()
		if err != nil {
			return nil, executionError(internalError, errored, formatCommandError("[d2g] could not determine docker image ID", err, out))
		}
		imageID := strings.TrimPrefix(strings.TrimSpace(string(out)), "sha256:")

		return &Image{
			ID:   imageID,
			Name: imageName,
		}, nil
	}

	// Always want to re-pull the docker image
	// if it's not an image artifact or pinned by
	// digest, as the tag could be outdated
	// (see https://github.com/taskcluster/taskcluster/issues/8004)
	cacheable := isImageArtifact || hasDigest(key)
	image, loadedImage, loadErr := dtf.loadImageLocked(key, loadImage, cacheable)
	if loadErr != nil {
		// Only the aborted task should report its abort reason, not other
		// tasks sharing the failed pull through singleflight.
		if abortErr := dtf.task.StatusManager.AbortException(); abortErr != nil {
			return abortErr
		}
		return loadErr
	}

	if loadedImage {
		dtf.task.Infof("[d2g] Loaded docker image %q", image.Name)
	} else {
		dtf.task.Infof("[d2g] Using cached docker image %q", image.Name)
	}

	if dtf.task.Payload.Env == nil {
		dtf.task.Payload.Env = make(map[string]string)
	}

	if dtf.task.DockerWorkerPayload.Features.ChainOfTrust {
		cmd, err := process.NewCommandNoOutputStreams([]string{
			"docker",
			"inspect",
			"--format={{index .Id}}",
			image.ID,
		}, taskDir, []string{}, dtf.task.pd)
		if err != nil {
			return executionError(internalError, errored, fmt.Errorf("[d2g] could not create process to inspect docker image: %v", err))
		}
		out, err := cmd.Output()
		if err != nil {
			return executionError(internalError, errored, formatCommandError("[d2g] could not inspect docker image", err, out))
		}
		imageHash := strings.TrimSpace(string(out))

		var chainOfTrustAdditionalData string
		if isImageArtifact {
			chainOfTrustAdditionalData = fmt.Sprintf(`{"environment":{"imageHash":"%s","imageArtifactHash":"sha256:%s"}}`, imageHash, key)
		} else {
			chainOfTrustAdditionalData = fmt.Sprintf(`{"environment":{"imageHash":"%s"}}`, imageHash)
		}

		chainOfTrustAdditionalDataPath := filepath.Join(taskDir, "chain-of-trust-additional-data.json")
		// 0644 (not 0600): the worker (root) writes this file, then the task
		// user reads it via cat-file when the chain-of-trust feature folds it
		// into the signed cert. The task dir is already 0700 owned by the task
		// user, so this file is not exposed beyond that boundary.
		err = safefs.WriteFile(chainOfTrustAdditionalDataPath, []byte(chainOfTrustAdditionalData), 0644)
		if err != nil {
			return executionError(internalError, errored, fmt.Errorf("[d2g] could not write chain of trust additional data file: %v", err))
		}
	}

	if err := safefs.WriteFile(filepath.Join(taskDir, "env.list"), []byte(dtf.task.D2GInfo.EnvVars), 0644); err != nil {
		return executionError(internalError, errored, fmt.Errorf("[d2g] could not write env.list file: %v", err))
	}

	dtf.evaluateCommandPlaceholders(image.ID, taskDir)

	d2gCacheMutex.Lock()
	mergedCache := ImageCache{}
	mergedCache.loadFromFile("d2g-image-cache.json")
	maps.Copy(mergedCache, dtf.imageCache)
	if writeErr := fileutil.WriteToFileAsJSON(&mergedCache, "d2g-image-cache.json"); writeErr != nil {
		d2gCacheMutex.Unlock()
		return executionError(internalError, errored, writeErr)
	}
	if secErr := fileutil.SecureFiles("d2g-image-cache.json"); secErr != nil {
		d2gCacheMutex.Unlock()
		return executionError(internalError, errored, secErr)
	}
	d2gCacheMutex.Unlock()

	return nil
}

func (dtf *D2GTaskFeature) pullImage(key string) ([]byte, error) {
	const maxAttempts = 3
	// D2G generates one docker run command. TaskRun.kill closes its abort
	// channel even during setup, before the command has started.
	stop := dtf.task.Commands[0].Aborted()
	for attempt := 1; ; attempt++ {
		select {
		case <-stop:
			return nil, fmt.Errorf("[d2g] docker pull aborted")
		default:
		}

		cmd, err := process.NewCommandNoOutputStreams([]string{"docker", "pull", key}, dtf.task.TaskDir(), []string{}, dtf.task.pd)
		if err != nil {
			return nil, fmt.Errorf("[d2g] could not create process to pull docker image: %w", err)
		}
		out, err := cmd.Output()
		if err == nil {
			return out, nil
		}
		if attempt == maxAttempts || !transientPullError(err) {
			return nil, formatCommandError("[d2g] could not load docker image", err, out)
		}

		delay := time.Second << (attempt - 1)
		dtf.task.Warnf("[d2g] Docker pull for %q failed (attempt %d/%d), retrying in %s", key, attempt, maxAttempts, delay)
		select {
		case <-stop:
			return nil, formatCommandError("[d2g] could not load docker image", err, out)
		case <-time.After(delay):
		}
	}
}

// Docker CLI reports registry errors on stderr. Only retry known transient
// failures; missing manifests, denied access and unrecognized errors fail fast.
func transientPullError(err error) bool {
	exitErr, ok := err.(*exec.ExitError)
	if !ok {
		return false
	}
	msg := strings.ToLower(string(exitErr.Stderr))
	for _, marker := range []string{
		"client.timeout exceeded", "context deadline exceeded", "i/o timeout",
		"tls handshake timeout", "timeout awaiting response headers",
		"connection reset by peer", "connection refused", "unexpected eof",
		"429 too many requests", "500 internal server error", "502 bad gateway",
		"503 service unavailable", "504 gateway timeout",
	} {
		if strings.Contains(msg, marker) {
			return true
		}
	}
	return false
}

type imageLoadResult struct {
	image  *Image
	loaded bool
}

// loadImageLocked deduplicates concurrent docker image loads (both
// artifact-based `docker load` and registry-based `docker pull`) per
// image key. Tasks pulling the *same* key share one load including retries.
// Tasks pulling *different* keys only wait for each other on
// d2gTagMutex. Only cacheable keys (artifacts and digest-pinned names)
// are read from or written to the on-disk cache.
//
// The second return is whether *this* call actually performed the load
// (true) versus picked up a result populated by another task (false) —
// kept for the existing "[d2g] Loaded ..." vs "[d2g] Using cached ..."
// log distinction in Start.
func (dtf *D2GTaskFeature) loadImageLocked(key string, loadImage func() (*Image, *CommandExecutionError), cacheable bool) (*Image, bool, *CommandExecutionError) {
	v, err, _ := d2gImageLoads.Do(key, func() (any, error) {
		// Re-read the on-disk cache: another task may have completed
		// the load while we were waiting on singleflight, OR an
		// unrelated process (a previous worker run) may have left a
		// fresh entry behind. Done inside Do so the doubled-check
		// happens under the per-key serialization.
		if cacheable {
			latestCache := ImageCache{}
			d2gCacheMutex.Lock()
			latestCache.loadFromFile("d2g-image-cache.json")
			d2gCacheMutex.Unlock()
			maps.Copy(dtf.imageCache, latestCache)
			if image := latestCache[key]; image != nil {
				return imageLoadResult{image: image, loaded: false}, nil
			}
		}

		image, loadErr := loadImage()
		if loadErr != nil {
			return nil, loadErr
		}
		if cacheable {
			dtf.imageCache[key] = image
		}
		return imageLoadResult{image: image, loaded: true}, nil
	})
	if err != nil {
		// Only loadImage returns an error from inside Do, and it's
		// always a *CommandExecutionError.
		return nil, false, err.(*CommandExecutionError)
	}
	r := v.(imageLoadResult)
	return r.image, r.loaded, nil
}

func (dtf *D2GTaskFeature) Stop(err *ExecutionErrors) {
	taskDir := dtf.task.TaskDir()
	// If the task was aborted, e.g. because the worker is shutting down,
	// killing the `docker run` client leaves the container running. Stop it
	// before copying artifacts, so it doesn't keep competing for resources
	// while the worker tries to resolve the task.
	cmd, e := process.NewCommandNoOutputStreams([]string{
		"docker",
		"stop",
		"--timeout",
		"0",
		dtf.task.D2GInfo.ContainerName,
	}, taskDir, []string{}, dtf.task.pd)
	if e != nil {
		err.add(executionError(internalError, errored, fmt.Errorf("[d2g] could not create process to stop docker container: %v", e)))
	} else if out, e := cmd.CombinedOutput(); e != nil {
		dtf.task.Warnf("%v", formatCommandError("[d2g] could not stop docker container", e, out))
	}

	// Copy artifacts from the stopped container in parallel since
	// each docker cp reads from an independent path and destinations
	// are unique (artifact0, artifact1, ...). Limit to 10 concurrent
	// copies to limit RAM usage and avoid overwhelming the Docker daemon.
	group := &errgroup.Group{}
	group.SetLimit(10)
	var mu sync.Mutex
	var copyErrs []*CommandExecutionError
	for _, artifact := range dtf.task.D2GInfo.CopyArtifacts {
		group.Go(func() error {
			cmd, e := process.NewCommandNoOutputStreams([]string{
				"docker",
				"cp",
				fmt.Sprintf("%s:%s", dtf.task.D2GInfo.ContainerName, artifact.SrcPath),
				artifact.DestPath,
			}, taskDir, []string{}, dtf.task.pd)
			if e != nil {
				execErr := executionError(internalError, errored, fmt.Errorf("[d2g] could not create process to copy artifact: %v", e))
				mu.Lock()
				copyErrs = append(copyErrs, execErr)
				mu.Unlock()
				return nil
			}
			out, e := cmd.CombinedOutput()
			if e != nil {
				dtf.task.Warnf("%v", formatCommandError(fmt.Sprintf("[d2g] Artifact %q not found at %q", artifact.Name, artifact.SrcPath), e, out))
			}
			return nil
		})
	}
	_ = group.Wait()
	for _, e := range copyErrs {
		err.add(e)
	}

	dockerContainerRemovals.Go(func() {
		if e := host.Run("docker", "rm", "--force", "--volumes", dtf.task.D2GInfo.ContainerName); e != nil {
			log.Printf("WARNING: could not remove docker container %v: %v", dtf.task.D2GInfo.ContainerName, e)
		}
	})
}

func (ic *ImageCache) loadFromFile(stateFile string) {
	_, err := os.Stat(stateFile)
	if err != nil {
		log.Printf("[d2g] No %v file found, creating empty ImageCache", stateFile)
		*ic = ImageCache{}
		return
	}
	err = loadFromJSONFile(ic, stateFile)
	if err != nil {
		panic(err)
	}
}

func (dtf *D2GTaskFeature) evaluateCommandPlaceholders(imageID string, taskDir string) {
	videoDevice, _ := dtf.task.getVariable("TASKCLUSTER_VIDEO_DEVICE")
	dockerNetwork, _ := dtf.task.getVariable("TASKCLUSTER_DOCKER_NETWORK")
	proxyGateway, _ := dtf.task.getVariable("TASKCLUSTER_PROXY_GATEWAY")
	placeholders := strings.NewReplacer(
		"__D2G_IMAGE_ID__", imageID,
		"__TASK_DIR__", taskDir,
		"__TASKCLUSTER_VIDEO_DEVICE__", videoDevice,
		"__TASKCLUSTER_DOCKER_NETWORK__", dockerNetwork,
		"__TASKCLUSTER_PROXY_GATEWAY__", proxyGateway,
	)

	// Update commands in the payload so that
	// task.formatCommand() correctly logs out
	// the commands with placeholders replaced
	// before task execution
	for _, command := range dtf.task.Payload.Command {
		for i, arg := range command {
			command[i] = placeholders.Replace(arg)
		}
	}

	// Update commands that are actually executed
	for _, command := range dtf.task.Commands {
		for i, arg := range command.Args {
			command.Args[i] = placeholders.Replace(arg)
		}
	}
}

// hasDigest reports whether name is pinned by digest, e.g. name@sha256:...
func hasDigest(name string) bool {
	named, err := reference.ParseNormalizedNamed(name)
	if err != nil {
		return false
	}
	_, ok := named.(reference.Digested)
	return ok
}

// pinnedImageRef returns name@digest for the digest reported by docker pull
func pinnedImageRef(name string, pullOutput []string) (string, error) {
	for _, line := range pullOutput {
		if digest, found := strings.CutPrefix(line, "Digest: "); found {
			named, err := reference.ParseNormalizedNamed(name)
			if err != nil {
				return "", fmt.Errorf("[d2g] invalid docker image name %q: %w", name, err)
			}
			return reference.TrimNamed(named).String() + "@" + strings.TrimSpace(digest), nil
		}
	}
	return "", fmt.Errorf("[d2g] could not determine image digest from docker pull output:\n%s", strings.Join(pullOutput, "\n"))
}

// formatCommandError creates a detailed error message from command execution failure
// For cmd.Output(), out contains stdout and stderr may be in ExitError
// For cmd.CombinedOutput(), out contains both stdout and stderr combined
func formatCommandError(prefix string, err error, out []byte) error {
	errorMsg := fmt.Sprintf("%s: %v\n%v", prefix, err, string(out))
	if exitErr, ok := err.(*exec.ExitError); ok && len(exitErr.Stderr) > 0 {
		// This is from cmd.Output() where stderr is separate
		errorMsg = fmt.Sprintf("%s: %v\nstdout: %v\nstderr: %v", prefix, err, string(out), string(exitErr.Stderr))
	}
	return fmt.Errorf("%s", errorMsg)
}
