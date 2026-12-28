//go:generate go run ./gw-codegen file://schemas/insecure_posix.yml     generated_insecure_linux.go      insecure
//go:generate go run ./gw-codegen file://schemas/insecure_posix.yml     generated_insecure_darwin.go     insecure
//go:generate go run ./gw-codegen file://schemas/multiuser_posix.yml    generated_multiuser_darwin.go    multiuser
//go:generate go run ./gw-codegen file://schemas/multiuser_posix.yml    generated_multiuser_linux.go     multiuser
//go:generate go run ./gw-codegen file://schemas/multiuser_windows.yml  generated_multiuser_windows.go   multiuser

package main

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"time"

	"slices"

	docopt "github.com/docopt/docopt-go"
	"github.com/mcuadros/go-defaults"
	tcclient "github.com/taskcluster/taskcluster/v120/clients/client-go"
	"github.com/taskcluster/taskcluster/v120/clients/client-go/tcqueue"
	"github.com/taskcluster/taskcluster/v120/internal"
	"github.com/taskcluster/taskcluster/v120/internal/mocktc/tc"
	"github.com/taskcluster/taskcluster/v120/internal/scopes"
	"github.com/taskcluster/taskcluster/v120/tools/workerproto"
	"github.com/taskcluster/taskcluster/v120/workers/generic-worker/artifacts"
	"github.com/taskcluster/taskcluster/v120/workers/generic-worker/errorreport"
	"github.com/taskcluster/taskcluster/v120/workers/generic-worker/expose"
	"github.com/taskcluster/taskcluster/v120/workers/generic-worker/fileutil"
	"github.com/taskcluster/taskcluster/v120/workers/generic-worker/graceful"
	"github.com/taskcluster/taskcluster/v120/workers/generic-worker/gwconfig"
	"github.com/taskcluster/taskcluster/v120/workers/generic-worker/host"
	"github.com/taskcluster/taskcluster/v120/workers/generic-worker/process"
	gwruntime "github.com/taskcluster/taskcluster/v120/workers/generic-worker/runtime"
	"github.com/xeipuuv/gojsonschema"
)

var (
	withWorkerRunner = false
	// a horrible simple hack for testing reclaims
	reclaimEvery5Seconds = false
	// Current working directory of process
	cwd = CwdOrPanic()
	// Tasks resolved count file
	trcPath = filepath.Join(cwd, "tasks-resolved-count.txt")
	// workerReady becomes true when it is able to call queue.claimWork for the first time
	workerReady = false
	// taskContext is a global TaskContext used for:
	// 1. Tests - many tests access taskContext.TaskDir directly to build file paths
	// 2. Non-headless multiuser mode (capacity=1) - stores the single shared task context
	// 3. Capacity>1 - updated to the latest claimed task for test compatibility (tests read logs via LogText)
	// 4. Directory cleanup - used by purgeOldTasks to skip the current task's directory/user
	// Production code with capacity>1 uses per-task contexts stored in TaskRun.Context.
	// This global is initialized in platform-specific init() functions and by engineTestSetup() for tests.
	taskContext    = &TaskContext{}
	config         *gwconfig.Config
	serviceFactory tc.ServiceFactory
	configFile     *gwconfig.File
	features       []Feature

	logFileName = "live_backing.log"
	debugInfo   map[string]string

	version          = internal.Version
	revision         = "" // this is set during build with `-ldflags "-X main.revision=$(git rev-parse HEAD)"`
	workerStatusPath = filepath.Join(os.TempDir(), "worker-status.json")
)

func initialiseFeatures() (err error) {
	features = []Feature{
		&AbortFeature{},
		&BackingLogFeature{},
		&PayloadValidatorFeature{},
		&CommandGeneratorFeature{},
		&LiveLogFeature{},
		&TaskclusterProxyFeature{},
		&OSGroupsFeature{},
		&MountsFeature{},
		&ResourceMonitorFeature{},
		&InteractiveFeature{},
		&MetadataFeature{},
	}
	features = append(features, platformFeatures()...)
	features = append(
		features,
		&MaxRunTimeFeature{},
		&TaskTimerFeature{},
		&CommandExecutorFeature{},
	)
	return initialiseEnabledFeatures(features)
}

// initialiseEnabledFeatures calls Initialise on each enabled feature. Disabled
// features are never used, so they are not initialised.
func initialiseEnabledFeatures(features []Feature) error {
	for _, feature := range features {
		if !feature.IsEnabled() {
			log.Printf("Skipping initialisation of disabled feature %v", feature.Name())
			continue
		}
		log.Printf("Initialising feature %v...", feature.Name())
		err := feature.Initialise()
		if err != nil {
			log.Printf("FATAL: Initialisation of feature %v failed!", feature.Name())
			return err
		}
	}
	log.Print("All enabled features initialised.")
	return nil
}

func init() {
	InitialiseLogger()
}

