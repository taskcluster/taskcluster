//go:build insecure

package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"maps"

	"github.com/taskcluster/shell"
	"github.com/taskcluster/taskcluster/v120/tools/d2g"
	"github.com/taskcluster/taskcluster/v120/workers/generic-worker/gwconfig"
	"github.com/taskcluster/taskcluster/v120/workers/generic-worker/host"
	"github.com/taskcluster/taskcluster/v120/workers/generic-worker/process"
)

const (
	engine = "insecure"
)

var runningTests bool = false

// validateEngineConfig validates engine-specific configuration, and replaces
// the programs the worker runs with their absolute paths, found once in PATH
// if not given by absolute path.
func validateEngineConfig() error {
	if config.Capacity > 1 {
		log.Printf("WARNING: insecure engine with capacity=%d provides "+
			"NO credential or file system isolation between concurrent tasks. "+
			"Use multiuser engine for production workloads.", config.Capacity)
	}
	programs := []struct {
		setting string
		path    *string
		needed  bool
	}{
		{"livelogExecutable", &config.LiveLogExecutable, config.EnableLiveLog},
		{"taskclusterProxyExecutable", &config.TaskclusterProxyExecutable, config.EnableTaskclusterProxy},
	}
	for _, p := range programs {
		if !p.needed {
			continue
		}
		abs, err := absProgram(*p.path)
		if err != nil {
			// Tasks that need it will fail, as they did before the
			// program was looked up at startup.
			log.Printf("WARNING: config setting %v: %v", p.setting, err)
			continue
		}
		*p.path = abs
	}
	// docker is used by d2g, and by taskcluster-proxy for tasks that use
	// taskclusterProxyInterface docker-bridge. If it can't be found, tasks
	// that need it fail.
	explicit := config.DockerExecutable != ""
	if explicit || config.D2GEnabled() || config.EnableTaskclusterProxy {
		name := config.DockerExecutable
		if !explicit {
			name = "docker"
		}
		abs, err := absProgram(name)
		if err == nil {
			_, err = os.Stat(abs)
		}
		if err != nil {
			if explicit || config.D2GEnabled() {
				log.Printf("WARNING: config setting dockerExecutable: %v", err)
			}
			abs = ""
		}
		config.DockerExecutable = abs
	}
	return nil
}

// absProgram returns the absolute path of the program that running path
// starts, looking it up in PATH if it is a bare name.
func absProgram(path string) (string, error) {
	if filepath.IsAbs(path) {
		return path, nil
	}
	found, err := exec.LookPath(path)
	if err != nil {
		return "", err
	}
	return filepath.Abs(found)
}

const (
	defaultLiveLogExecutable          = "livelog"
	defaultTaskclusterProxyExecutable = "taskcluster-proxy"
)

// checkConfigFile can't protect the config file from tasks, since they run as
// the same user as the worker.
func checkConfigFile(path string) {
	log.Printf("WARNING: can't secure generic-worker config file %q", path)
}

// checkTrustedPaths does nothing, for the same reason.
func checkTrustedPaths(string) {}

func (task *TaskRun) generateInteractiveCommand(d2gConversionInfo *d2g.ConversionInfo, ctx context.Context) (*exec.Cmd, error) {
	var cmd []string
	var env []string

	if d2gConversionInfo != nil {
		pathEnv := os.Getenv("PATH")
		env = []string{"PATH=" + pathEnv}

		cmd = []string{config.DockerExecutable, "exec", "-it", d2gConversionInfo.ContainerName, "/bin/bash"}
	} else {
		env = task.EnvVars()
		cmd = []string{"bash"}
	}

	return task.newCommandForInteractive(cmd, env, ctx)
}

func (task *TaskRun) generateInteractiveIsReadyCommand(d2gConversionInfo *d2g.ConversionInfo, ctx context.Context) (*exec.Cmd, error) {
	pathEnv := os.Getenv("PATH")
	env := []string{"PATH=" + pathEnv}
	cmd := []string{"/bin/bash", "-cx", "/bin/[ \"$(" + shell.Escape(config.DockerExecutable) + " container inspect -f '{{.State.Running}}' " + d2gConversionInfo.ContainerName + ")\" = \"true\" ]"}

	return task.newCommandForInteractive(cmd, env, ctx)
}

func (task *TaskRun) newCommandForInteractive(cmd []string, env []string, ctx context.Context) (*exec.Cmd, error) {
	var processCmd *process.Command
	var err error

	env = append(env, "TERM=xterm-256color")

	if ctx == nil {
		processCmd, err = process.NewCommand(cmd, task.TaskDir(), env)
	} else {
		processCmd, err = process.NewCommandContext(ctx, cmd, task.TaskDir(), env)
	}
	if err != nil {
		return nil, err
	}
	resolveProgramAsTaskUser(processCmd.Cmd, task.pd, nil)
	return processCmd.Cmd, nil
}

func (task *TaskRun) formatCommand(index int) string {
	return shell.Escape(task.Payload.Command[index]...)
}

// CreateTaskContext creates a new TaskContext for task execution.
// This is the main function used to create task contexts for all tasks.
// Panics on error (callers should use recover() if needed).
func CreateTaskContext(taskDirName string) *TaskContext {
	ctx := &TaskContext{
		TaskDir: filepath.Join(config.TasksDir, taskDirName),
	}
	err := os.MkdirAll(ctx.TaskDir, 0777)
	if err != nil {
		panic(err)
	}
	return ctx
}