// Entry point into the generic worker...
func main() {
	versionName := "generic-worker (" + engine + " engine) " + version
	if revision != "" {
		versionName += " [ revision: https://github.com/taskcluster/taskcluster/commits/" + revision + " ]"
	}
	arguments, err := docopt.ParseArgs(usage(versionName), nil, versionName)
	if err != nil {
		log.Println("Error parsing command line arguments!")
		panic(err)
	}

	switch {
	case arguments["show-payload-schema"]:
		fmt.Println(JSONSchema())
	case arguments["--short-version"]:
		fmt.Println(version)
	case arguments["status"]:
		statusBytes, err := os.ReadFile(workerStatusPath)
		if err != nil && !os.IsNotExist(err) {
			exitOnError(CANT_GET_WORKER_STATUS, err, "Error reading worker status file")
		}
		if statusBytes == nil {
			statusBytes, err = json.MarshalIndent(&WorkerStatus{CurrentTaskIDs: []string{}}, "", "  ")
			exitOnError(INTERNAL_ERROR, err, "Error marshalling worker status")
		}
		fmt.Println(string(statusBytes))

	case arguments["run"]:
		withWorkerRunner = arguments["--with-worker-runner"].(bool)
		if withWorkerRunner {
			// redirect stdio to the protocol pipe, if given; eventually this will
			// include worker-runner protocol traffic, but for the moment it simply
			// provides a way to channel generic-worker logging to worker-runner
			if protocolPipe, ok := arguments["--worker-runner-protocol-pipe"].(string); ok && protocolPipe != "" {
				// Connect to input pipe (client->server) for writing
				inputPipeName := protocolPipe + "-input"
				fw, err := os.OpenFile(inputPipeName, os.O_WRONLY, 0)
				exitOnError(CANT_CONNECT_PROTOCOL_PIPE, err, "Cannot connect to input pipe %s: %s", inputPipeName, err)

				// Connect to output pipe (server->client) for reading
				outputPipeName := protocolPipe + "-output"
				fr, err := os.OpenFile(outputPipeName, os.O_RDONLY, 0)
				exitOnError(CANT_CONNECT_PROTOCOL_PIPE, err, "Cannot connect to output pipe %s: %s", outputPipeName, err)

				os.Stdin = fr  // Read from output pipe (server->client)
				os.Stdout = fw // Write to input pipe (client->server)
				os.Stderr = fw // Write to input pipe (client->server)
			}
		}

		serviceFactory = &tc.ClientFactory{}
		initializeWorkerRunnerProtocol(os.Stdin, os.Stdout, withWorkerRunner)

		configFileAbs, err := filepath.Abs(arguments["--config"].(string))
		exitOnError(CANT_LOAD_CONFIG, err, "Cannot determine absolute path location for generic-worker config file '%v'", arguments["--config"])

		configFile = &gwconfig.File{
			Path: configFileAbs,
		}
		err = loadConfig(configFile)
		exitOnError(CANT_LOAD_CONFIG, err, "Error loading configuration")

		// Config known to be loaded successfully at this point...

		// * If running tasks as dedicated OS users, we should take ownership
		//   of generic-worker config file, and block access to task users, so
		//   that tasks can't read from or write to it.
		// * If running tasks under the same user account as the generic-worker
		//   process, then we can't avoid that tasks can read the config file,
		//   we can just hope that the config file is at least not writable by
		//   the current user. In this case we won't change file permissions.
		secure(configFile.Path)

		shutdownWorker := func(reason string) {
			// If running with worker-runner, send shutdown message so it can
			// unregister the worker before shutting down. Otherwise, shut down directly.
			if WorkerRunnerProtocol.Capable("shutdown") {
				WorkerRunnerProtocol.Send(workerproto.Message{
					Type: "shutdown",
				})
			} else {
				host.ImmediateShutdown(reason)
			}
		}

		exitCode := RunWorker()
		log.Printf("Exiting worker with exit code %v", exitCode)
		switch exitCode {
		case REBOOT_REQUIRED:
			logEvent("instanceReboot", nil, time.Now())
			if !config.DisableReboots {
				host.ImmediateReboot()
			}
		case IDLE_TIMEOUT:
			logEvent("instanceShutdown", nil, time.Now())
			if config.ShutdownMachineOnIdle {
				shutdownWorker("generic-worker idle timeout")
			}
		case INTERNAL_ERROR:
			logEvent("instanceShutdown", nil, time.Now())
			if config.ShutdownMachineOnInternalError {
				shutdownWorker("generic-worker internal error")
			}
		case WORKER_MANAGER_SHUTDOWN:
			logEvent("instanceShutdown", nil, time.Now())
			shutdownWorker("worker manager requested termination")
		case WORKER_SHUTDOWN:
			if managedByWorkerManager() {
				logEvent("instanceShutdown", nil, time.Now())
				shutdownWorker("graceful termination")
			}
		}
		os.Exit(int(exitCode))
	case arguments["install"]:
		// platform specific...
		err := install(arguments)
		exitOnError(CANT_INSTALL_GENERIC_WORKER, err, "Error installing generic worker")
	case arguments["new-ed25519-keypair"]:
		err := generateEd25519Keypair(arguments["--file"].(string))
		exitOnError(CANT_CREATE_ED25519_KEYPAIR, err, "Error generating ed25519 keypair %v for worker", arguments["--file"].(string))
	case arguments["new-keypairs"]:
		err := generateKeypairs(arguments["--dir"].(string), os.Stdout)
		exitOnError(CANT_CREATE_KEYPAIRS, err, "Error generating keypairs in %v for worker", arguments["--dir"].(string))
	case arguments["cat-file"]:
		err := fileutil.CatFile(arguments["--cat-file"].(string), os.Stdout)
		exitOnError(CANT_CAT_FILE, err, "Error writing file %v to stdout", arguments["--cat-file"].(string))
	case arguments["lookpath"]:
		err := lookPath(os.Stdin, os.Stdout)
		exitOnError(CANT_LOOK_UP_PROGRAM, err, "Error looking up program")
	case arguments["create-file"]:
		_, err := fileutil.CreateFile(arguments["--root"].(string), arguments["--create-file"].(string))
		exitOnError(CANT_CREATE_FILE, err, "Error creating file %v", arguments["--create-file"].(string))
	case arguments["create-dir"]:
		err := fileutil.CreateDir(arguments["--root"].(string), arguments["--create-dir"].(string))
		exitOnError(CANT_CREATE_DIRECTORY, err, "Error creating directory %v", arguments["--create-dir"].(string))
	case arguments["unarchive"]:
		err := fileutil.Unarchive(arguments["--archive-src"].(string), arguments["--root"].(string), arguments["--archive-dst"].(string), arguments["--archive-fmt"].(string))
		exitOnError(CANT_UNARCHIVE, err, "Error unarchiving %v to %v", arguments["--archive-src"].(string), arguments["--archive-dst"].(string))
	default:
		// platform specific...
		os.Exit(int(platformTargets(arguments)))
	}
}

func loadConfig(configFile *gwconfig.File) error {
	var err error

	// first assign defaults

	// TODO: would be better to have a json schema, and also define defaults in
	// only one place if possible (defaults also declared in `usage`)
	config = &gwconfig.Config{
		PublicEngineConfig:             *gwconfig.DefaultPublicEngineConfig(),
		PublicPlatformConfig:           *gwconfig.DefaultPublicPlatformConfig(),
		AllowedHighMemoryDurationSecs:  5,
		CachesDir:                      "caches",
		Capacity:                       1,
		CleanUpTaskDirs:                true,
		DisableOOMProtection:           false,
		DisableReboots:                 false,
		DownloadsDir:                   "downloads",
		EnableChainOfTrust:             true,
		EnableInteractive:              true,
		EnableLiveLog:                  true,
		EnableMetadata:                 true,
		EnableMounts:                   true,
		EnableOSGroups:                 true,
		EnableResourceMonitor:          true,
		EnableTaskclusterProxy:         true,
		IdleTimeoutSecs:                0,
		InteractivePort:                53654,
		LiveLogExecutable:              "livelog",
		LiveLogPortBase:                60098,
		MaxMemoryUsagePercent:          90,
		MaxTaskRunTime:                 86400,     // 86400s is 24 hours
		MinAvailableMemoryBytes:        524288000, // 500 MiB
		NumberOfTasksToRun:             0,
		ProvisionerID:                  "test-provisioner",
		RequiredDiskSpaceMegabytes:     10240,
		ReservedArtifactsDir:           "reservedArtifacts",
		RootURL:                        "",
		RunAfterUserCreation:           "",
		SentryProject:                  "generic-worker",
		ShutdownMachineOnIdle:          false,
		ShutdownMachineOnInternalError: false,
		TaskclusterProxyExecutable:     "taskcluster-proxy",
		TaskclusterProxyPort:           80,
		TasksDir:                       defaultTasksDir(),
		WorkerGroup:                    "test-worker-group",
		WorkerLocation:                 "",
		WorkerTypeMetadata:             map[string]any{},
	}

	// apply values from config file
	err = configFile.UpdateConfig(config)
	if err != nil {
		return err
	}

	// Add useful worker config to worker metadata
	gwMetadata := map[string]any{
		"go-arch":    runtime.GOARCH,
		"go-os":      runtime.GOOS,
		"go-version": runtime.Version(),
		"release":    "https://github.com/taskcluster/taskcluster/releases/tag/v" + version,
		"version":    version,
		"engine":     engine,
	}
	if revision != "" {
		gwMetadata["revision"] = revision
		gwMetadata["source"] = "https://github.com/taskcluster/taskcluster/commits/" + revision
	}
	config.WorkerTypeMetadata["generic-worker"] = gwMetadata
	debugInfo = map[string]string{
		"GOARCH":          runtime.GOARCH,
		"GOOS":            runtime.GOOS,
		"cleanUpTaskDirs": strconv.FormatBool(config.CleanUpTaskDirs),
		"engine":          engine,
		"gwRevision":      revision,
		"gwVersion":       version,
		"instanceType":    config.InstanceType,
		"provisionerId":   config.ProvisionerID,
		"rootURL":         config.RootURL,
		"workerGroup":     config.WorkerGroup,
		"workerId":        config.WorkerID,
		"workerType":      config.WorkerType,
	}
	addEngineDebugInfo(debugInfo, config)
	addEngineMetadata(gwMetadata, config)
	return nil
}

var exposer expose.Exposer

func setupExposer() (err error) {
	if config.WSTAudience != "" && config.WSTServerURL != "" {
		authClientFactory := func() tc.Auth {
			return serviceFactory.Auth(config.Credentials(), config.RootURL)
		}
		exposer, err = expose.NewWST(
			config.WSTServerURL,
			config.WSTAudience,
			config.WorkerGroup,
			config.WorkerID,
			authClientFactory,
		)
	} else {
		exposer, err = expose.NewLocal(config.PublicIP, config.LiveLogExposePort)
	}
	return err
}

func ReadTasksResolvedFile() uint {
	b, err := os.ReadFile(trcPath)
	if err != nil {
		log.Printf("could not open %q: %s (ignored)", trcPath, err)
		return 0
	}
	i, err := strconv.Atoi(string(b))
	if err != nil {
		// treat an invalid (usually empty) file as nonexistent
		log.Printf("could not parse content of %q: %s (ignored)", trcPath, err)
		return 0
	}
	return uint(i)
}

// Also called from tests, so avoid panic in this function since this could
// cause tests to silently pass - instead require error handling.
func UpdateTasksResolvedFile(t uint) error {
	err := os.WriteFile(trcPath, []byte(strconv.Itoa(int(t))), 0777)
	if err != nil {
		return err
	}
	return fileutil.SecureFiles(trcPath)
}

// workerBroken is set when the worker can no longer be trusted to run tasks,
// e.g. it couldn't upload a reserved artifact's content, or a task panicked.
// The worker then stops claiming tasks, and exits with INTERNAL_ERROR once its
// running tasks finish.
var workerBroken atomic.Bool

// HandleCrash reports a crash in worker logs and reports the crash to sentry
// if it has valid credentials and a valid sentry project. The argument r is
// the object returned by the recover call, thrown by the panic call that
// caused the worker crash.
func HandleCrash(r any) {
	log.Print(string(debug.Stack()))
	log.Print(" *********** PANIC occurred! *********** ")
	log.Printf("%v", r)
	if WorkerRunnerProtocol != nil {
		errorreport.Send(WorkerRunnerProtocol, r, debugInfo)
	}
	reportToSentry(r)
}

// We need this at package initialisation for tests, so no choice but to panic
// if we can't fetch it - so no reporting to sentry
func CwdOrPanic() string {
	cwd, err := os.Getwd()
	if err != nil {
		panic(err)
	}
	return cwd
}