// platformDataForTaskContext returns platform data for a given TaskContext.
// Used for both capacity=1 and capacity>1.
func platformDataForTaskContext(ctx *TaskContext) (*process.PlatformData, error) {
	return process.TaskUserPlatformData(ctx.User, false)
}

// deleteTaskUserOnCleanup is a no-op on the insecure engine: tasks
// share the worker process's user, so there is nothing per-task to
// remove. The multiuser engine's implementation deletes the headless
// per-task user.
func deleteTaskUserOnCleanup(_ *TaskContext) {}

func deleteDir(path string) error {
	log.Print("Removing directory '" + path + "'...")
	err := host.Run("/bin/chmod", "-R", "u+w", path)
	if err != nil {
		log.Print("WARNING: could not chmod -R u+w '" + path + "'")
		log.Printf("%v", err)
	}
	err = host.Run("/bin/rm", "-rf", path)
	if err != nil {
		log.Print("WARNING: could not delete directory '" + path + "'")
		log.Printf("%v", err)
		return err
	}
	return nil
}

func (task *TaskRun) generateCommand(index int) error {
	var err error
	task.Commands[index], err = process.NewCommand(task.Payload.Command[index], task.TaskDir(), task.EnvVars())
	if err != nil {
		return err
	}
	task.logMux.RLock()
	defer task.logMux.RUnlock()
	task.Commands[index].DirectOutput(task.logWriter)
	return nil
}

func (task *TaskRun) prepareCommand(index int) *CommandExecutionError {
	task.resolveCommandProgram(index)
	return nil
}

// Set an environment variable in each command.  This can be called from a feature's
// NewTaskFeature method to set variables for the task.
func (task *TaskRun) setVariable(variable string, value string) error {
	for i := range task.Commands {
		task.Commands[i].SetEnv(variable, value)
	}
	return nil
}

func purgeOldTasks(skipDirs ...string) {
	if !config.CleanUpTaskDirs {
		log.Printf("WARNING: Not purging previous task directories/users since config setting cleanUpTaskDirs is false")
		return
	}
	// skipDirs contains all task directories to preserve (running tasks, etc.)
	deleteTaskDirs(config.TasksDir, skipDirs...)
	deleteTaskDirs(config.ReservedArtifactsDir, skipDirs...)
}

func install(arguments map[string]any) (err error) {
	return nil
}

func RenameCrossDevice(oldpath, newpath string) error {
	// TODO: here we should be able to rename when oldpath and newpath are on
	// different partitions - for now this will cover 99% of cases.
	return os.Rename(oldpath, newpath)
}

func defaultTasksDir() string {
	// Issue 3779; default tasks directory is `tasks` relative to working directory
	return "tasks"
}

func rebootBetweenTasks() bool {
	return false
}

// prepareTaskEnvironment is a no-op for the insecure engine.
func prepareTaskEnvironment() bool {
	return false
}

func platformTargets(arguments map[string]any) ExitCode {
	log.Print("Internal error - no target found to run, yet command line parsing successful")
	return INTERNAL_ERROR
}

// we put this in init() instead of startup() as we want tests to be able to change
// it - note we shouldn't have these nasty global vars, I can only apologise, and
// say taskcluster-worker will be much nicer
func init() {
	pwd, err := os.Getwd()
	if err != nil {
		panic(err)
	}
	taskContext = &TaskContext{
		TaskDir:              pwd,
		ReservedArtifactsDir: pwd,
	}
}

func (task *TaskRun) EnvVars() []string {
	workerEnv := os.Environ()
	taskEnv := map[string]string{}
	taskEnvArray := []string{}
	for _, j := range workerEnv {
		if !strings.HasPrefix(j, "TASKCLUSTER_ACCESS_TOKEN=") {
			spl := strings.SplitN(j, "=", 2)
			if len(spl) != 2 {
				panic(fmt.Errorf("could not interpret string %q as `key=value`", j))
			}
			taskEnv[spl[0]] = spl[1]
		}
	}
	maps.Copy(taskEnv, task.Payload.Env)
	taskEnv["TASK_ID"] = task.TaskID
	taskEnv["RUN_ID"] = strconv.Itoa(int(task.RunID))
	taskEnv["TASK_WORKDIR"] = task.TaskDir()
	taskEnv["TASK_GROUP_ID"] = task.TaskGroupID
	taskEnv["TASKCLUSTER_ROOT_URL"] = config.RootURL

	if config.WorkerLocation != "" {
		taskEnv["TASKCLUSTER_WORKER_LOCATION"] = config.WorkerLocation
	}

	if config.InstanceType != "" {
		taskEnv["TASKCLUSTER_INSTANCE_TYPE"] = config.InstanceType
	}

	for i, j := range taskEnv {
		taskEnvArray = append(taskEnvArray, i+"="+j)
	}
	log.Printf("Environment: %#v", taskEnvArray)
	return taskEnvArray
}

func featureInitFailure(err error) ExitCode {
	panic(err)
}

func addEngineDebugInfo(m map[string]string, c *gwconfig.Config) {
	// sentry requires string values...
	m["capacity"] = strconv.Itoa(int(c.Capacity))
}

func addEngineMetadata(m map[string]any, c *gwconfig.Config) {
	// Create empty config entry if it doesn't exist already, so that if it does
	// exist, entries are merged rather than entire map being replaced.
	if _, exists := m["config"]; !exists {
		m["config"] = map[string]any{}
	}
	m["config"].(map[string]any)["capacity"] = c.Capacity
}

func engineInit() {
}