func RunWorker() (exitCode ExitCode) {
	workerBroken.Store(false)
	// Deferred first, so it runs last, after any crash has been handled.
	defer waitForBackgroundReports(time.Minute)
	defer func() {
		if r := recover(); r != nil {
			HandleCrash(r)
			exitCode = INTERNAL_ERROR
		}
	}()

	exitOnError(INVALID_CONFIG, config.Validate(), "Invalid config")
	exitOnError(INVALID_CONFIG, validateEngineConfig(), "Invalid engine config")
	engineInit()

	// Ensure tasks directory exists (needed for disk space checks, etc.)
	err := os.MkdirAll(config.TasksDir, 0755)
	if err != nil {
		log.Printf("Failed to create tasks directory %s: %v", config.TasksDir, err)
		return INTERNAL_ERROR
	}
	if err := ensureReservedArtifactsDir(); err != nil {
		log.Printf("%v", err)
		return INTERNAL_ERROR
	}

	// This *DOESN'T* output secret fields, so is SAFE
	log.Printf("Config: %v", config)
	log.Printf("Detected %s platform", runtime.GOOS)
	log.Printf("Detected %s engine", engine)
	if bootTime, err := host.BootTime(); err == nil {
		logEvent("instanceBoot", nil, bootTime)
	}
	log.Printf("Working directory: %q", cwd)
	log.Printf("Tasks resolved count file: %q", trcPath)

	err = setupExposer()
	if err != nil {
		log.Printf("Could not initialize exposer: %v", err)
		return INTERNAL_ERROR
	}

	// number of tasks resolved since worker first ran
	// stored in a json file, since we may reboot between tasks etc
	tasksResolved := ReadTasksResolvedFile()
	// use a pointer to the value, to make sure it is resolved at defer-time, not now
	defer func(t *uint) {
		err := UpdateTasksResolvedFile(*t)
		if err != nil {
			panic(err)
		}
	}(&tasksResolved)

	err = initialiseFeatures()
	if err != nil {
		return featureInitFailure(err)
	}

	// loop, claiming and running tasks!
	lastActive := time.Now()
	// use zero value, to be sure that a check is made before first task runs
	lastReportedNoTasks := time.Now()

	sigTerm := make(chan os.Signal, 1)
	signal.Notify(sigTerm, syscall.SIGTERM)
	go func() {
		<-sigTerm
		log.Println("Received SIGTERM, initiating graceful termination")
		graceful.Terminate(false)
	}()

	sigInterrupt := make(chan os.Signal, 1)
	signal.Notify(sigInterrupt, os.Interrupt)

	// Create TaskManager for concurrent task execution
	taskManager := NewTaskManager(config.Capacity)
	log.Printf("Worker capacity: %d", config.Capacity)

	// Create PortManager for dynamic port allocation
	portManager := NewPortManager(&config.PublicConfig)

	// Channel for task completion notifications
	taskCompleteChan := make(chan taskCompletionResult, config.Capacity)

	// Prepare task environment (may require reboot for non-headless multiuser)
	if prepareTaskEnvironment() {
		return REBOOT_REQUIRED
	}

	// Warn after any setup reboot, and only before the first task, so
	// workers that reboot between tasks warn just once.
	if tasksResolved == 0 {
		warnIfIdleTimeoutIgnored()
	}

	// Initial cleanup of old task directories
	purgeOldTasks(taskManager.RunningTaskDirNames()...)

	// processCompletion applies a completion and reports what the main loop
	// should do next. Bookkeeping is in recordCompletion so drainUntilIdle
	// uses the same path.
	type completionAction int
	const (
		completionContinue completionAction = iota
		completionWorkerShutdown
		completionWorkerManagerShutdown
		completionTasksComplete
		completionRebootRequired
		completionWorkerBroken
	)
	recordCompletion := func(result taskCompletionResult) {
		taskManager.RemoveTask(result.taskID, result.runID)
		tasksResolved++
		lastActive = time.Now()
	}
	drainUntilIdle := func() {
		for !taskManager.IsIdle() {
			recordCompletion(<-taskCompleteChan)
		}
	}
	processCompletion := func(result taskCompletionResult) completionAction {
		recordCompletion(result)

		if result.workerShutdown {
			log.Printf("Task %s requested worker shutdown, aborting other tasks...", result.taskID)
			graceful.Terminate(false) // Abort other tasks immediately
			drainUntilIdle()
			return completionWorkerShutdown
		}

		if workerBroken.Load() {
			log.Printf("Worker is broken, waiting for %d running tasks to finish before exiting...", taskManager.TaskCount())
			drainUntilIdle()
			return completionWorkerBroken
		}

		// remainingTasks will be -ve, if config.NumberOfTasksToRun is not set (=0)
		remainingTasks := int(config.NumberOfTasksToRun - tasksResolved)
		remainingTaskCountText := ""
		if remainingTasks > 0 {
			remainingTaskCountText = fmt.Sprintf(" (will exit after resolving %v more)", remainingTasks)
		}
		log.Printf("Resolved %v tasks in total so far%v.", tasksResolved, remainingTaskCountText)
		if remainingTasks == 0 {
			log.Printf("Completed all task(s) (number of tasks to run = %v)", config.NumberOfTasksToRun)
			drainUntilIdle()
			if checkWhetherToTerminate() {
				return completionWorkerManagerShutdown
			}
			return completionTasksComplete
		}
		// In non-headless multiuser mode with capacity=1, reboot between tasks
		if rebootBetweenTasks() {
			return completionRebootRequired
		}
		return completionContinue
	}

	// processCompletionAction translates an action into the matching
	// worker exit code. Returns ok=false when the action means "keep
	// running" so the caller can fall through.
	processCompletionAction := func(action completionAction) (ExitCode, bool) {
		switch action {
		case completionWorkerShutdown:
			return WORKER_SHUTDOWN, true
		case completionWorkerManagerShutdown:
			return WORKER_MANAGER_SHUTDOWN, true
		case completionTasksComplete:
			return TASKS_COMPLETE, true
		case completionRebootRequired:
			return REBOOT_REQUIRED, true
		case completionWorkerBroken:
			return INTERNAL_ERROR, true
		}
		return 0, false
	}

	processedCompletion := false

mainLoop:
	for {
		// Process any completed tasks
		for {
			select {
			case result := <-taskCompleteChan:
				processedCompletion = true
				if exit, done := processCompletionAction(processCompletion(result)); done {
					return exit
				}
			default:
				goto doneProcessingCompletions
			}
		}
	doneProcessingCompletions:
		if processedCompletion {
			processedCompletion = false
			purgeOldTasks(taskManager.RunningTaskDirNames()...)
		}

		// Also checked here, so that the worker stops claiming tasks as soon
		// as a running task marks it as broken.
		if workerBroken.Load() {
			log.Printf("Worker is broken, waiting for %d running tasks to finish before exiting...", taskManager.TaskCount())
			drainUntilIdle()
			return INTERNAL_ERROR
		}

		if checkWhetherToTerminate() {
			drainUntilIdle()
			return WORKER_MANAGER_SHUTDOWN
		}

		if graceful.TerminationRequested() {
			log.Printf("Graceful termination requested, waiting for %d running tasks...", taskManager.TaskCount())
			drainUntilIdle()
			return WORKER_SHUTDOWN
		}

		// Calculate available capacity
		availableCapacity := taskManager.AvailableCapacity()
		claimCount := availableCapacity
		if config.NumberOfTasksToRun > 0 {
			// Account for tasks already running so we don't exceed NumberOfTasksToRun.
			alreadyStarted := tasksResolved + taskManager.TaskCount()
			if alreadyStarted >= config.NumberOfTasksToRun {
				claimCount = 0
			} else {
				remainingToStart := config.NumberOfTasksToRun - alreadyStarted
				if remainingToStart < claimCount {
					claimCount = remainingToStart
				}
			}
		}

		canClaimTask := claimCount > 0

		// Ensure there is enough disk space *before* claiming a task.
		if canClaimTask {
			// Pass tasksRunning so docker prune is skipped when tasks may
			// have loaded images that are not yet running in a container.
			tasksRunning := !taskManager.IsIdle()
			err := garbageCollection(tasksRunning)
			if err != nil {
				if !tasksRunning {
					// If we're not running any task and have no way to claim
					// one, something is wrong, panic
					panic(err)
				}

				log.Printf("Not claiming any task: %v", err)
				canClaimTask = false
			}
		}

		// Make sure at least 5 seconds pass between tcqueue.ClaimWork API
		// calls. Only back off if we could actually claim a task during that
		// cycle.
		var claimBackoff <-chan time.Time
		if canClaimTask || taskManager.IsIdle() {
			claimBackoff = time.NewTimer(time.Second * 5).C
		} else {
			log.Printf("Waiting for one of %v running tasks to complete before claiming again", taskManager.TaskCount())
		}

		if canClaimTask {
			// Unified task execution: always use per-task context regardless of capacity
			tasks := ClaimWork(claimCount)
			for _, task := range tasks {
				// Create per-task context
				// Random rather than derived from the taskId, since task
				// submitters choose taskIds and could pick two that collide.
				// 20 chars, the Windows username limit.
				taskDirName := "task_" + strings.ToLower(rand.Text()[:15])
				ctx := CreateTaskContext(taskDirName)
				if ctx.User != nil {
					log.Printf("Task %s/%d using task directory %s and user %s", task.TaskID, task.RunID, ctx.TaskDir, ctx.User.Name)
				} else {
					log.Printf("Task %s/%d using task directory %s", task.TaskID, task.RunID, ctx.TaskDir)
				}
				task.Context = ctx
				if runningTests && config.Capacity == 1 {
					// Update global taskContext for test compatibility (tests read logs via LogText).
					// Only safe when capacity=1; with capacity>1 concurrent goroutines
					// would race on this global.
					taskContext = ctx
				}

				// cleanupTaskSetup removes the task directory, releases
				// platform resources, and (in headless multiuser) deletes
				// the per-task OS user on early error paths before the
				// task goroutine is launched. Defined before the gwDir
				// MkdirAll so a failure there doesn't leak the user
				// account or task directory.
				cleanupTaskSetup := func(pd *process.PlatformData) {
					if pd != nil {
						if releaseErr := pd.ReleaseResources(); releaseErr != nil {
							log.Printf("ERROR releasing platform resources for task %s: %v", task.TaskID, releaseErr)
						}
					}
					if removeErr := os.RemoveAll(ctx.TaskDir); removeErr != nil {
						log.Printf("ERROR removing task directory %s: %v", ctx.TaskDir, removeErr)
					}
					removeReservedArtifactsDir(ctx)
					deleteTaskUserOnCleanup(ctx)
				}

				ctx.ReservedArtifactsDir, err = createTaskReservedArtifactsDir()
				if err != nil {
					log.Printf("ERROR creating reserved artifacts dir for task %s: %v", task.TaskID, err)
					_ = task.StatusManager.ReportException(internalError)
					cleanupTaskSetup(nil)
					taskCompleteChan <- taskCompletionResult{taskID: task.TaskID, runID: task.RunID}
					continue
				}
				log.Printf("Created dir: %v", ctx.ReservedArtifactsDir)

				// Get platform data for this task's context
				pd, err := platformDataForTaskContext(ctx)
				if err != nil {
					log.Printf("ERROR getting platform data for %s: %v", task.TaskID, err)
					_ = task.StatusManager.ReportException(internalError)
					cleanupTaskSetup(nil)
					taskCompleteChan <- taskCompletionResult{taskID: task.TaskID, runID: task.RunID}
					continue
				}
				task.pd = pd

				err = validateGenericWorkerBinary(pd, ctx.TaskDir)
				if err != nil {
					log.Printf("Invalid generic-worker binary for task %s: %v", task.TaskID, err)
					_ = task.StatusManager.ReportException(internalError)
					cleanupTaskSetup(pd)
					taskCompleteChan <- taskCompletionResult{taskID: task.TaskID, runID: task.RunID}
					continue
				}

				// Allocate ports for this task
				allocatedPorts, err := portManager.AllocatePorts(task.TaskID, task.RunID)
				if err != nil {
					log.Printf("ERROR allocating ports for task %s: %v", task.TaskID, err)
					_ = task.StatusManager.ReportException(internalError)
					cleanupTaskSetup(pd)
					taskCompleteChan <- taskCompletionResult{taskID: task.TaskID, runID: task.RunID}
					continue
				}
				task.AllocatedPorts = allocatedPorts
				log.Printf("Task %s allocated ports: LiveLog(PUT/GET)=%d/%d, Interactive=%d, TaskclusterProxy=%d",
					task.TaskID,
					allocatedPorts[PortIndexLiveLogPUT], allocatedPorts[PortIndexLiveLogGET],
					allocatedPorts[PortIndexInteractive], allocatedPorts[PortIndexTaskclusterProxy])

				logEvent("taskQueued", task, time.Time(task.Definition.Created))
				logEvent("taskStart", task, time.Now())

				taskManager.AddTask(task)

				go func(t *TaskRun) {
					var errors *ExecutionErrors
					defer func() {
						if r := recover(); r != nil {
							log.Printf("PANIC in task %s goroutine: %v", t.TaskID, r)
							t.Error(fmt.Sprintf("Internal worker error (panic): %v", r))
							HandleCrash(r)
							workerBroken.Store(true)
						}
						if config.CleanUpTaskDirs {
							removeReservedArtifactsDir(t.GetContext())
						}
						portManager.ReleasePorts(t.TaskID, t.RunID)
						workerShutdown := errors != nil && errors.WorkerShutdown()
						taskCompleteChan <- taskCompletionResult{
							taskID:         t.TaskID,
							runID:          t.RunID,
							workerShutdown: workerShutdown,
						}
					}()

					errors = t.Run()

					logEvent("taskFinish", t, time.Now())
					if errors.Occurred() {
						log.Printf("ERROR(s) encountered for task %s: %v", t.TaskID, errors)
						t.Error(errors.Error())
					}
					err := t.ReleaseResources()
					if err != nil {
						log.Printf("ERROR: releasing resources for task %s: %v", t.TaskID, err)
					}
				}(task)

				lastActive = time.Now()
			}
		}

		// Check idle timeout only when no tasks are running
		if taskManager.IsIdle() {
			// Round(0) forces wall time calculation instead of monotonic time in case machine slept etc
			idleTime := time.Now().Round(0).Sub(lastActive)
			remainingIdleTimeText := ""
			if config.IdleTimeoutSecs > 0 {
				remainingIdleTimeText = fmt.Sprintf(" (will exit if no task claimed in %v)", time.Second*time.Duration(config.IdleTimeoutSecs)-idleTime)
				if idleTime.Seconds() > float64(config.IdleTimeoutSecs) {
					if !managedByWorkerManager() || checkWhetherToTerminate() {
						purgeOldTasks(taskManager.RunningTaskDirNames()...)
						log.Printf("Worker idle for idleShutdownTimeoutSecs seconds (%v)", idleTime)
						return IDLE_TIMEOUT
					}
					// Worker Manager says don't terminate - reset idle timer
					log.Printf("Idle timeout reached but Worker Manager says not to terminate. Resetting idle timer.")
					lastActive = time.Now()
				}
			}
			// Let's not be over-verbose in logs - has cost implications,
			// so report only once per minute that no task was claimed, not every second.
			// Round(0) forces wall time calculation instead of monotonic time in case machine slept etc
			if time.Now().Round(0).Sub(lastReportedNoTasks) > 1*time.Minute {
				lastReportedNoTasks = time.Now()
				// remainingTasks will be -ve, if config.NumberOfTasksToRun is not set (=0)
				remainingTaskCountText := ""
				if config.NumberOfTasksToRun > 0 {
					if remainingTasks := int(config.NumberOfTasksToRun - tasksResolved); remainingTasks >= 0 {
						remainingTaskCountText = fmt.Sprintf(" %v more tasks to run before exiting.", remainingTasks)
					}
				}
				log.Printf("No task claimed. Idle for %v%v.%v", idleTime, remainingIdleTimeText, remainingTaskCountText)
			}
		}

		// To avoid hammering queue, make sure there is at least 5 seconds
		// between consecutive requests. Note we do this even if a task ran,
		// since a task could complete in less than that amount of time.
		// However, if a task completes, we should process it immediately.
		// claimBackoff is nil when there is nothing to claim until a running
		// task finishes, in which case this blocks until one does.
		select {
		case <-claimBackoff:
		case result := <-taskCompleteChan:
			// Process the completion in-place, then loop back to the
			// top to drain any siblings and run the post-completion
			// purge. This used to re-put the result on the channel
			// and rely on the top-of-loop drain to pick it up — that
			// pattern was sensitive to the chan buffer size and
			// goroutine count invariants.
			processedCompletion = true
			if exit, done := processCompletionAction(processCompletion(result)); done {
				return exit
			}
			continue mainLoop
		case <-sigInterrupt:
			log.Printf("Interrupt received, signaling %d running tasks...", taskManager.TaskCount())
			graceful.Terminate(true)
			drainUntilIdle()
			return WORKER_STOPPED
		}
	}
}

// taskCompletionResult holds the result of a completed task
type taskCompletionResult struct {
	taskID         string
	runID          uint
	workerShutdown bool
}

// managedByWorkerManager reports whether Worker Manager decides when this
// worker should terminate. Worker-runner only supports the
// should-worker-terminate capability for providers where it does.
func managedByWorkerManager() bool {
	return withWorkerRunner && WorkerRunnerProtocol.Capable("should-worker-terminate")
}

// warnIfIdleTimeoutIgnored logs a warning if idleTimeoutSecs is set, since it
// has no effect when Worker Manager decides termination. It is only logged,
// not reported as a worker pool error, since Worker Manager counts those
// against the launch config.
func warnIfIdleTimeoutIgnored() {
	if config.IdleTimeoutSecs == 0 || !managedByWorkerManager() {
		return
	}
	log.Printf(
		"WARNING: idleTimeoutSecs is set to %d but has no effect, since Worker Manager decides when this worker terminates. "+
			"Remove idleTimeoutSecs from the worker config. "+
			"To keep workers running when there are few tasks, set the worker pool's minCapacity instead. "+
			"See https://docs.taskcluster.net/docs/reference/core/worker-manager/worker-interaction#worker-termination",
		config.IdleTimeoutSecs,
	)
}

func checkWhetherToTerminate() bool {
	if managedByWorkerManager() {
		workerManager := serviceFactory.WorkerManager(config.Credentials(), config.RootURL)
		swtr, err := workerManager.ShouldWorkerTerminate(config.ProvisionerID+"/"+config.WorkerType, config.WorkerGroup, config.WorkerID)
		if err != nil {
			log.Printf("WARNING: could not determine whether I need to terminate: %v", err)
		} else {
			if swtr.Terminate {
				log.Print("Terminating, since Worker Manager told me to")
			} else {
				log.Print("Not terminating, worker manager loves me")
			}
		}
		return swtr.Terminate
	}
	log.Print("Not running with Worker Manager, not checking whether I need to terminate")
	return false
}

// ClaimWork queries the Queue to find tasks. The count parameter specifies
// how many tasks to request (up to available capacity).
func ClaimWork(count uint) []*TaskRun {
	if count < 1 {
		return nil
	}
	// only log workerReady the first time queue.claimWork is called
	if !workerReady {
		workerReady = true
		logEvent("workerReady", nil, time.Now())
	}
	req := &tcqueue.ClaimWorkRequest{
		Tasks:       int64(count),
		WorkerGroup: config.WorkerGroup,
		WorkerID:    config.WorkerID,
	}

	// Store local clock time when claiming, rather than queue's claim time, to
	// avoid problems with clock skew.
	localClaimTime := time.Now()
	queue := serviceFactory.Queue(config.Credentials(), config.RootURL)
	resp, err := queue.ClaimWork(fmt.Sprintf("%s/%s", config.ProvisionerID, config.WorkerType), req)
	if err != nil {
		log.Printf("Could not claim work. %v", err)
		return nil
	}

	if len(resp.Tasks) == 0 {
		return nil
	}

	tasks := make([]*TaskRun, 0, len(resp.Tasks))
	for _, taskResponse := range resp.Tasks {
		log.Printf("Task found: %s", taskResponse.Status.TaskID)
		taskQueue := serviceFactory.Queue(
			&tcclient.Credentials{
				ClientID:    taskResponse.Credentials.ClientID,
				AccessToken: taskResponse.Credentials.AccessToken,
				Certificate: taskResponse.Credentials.Certificate,
			},
			config.RootURL,
		)
		task := &TaskRun{
			TaskID:            taskResponse.Status.TaskID,
			RunID:             uint(taskResponse.RunID),
			TaskGroupID:       taskResponse.Status.TaskGroupID,
			Status:            claimed,
			Definition:        taskResponse.Task,
			Queue:             taskQueue,
			TaskClaimResponse: tcqueue.TaskClaimResponse(taskResponse),
			Artifacts:         map[string]artifacts.TaskArtifact{},
			featureArtifacts:  map[string]string{},
			LocalClaimTime:    localClaimTime,
		}
		defaults.SetDefaults(&task.Payload)
		task.StatusManager = NewTaskStatusManager(task)
		tasks = append(tasks, task)
	}
	return tasks
}

func (task *TaskRun) validateJSON(input []byte, schema string) *CommandExecutionError {
	// Parse the JSON schema
	schemaLoader := gojsonschema.NewStringLoader(schema)
	documentLoader := gojsonschema.NewBytesLoader(input)

	// Perform the validation
	result, err := gojsonschema.Validate(schemaLoader, documentLoader)
	if err != nil {
		return MalformedPayloadError(err)
	}

	// Check if the validation failed
	if result.Valid() {
		return nil
	}

	task.Errorf("Task payload for this worker type must conform to the following jsonschema:\n%s", schema)
	task.Error("TASK FAIL since the task payload is invalid. See errors:")
	for _, desc := range result.Errors() {
		task.Errorf("- %s", desc)
	}
	// Dealing with Invalid Task Payloads
	// ----------------------------------
	// If the task payload is malformed or invalid, keep in mind that the
	// queue doesn't validate the contents of the `task.payload` property,
	// the worker may resolve the current run by reporting an exception.
	// When reporting an exception, using `tcqueue.ReportException` the
	// worker should give a `reason`. If the worker is unable execute the
	// task specific payload/code/logic, it should report exception with
	// the reason `malformed-payload`.
	//
	// This can also be used if an external resource that is referenced in
	// a declarative nature doesn't exist. Generally, it should be used if
	// we can be certain that another run of the task will have the same
	// result. This differs from `tcqueue.ReportFailed` in the sense that we
	// report a failure if the task specific code failed.
	//
	// Most tasks includes a lot of declarative steps, such as poll a
	// docker image, create cache folder, decrypt encrypted environment
	// variables, set environment variables and etc. Clearly, if decryption
	// of environment variables fail, there is no reason to retry the task.
	// Nor can it be said that the task failed, because the error wasn't
	// caused by execution of Turing complete code.
	//
	// If however, we run some executable code referenced in `task.payload`
	// and the code crashes or exists non-zero, then the task is said to be
	// failed. The difference is whether or not the unexpected behavior
	// happened before or after the execution of task specific Turing
	// complete code.
	return MalformedPayloadError(fmt.Errorf("validation of payload failed for task %v", task.TaskID))
}

// validateGenericWorkerBinary runs `generic-worker --version` as the
// task user to ensure that the binary is readable and executable before
// the worker claims any tasks. This is useful to test that the task user
// has permissions to run generic-worker subcommands, which are used
// internally during the artifact upload process. The version string
// is not returned, since it is not needed. A non-nil error is returned
// if the `generic-worker --version` command cannot be run successfully.
func validateGenericWorkerBinary(pd *process.PlatformData, taskDir string) error {
	cmd, err := gwVersion(pd, taskDir)
	if err != nil {
		panic(fmt.Errorf("could not create command to determine generic-worker binary version: %v", err))
	}

	result := cmd.Execute()
	if !result.Succeeded() {
		return fmt.Errorf("generic-worker binary is not readable and executable by task user: %v", result)
	}

	return nil
}

// CommandExecutionError wraps error Cause which has occurred during task
// execution, which should result in the task being resolved as
// TaskStatus/Reason (e.g. exception/malformed-payload)
type CommandExecutionError struct {
	TaskStatus TaskStatus
	Cause      error
	Reason     TaskUpdateReason
}

func executionError(reason TaskUpdateReason, status TaskStatus, err error) *CommandExecutionError {
	if err == nil {
		return nil
	}
	return &CommandExecutionError{
		Cause:      err,
		Reason:     reason,
		TaskStatus: status,
	}
}

// task exception/resource-unavailable error, caused by underlying error err
func ResourceUnavailable(err error) *CommandExecutionError {
	return executionError(resourceUnavailable, errored, err)
}

// task exception/malformed-payload error, caused by underlying error err
func MalformedPayloadError(err error) *CommandExecutionError {
	return executionError(malformedPayload, errored, err)
}

// task failure, caused by underlying error err
func Failure(err error) *CommandExecutionError {
	return executionError("", failed, err)
}

func (task *TaskRun) Infof(format string, v ...any) {
	task.Info(fmt.Sprintf(format, v...))
}

func (task *TaskRun) Warnf(format string, v ...any) {
	task.Warn(fmt.Sprintf(format, v...))
}

func (task *TaskRun) Errorf(format string, v ...any) {
	task.Error(fmt.Sprintf(format, v...))
}

func (task *TaskRun) Info(message string) {
	now := tcclient.Time(time.Now()).String()
	task.Log("[taskcluster "+now+"] ", message)
}

func (task *TaskRun) Warn(message string) {
	now := tcclient.Time(time.Now()).String()
	task.Log("[taskcluster:warn "+now+"] ", message)
}

func (task *TaskRun) Error(message string) {
	task.Log("[taskcluster:error] ", message)
}

// Log lines like:
//
//	[taskcluster 2017-01-25T23:31:13.787Z] Hey, hey, we're The Monkees.
func (task *TaskRun) Log(prefix, message string) {
	task.logMux.Lock()
	defer task.logMux.Unlock()
	if task.logWriter != nil {
		for line := range strings.SplitSeq(message, "\n") {
			_, _ = task.logWriter.Write([]byte(prefix + line + "\n"))
		}
	} else {
		log.Print("Unloggable task log message (no task log writer): " + message)
	}
}

func (err *CommandExecutionError) Error() string {
	return fmt.Sprintf("%v", err.Cause)
}

func (task *TaskRun) IsIntermittentExitCode(c int64) bool {
	return slices.Contains(task.Payload.OnExitStatus.Retry, c)
}

func (task *TaskRun) ExecuteCommand(index int) *CommandExecutionError {
	task.Infof("Executing command %v: %v", index, task.formatCommand(index))
	log.Print("Executing command " + strconv.Itoa(index) + ": " + task.Commands[index].String())
	cee := task.prepareCommand(index)
	if cee != nil {
		panic(cee)
	}
	task.result = task.Commands[index].Execute()
	task.Infof("%v", task.result)

	if ae := task.StatusManager.AbortException(); ae != nil {
		return ae
	}

	switch {
	case task.result.Failed():
		if task.IsIntermittentExitCode(int64(task.result.ExitCode)) {
			return &CommandExecutionError{
				Cause:      fmt.Errorf("task appears to have failed intermittently - exit code %v found in task payload.onExitStatus list", task.result.ExitCode),
				Reason:     intermittentTask,
				TaskStatus: errored,
			}
		} else {
			return &CommandExecutionError{
				Cause:      task.result.FailureCause(),
				TaskStatus: failed,
			}
		}
	case task.result.Crashed():
		panic(task.result.CrashCause())
	}
	return nil
}

// ExecutionErrors is a growable slice of errors to collect command execution errors as they occur
type ExecutionErrors []*CommandExecutionError

func (e *ExecutionErrors) add(err *CommandExecutionError) {
	if err == nil {
		return
	}
	*e = append(*e, err)
}

func (e *ExecutionErrors) Error() string {
	if !e.Occurred() {
		return ""
	}
	return (*e)[0].Error()
}

// WorkerShutdown returns true if any of the accumlated errors is a worker-shutdown
func (e *ExecutionErrors) WorkerShutdown() bool {
	if !e.Occurred() {
		return false
	}
	for _, err := range *e {
		if err.TaskStatus == aborted && err.Reason == workerShutdown {
			return true
		}
	}
	return false
}

// reservedArtifactUploadFailure returns the reason to resolve the run with if
// a reserved artifact couldn't be uploaded, preferring worker-shutdown (so
// that the Queue retries the task), or "" if none failed.
func (e *ExecutionErrors) reservedArtifactUploadFailure() TaskUpdateReason {
	var reason TaskUpdateReason
	for _, err := range *e {
		if _, ok := errors.AsType[*reservedArtifactUploadError](err.Cause); ok && reason != workerShutdown {
			reason = err.Reason
		}
	}
	return reason
}

func (e *ExecutionErrors) Occurred() bool {
	return len(*e) > 0
}

func (task *TaskRun) resolve(e *ExecutionErrors) *CommandExecutionError {
	log.Printf("Resolving task %v ...", task.TaskID)
	if !e.Occurred() {
		return ResourceUnavailable(task.StatusManager.ReportCompleted())
	}
	first := (*e)[0]
	reserved := e.reservedArtifactUploadFailure()
	// The worker couldn't upload a reserved artifact's content, so is
	// exiting: let the Queue retry the task on another worker, unless the
	// task was aborted (e.g. cancelled) or its payload is malformed.
	if reserved == workerShutdown && first.TaskStatus != aborted && first.Reason != malformedPayload {
		return ResourceUnavailable(task.StatusManager.ReportException(workerShutdown))
	}
	if first.TaskStatus == failed {
		// A reserved artifact that couldn't be uploaded is a worker problem,
		// even though the task failed.
		if reserved != "" {
			return ResourceUnavailable(task.StatusManager.ReportException(reserved))
		}
		return ResourceUnavailable(task.StatusManager.ReportFailed())
	}
	return ResourceUnavailable(task.StatusManager.ReportException(first.Reason))
}

func (task *TaskRun) kill() {
	for _, command := range task.Commands {
		output, err := command.Kill()
		if len(output) > 0 {
			task.Info(string(output))
		}
		if err != nil {
			log.Printf("WARNING: %v", err)
			task.Warnf("%v", err)
		}
	}
}

func (task *TaskRun) Run() (err *ExecutionErrors) {

	// err is essentially a list of all errors that occur. We'll base the task
	// resolution on the first error that occurs. The err.add(<error-or-nil>)
	// function is a simple way of adding an error to the list, if one occurs,
	// otherwise not adding it, if it is nil

	// note, since we return the value pointed to by `err`, we can continue
	// to manipulate `err` even in defer statements, and this will affect
	// return value of this method.

	err = &ExecutionErrors{}

	defer func() {
		if r := recover(); r != nil {
			err.add(executionError(internalError, errored, fmt.Errorf("%#v", r)))
			defer panic(r)
		}
		err.add(task.resolve(err))
	}()

	log.Printf("Running task %v/tasks/%v/runs/%v", config.RootURL, task.TaskID, task.RunID)

	// create task features
	for _, feature := range features {
		if feature.IsRequested(task) {
			if !feature.IsEnabled() {
				// Check if the feature provides a specific reason for being disabled
				// (e.g. incompatible with capacity > 1)
				if drp, ok := feature.(DisabledReasonProvider); ok {
					if reason := drp.DisabledReason(); reason != "" {
						err.add(MalformedPayloadError(fmt.Errorf("%s", reason)))
						return
					}
				}
				workerPoolID := config.ProvisionerID + "/" + config.WorkerType
				workerManagerURL := config.RootURL + "/worker-manager/" + url.PathEscape(workerPoolID)
				err.add(MalformedPayloadError(fmt.Errorf(`this task is attempting to use feature %q, but it's not enabled on this worker pool (%s)
If you do not require this feature, remove the toggle from the task definition.
If you do require this feature, please do one of two things:
	1. Contact the owner of the worker pool %s (see %s) and ask for %q to be enabled.
	2. Use a worker pool that already allows %q`, feature.Name(), workerPoolID, workerPoolID, workerManagerURL, feature.Name(), feature.Name())))
				return
			}
			log.Printf("Starting task feature %v...", feature.Name())
			taskFeature := feature.NewTaskFeature(task)
			requiredScopes := taskFeature.RequiredScopes()
			scopesSatisfied, scopeValidationErr := scopes.Given(task.Definition.Scopes).Satisfies(requiredScopes, serviceFactory.Auth(config.Credentials(), config.RootURL))
			if scopeValidationErr != nil {
				// presumably we couldn't expand assume:* scopes due to auth
				// service unavailability
				err.add(ResourceUnavailable(scopeValidationErr))
				return
			}
			if !scopesSatisfied {
				err.add(MalformedPayloadError(fmt.Errorf("Feature %q requires scopes:\n\n%v\n\nbut task only has scopes:\n\n%v\n\nYou probably should add some scopes to your task definition", feature.Name(), requiredScopes, scopes.Given(task.Definition.Scopes))))
				return
			}
			reservedArtifacts := taskFeature.ReservedArtifacts()
			task.featureArtifacts[task.Payload.Logs.Backing] = "Backing log"
			for _, a := range reservedArtifacts {
				if f := task.featureArtifacts[a]; f != "" {
					err.add(MalformedPayloadError(fmt.Errorf("Feature %q wishes to publish artifact %v but feature %v has already reserved this artifact name", feature.Name(), a, f)))
				} else {
					task.featureArtifacts[a] = feature.Name()
				}
			}
			if err.Occurred() {
				return
			}
			err.add(taskFeature.Start())
			// make sure we defer Stop() even if Start() returns an error, since the feature may have made
			// changes that need cleaning up in Stop() before it hit the error that it returned...
			defer func(feature Feature) {
				log.Printf("Stopping task feature %v...", feature.Name())
				taskFeature.Stop(err)
			}(feature)
			if err.Occurred() {
				return
			}
		}
	}
	return
}

func loadFromJSONFile(obj any, filename string) (err error) {
	var f *os.File
	f, err = os.Open(filename)
	if err != nil {
		return
	}
	defer func() {
		err2 := f.Close()
		if err == nil {
			err = err2
		}
	}()
	d := json.NewDecoder(f)
	d.DisallowUnknownFields()
	err = d.Decode(obj)
	if err == nil {
		log.Printf("Loaded file %v", filename)
	} else {
		log.Printf("Could not load file %v into object %T - is it json?", filename, obj)
	}
	return
}

func (task *TaskRun) closeLog(logHandle io.WriteCloser) {
	err := logHandle.Close()
	if err != nil {
		panic(err)
	}
}

func taskDirsIn(parentDir string) ([]string, error) {
	fi, err := os.ReadDir(parentDir)
	if err != nil {
		return nil, err
	}
	directories := []string{}
	for _, file := range fi {
		if file.IsDir() {
			fileName := file.Name()
			if strings.HasPrefix(fileName, "task_") {
				path := filepath.Join(parentDir, fileName)
				directories = append(directories, path)
			}
		}
	}
	return directories, nil
}

func (task *TaskRun) ReleaseResources() error {
	return task.pd.ReleaseResources()
}

type TaskContext struct {
	TaskDir              string
	ReservedArtifactsDir string
	User                 *gwruntime.OSUser
}

type WorkerStatus struct {
	CurrentTaskIDs []string `json:"currentTaskIds"`
}

func ensureReservedArtifactsDir() error {
	dir := config.ReservedArtifactsDir
	if err := os.MkdirAll(dir, 0700); err != nil {
		return fmt.Errorf("could not create reserved artifacts directory %q: %w", dir, err)
	}
	if err := protectWorkerDir(dir); err != nil {
		return fmt.Errorf("could not protect reserved artifacts directory %q: %w", dir, err)
	}
	return nil
}

func createTaskReservedArtifactsDir() (string, error) {
	parent, err := filepath.Abs(config.ReservedArtifactsDir)
	if err != nil {
		return "", err
	}
	return os.MkdirTemp(parent, "task_")
}

func removeReservedArtifactsDir(ctx *TaskContext) {
	if ctx.ReservedArtifactsDir == "" {
		return
	}
	if err := os.RemoveAll(ctx.ReservedArtifactsDir); err != nil {
		log.Printf("ERROR removing reserved artifacts directory %s: %v", ctx.ReservedArtifactsDir, err)
	}
}

// deleteTaskDirs deletes all task directories (directories whose name starts
// with `task_`) inside directory parentDir, except those whose names are in
// skipNames
func deleteTaskDirs(parentDir string, skipNames ...string) {
	taskDirs, err := taskDirsIn(parentDir)
	if err != nil {
		return
	}
outer:
	for _, taskDir := range taskDirs {
		name := filepath.Base(taskDir)
		for _, skip := range skipNames {
			if name == skip {
				continue outer
			}
		}
		err = deleteDir(taskDir)
		if err != nil {
			log.Printf("WARNING: Could not delete task directory %v: %v", taskDir, err)
		}
	}
}

func exitOnError(exitCode ExitCode, err error, logMessage string, args ...any) {
	if err == nil {
		return
	}
	log.Printf(logMessage, args...)
	log.Printf("Root cause: %v", err)
	log.Printf("%#v (%T)", err, err)
	combinedErr := fmt.Errorf("%s, args: %v, root cause: %v, exit code: %d", logMessage, args, err, exitCode)
	if WorkerRunnerProtocol != nil {
		errorreport.Send(WorkerRunnerProtocol, combinedErr, debugInfo)
	}
	os.Exit(int(exitCode))
}
