//go:build multiuser

package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	stdlibruntime "runtime"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/taskcluster/taskcluster/v120/internal/safefs"
	"github.com/taskcluster/taskcluster/v120/workers/generic-worker/fileutil"
	"github.com/taskcluster/taskcluster/v120/workers/generic-worker/host"
	"github.com/taskcluster/taskcluster/v120/workers/generic-worker/interactive"
	"github.com/taskcluster/taskcluster/v120/workers/generic-worker/process"
	gwruntime "github.com/taskcluster/taskcluster/v120/workers/generic-worker/runtime"
	"github.com/taskcluster/taskcluster/v120/workers/generic-worker/win32"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

func (task *TaskRun) formatCommand(index int) string {
	return task.Payload.Command[index]
}

func platformFeatures() []Feature {
	return []Feature{
		&RunTaskAsCurrentUserFeature{},
		&RDPFeature{},
		&RunAsAdministratorFeature{}, // depends on (must appear later in list than) OSGroups feature
		// keep chain of trust as low down as possible, as it checks permissions
		// of signing key file, and a feature could change them, so we want these
		// checks as late as possible
		&ChainOfTrustFeature{},
		// ArtifactFeature last in the list, to match previous behaviour. It
		// may be possible to move further up at some point, but then task
		// log comments might need to be adjusted (since they refer to other
		// features running later in the Stop() method).
		&ArtifactFeature{},
	}
}

func deleteDir(path string) error {
	log.Print("Removing directory '" + path + "'...")
	return os.RemoveAll(path)
}

func (task *TaskRun) generateCommand(index int) error {
	taskDir := task.TaskDir()
	commandName := fmt.Sprintf("command_%06d", index)
	wrapper := fileutil.AbsFrom(taskDir, commandName+"_wrapper.bat")
	log.Printf("Creating wrapper script: %v", wrapper)
	task.pd.HideCmdWindow = task.Payload.Features.HideCmdWindow
	command, err := process.NewCommand([]string{wrapper}, taskDir, nil, task.pd)
	if err != nil {
		return err
	}
	task.logMux.RLock()
	defer task.logMux.RUnlock()
	command.DirectOutput(task.logWriter)
	task.Commands[index] = command
	return nil
}

func (task *TaskRun) prepareCommand(index int) *CommandExecutionError {
	// In order that capturing of log files works, create a custom .bat file
	// for the task which redirects output to a log file...
	taskDir := task.TaskDir()
	env := fileutil.AbsFrom(taskDir, "env.txt")
	dir := fileutil.AbsFrom(taskDir, "dir.txt")
	commandName := fmt.Sprintf("command_%06d", index)
	wrapper := fileutil.AbsFrom(taskDir, commandName+"_wrapper.bat")
	script := fileutil.AbsFrom(taskDir, commandName+".bat")
	var contents strings.Builder
	contents.WriteString(":: This script runs command " + strconv.Itoa(index) + " defined in TaskId " + task.TaskID + "..." + "\r\n")
	contents.WriteString("@echo off\r\n")

	setEnvVarCommand := func(name, value string) string {
		return "set " + name + "=" + win32.CMDExeEscape(value) + "\r\n"
	}

	// At the end of each command we export all the env vars, and import them
	// at the start of the next command. Otherwise env variable changes would
	// be lost. Similarly, we store the current directory at the end of each
	// command, and cd into it at the beginning of the subsequent command. The
	// very first command takes the env settings from the payload, and the
	// current directory is set to the home directory of the newly created
	// user.

	// If this is first command, take env from task payload, and cd into home
	// directory
	if index == 0 {
		envVars := map[string]string{}
		maps.Copy(envVars, task.Payload.Env)
		for envVar, envValue := range envVars {
			// log.Printf("Setting env var: %v=%v", envVar, envValue)
			contents.WriteString(setEnvVarCommand(envVar, envValue))
		}
		contents.WriteString(setEnvVarCommand("TASK_ID", task.TaskID))
		contents.WriteString(setEnvVarCommand("RUN_ID", strconv.Itoa(int(task.RunID))))
		contents.WriteString(setEnvVarCommand("TASK_WORKDIR", taskDir))
		contents.WriteString(setEnvVarCommand("TASK_GROUP_ID", task.TaskGroupID))
		contents.WriteString(setEnvVarCommand("TASKCLUSTER_ROOT_URL", config.RootURL))
		// Note: TASK_USER_CREDENTIALS is set via platformSpecificActions() in
		// RunTaskAsCurrentUserTask.Start() and comes through task.Payload.Env
		if config.WorkerLocation != "" {
			// Note, in contrast to other shells, the cmd shell set command
			// expects literal bytes between the `=` character and the line
			// ending, i.e. no string escaping required!
			contents.WriteString(setEnvVarCommand("TASKCLUSTER_WORKER_LOCATION", config.WorkerLocation))
		}
		if config.InstanceType != "" {
			// Note, in contrast to other shells, the cmd shell set command
			// expects literal bytes between the `=` character and the line
			// ending, i.e. no string escaping required!
			contents.WriteString(setEnvVarCommand("TASKCLUSTER_INSTANCE_TYPE", config.InstanceType))
		}
		contents.WriteString("cd \"" + taskDir + "\"" + "\r\n")

		// Otherwise get the env from the previous command
	} else {
		envFile, err := safefs.OpenExistingReadonly(env)
		if err != nil {
			panic(fmt.Errorf("could not read from env file %v\n%v", env, err))
		}
		defer envFile.Close()
		scanner := bufio.NewScanner(envFile)
		for scanner.Scan() {
			nameAndValue := strings.SplitN(scanner.Text(), "=", 2)
			contents.WriteString(setEnvVarCommand(nameAndValue[0], nameAndValue[1]))
		}
		if err := scanner.Err(); err != nil {
			panic(err)
		}

		dirBytes, err := safefs.ReadFile(dir)
		if err != nil {
			panic(fmt.Errorf("could not read directory location from file %v\n%v", dir, err))
		}
		dirString, _, _ := strings.Cut(strings.ReplaceAll(string(dirBytes), "\r\n", "\n"), "\n")

		contents.WriteString("cd \"" + dirString + "\"\r\n")
	}

	// see http://blogs.msdn.com/b/oldnewthing/archive/2008/09/26/8965755.aspx
	// need to explicitly unset as we rely on it later
	contents.WriteString("set errorlevel=\r\n")

	// now make sure output is enabled again

	// now call the actual script that runs the command

	// ******************************
	// old version that WROTE TO A FILE:
	//      contents += "call " + script + " > " + absLogFile + " 2>&1" + "\r\n"
	// ******************************
	contents.WriteString("call " + script + " 2>&1" + "\r\n")
	contents.WriteString("@echo off" + "\r\n")

	// store exit code
	contents.WriteString("set tcexitcode=%errorlevel%\r\n")

	// now store env for next command, unless this is the last command
	if index != len(task.Payload.Command)-1 {
		contents.WriteString("set > " + env + "\r\n")
		contents.WriteString("cd > " + dir + "\r\n")
	}

	// exit with stored exit code
	contents.WriteString("exit /b %tcexitcode%\r\n")

	// now generate the .bat script that runs all of this
	err := safefs.WriteFile(
		wrapper,
		[]byte(contents.String()),
		0755, // note this is mostly ignored on windows
	)
	if err != nil {
		panic(err)
	}

	// Now make the actual task a .bat script
	fileContents := []byte(strings.Join([]string{
		"@echo on",
		task.Payload.Command[index],
	}, "\r\n"))

	err = safefs.WriteFile(
		script,
		fileContents,
		0755, // note this is mostly ignored on windows
	)
	if err != nil {
		panic(err)
	}

	// log.Printf("Script %q:", script)
	// log.Print("Contents:")
	// log.Print(string(fileContents))

	// log.Printf("Wrapper script %q:", wrapper)
	// log.Print("Contents:")
	// log.Print(contents)

	return nil
}

// Set an environment variable in each command.  This can be called from a feature's
// NewTaskFeature method to set variables for the task.
func (task *TaskRun) setVariable(variable string, value string) error {
	for i := range task.Commands {
		newEnv := []string{fmt.Sprintf("%s=%s", variable, value)}
		combined, err := win32.MergeEnvLists(&task.Commands[i].Env, &newEnv)
		if err != nil {
			return err
		}
		task.Commands[i].Env = *combined
	}
	return nil
}

func install(arguments map[string]any) (err error) {
	exePath, err := ExePath()
	if err != nil {
		return err
	}
	configFile := convertNilToEmptyString(arguments["--config"])
	switch {
	case arguments["service"]:
		nssm := convertNilToEmptyString(arguments["--nssm"])
		if !filepath.IsAbs(nssm) {
			return fmt.Errorf("--nssm must be an absolute path, but is %q", nssm)
		}
		serviceName := convertNilToEmptyString(arguments["--service-name"])
		var extraOpts strings.Builder
		for k := range arguments {
			if strings.HasPrefix(k, "--configure-for-") {
				extraOpts.WriteString(" " + k)
			}
		}
		dir := filepath.Dir(exePath)
		return deployService(configFile, nssm, serviceName, exePath, dir, extraOpts.String())
	}
	log.Fatal("Unknown install target - only 'service' is allowed")
	return nil
}

func makeFileOrDirReadWritableForUser(recurse bool, dir string, user *gwruntime.OSUser) error {
	return grantFullControl(dir, user.Name, recurse)
}

// Renaming only works when files are on the same device. In the event that it
// fails, this function reverts to a move that actually writes content which is
// slower but works across devices.
func RenameCrossDevice(oldpath, newpath string) error {
	err := safefs.Rename(oldpath, newpath)
	if !errors.Is(err, windows.STATUS_NOT_SAME_DEVICE) {
		return err
	}
	return renameFolderCrossDevice(oldpath, newpath)
}

const maxMoveDepth = 1024

func renameFolderCrossDevice(oldpath, newpath string) error {
	sourceParent, sourceName, err := safefs.OpenParent(oldpath, windows.FILE_LIST_DIRECTORY|windows.FILE_READ_ATTRIBUTES|windows.SYNCHRONIZE)
	if err != nil {
		return err
	}
	defer func() { _ = windows.CloseHandle(sourceParent) }()

	targetParent, targetName, err := safefs.OpenParent(newpath, windows.FILE_WRITE_DATA|windows.FILE_APPEND_DATA|windows.FILE_READ_ATTRIBUTES|windows.SYNCHRONIZE)
	if err != nil {
		return err
	}
	defer func() { _ = windows.CloseHandle(targetParent) }()

	return moveEntry(sourceParent, filepath.Dir(oldpath), sourceName, targetParent, filepath.Dir(newpath), targetName, 0)
}

func moveEntry(sourceParent windows.Handle, sourcePath, name string, targetParent windows.Handle, targetPath, targetName string, depth int) error {
	if depth > maxMoveDepth {
		return fmt.Errorf("refusing to move %q under %q: more than %v levels deep", name, sourcePath, maxMoveDepth)
	}

	handle, err := safefs.OpenChild(sourceParent, name, sourcePath, windows.GENERIC_READ|windows.DELETE|windows.SYNCHRONIZE)
	if err != nil {
		return err
	}
	source := os.NewFile(uintptr(handle), filepath.Join(sourcePath, name))
	defer source.Close()

	dir, surrogate, err := safefs.Kind(handle)
	if err != nil {
		return fmt.Errorf("could not stat %q under %q: %w", name, sourcePath, err)
	}
	if surrogate {
		return fmt.Errorf("refusing to move %q under %q: it is a junction or a link", name, sourcePath)
	}

	if dir {
		err = moveDir(source, filepath.Join(sourcePath, name), targetParent, targetPath, targetName, depth)
	} else {
		err = copyFile(source, targetParent, targetPath, targetName)
	}
	if err != nil {
		return err
	}
	return safefs.DeleteSelf(handle, source.Name())
}

func copyFile(source *os.File, targetParent windows.Handle, targetPath, targetName string) error {
	handle, err := safefs.CreateOrTruncateChild(targetParent, targetName, targetPath, windows.GENERIC_WRITE|windows.SYNCHRONIZE)
	if err != nil {
		return err
	}
	target := os.NewFile(uintptr(handle), filepath.Join(targetPath, targetName))
	defer target.Close()

	if _, err := io.Copy(target, source); err != nil {
		return fmt.Errorf("could not copy %q to %q: %w", source.Name(), target.Name(), err)
	}
	if err := target.Close(); err != nil {
		return fmt.Errorf("could not close %q: %w", target.Name(), err)
	}
	return nil
}

func moveDir(source *os.File, sourcePath string, targetParent windows.Handle, targetPath, targetName string, depth int) error {
	target, err := safefs.CreateChild(targetParent, targetName, targetPath, windows.FILE_WRITE_DATA|windows.FILE_APPEND_DATA|windows.SYNCHRONIZE, true)
	if err != nil {
		return err
	}
	defer func() { _ = windows.CloseHandle(target) }()

	names, err := source.Readdirnames(-1)
	if err != nil {
		return fmt.Errorf("could not read directory %q: %w", sourcePath, err)
	}

	newTargetPath := filepath.Join(targetPath, targetName)
	for _, name := range names {
		if err := moveEntry(windows.Handle(source.Fd()), sourcePath, name, target, newTargetPath, name, depth+1); err != nil {
			return err
		}
	}
	return nil
}

func RedirectAppData(hUser syscall.Token, folder string) error {
	RoamingAppDataFolder := filepath.Join(folder, "Roaming")
	LocalAppDataFolder := filepath.Join(folder, "Local")
	err := win32.SetAndCreateFolder(hUser, &win32.FOLDERID_RoamingAppData, RoamingAppDataFolder)
	if err != nil {
		log.Printf("%v", err)
		log.Printf("WARNING: Not able to redirect Roaming App Data folder to %v - IGNORING!", RoamingAppDataFolder)
	}
	err = win32.SetAndCreateFolder(hUser, &win32.FOLDERID_LocalAppData, LocalAppDataFolder)
	if err != nil {
		log.Printf("%v", err)
		log.Printf("WARNING: Not able to redirect Local App Data folder to %v - IGNORING!", LocalAppDataFolder)
	}
	return nil
}

func defaultTasksDir() string {
	return win32.ProfilesDirectory()
}

func UACEnabled() bool {
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, `SOFTWARE\Microsoft\Windows\CurrentVersion\Policies\System`, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()
	var enableLUA uint64
	enableLUA, _, err = k.GetIntegerValue("EnableLUA")
	if err != nil {
		return false
	}
	return enableLUA == 1
}

func platformTargets(arguments map[string]any) ExitCode {
	switch {
	case arguments["grant-winsta-access"]:
		sid := arguments["--sid"].(string)
		err := GrantSIDFullControlOfInteractiveWindowsStationAndDesktop(sid)
		exitOnError(CANT_GRANT_CONTROL_OF_WINSTA_AND_DESKTOP, err, "Error granting %v full control of interactive windows station and desktop:", sid)
	default:
		log.Print("Internal error - no target found to run, yet command line parsing successful")
		return INTERNAL_ERROR
	}
	return 0
}

func CreateRunGenericWorkerBatScript(batScriptFilePath string, extraOpts string) error {
	batScriptContents := []byte(strings.Join([]string{
		`:: Run generic-worker`,
		``,
		`:: step inside folder containing this script`,
		`pushd %~dp0`,
		``,
		`.\generic-worker.exe run` + extraOpts + ` > .\generic-worker.log 2>&1`,
		``,
		`:: Possible exit codes:`,
		`::    0: all tasks completed   - only occurs when numberOfTasksToRun > 0`,
		`::   67: rebooting             - system reboot has been triggered`,
		`::   68: idle timeout          - system shutdown has been triggered if shutdownMachineOnIdle=true`,
		`::   69: internal error        - system shutdown has been triggered if shutdownMachineOnInternalError=true`,
		`::   70: deployment ID changed - system shutdown has been triggered`,
		``,
	}, "\r\n"))
	err := os.WriteFile(batScriptFilePath, batScriptContents, 0755) // note 0755 is mostly ignored on windows
	if err != nil {
		return fmt.Errorf("was not able to create file %q due to %s", batScriptFilePath, err)
	}
	return nil
}

// deploys the generic worker as a windows service, running under the windows
// user specified with username/password, such that the generic worker runs
// with the given configuration file configFile. the http://nssm.cc/ executable
// is required to install the service, specified as a file system path. The
// serviceName is the service name given to the newly created service. if the
// service already exists, it is simply updated.
func deployService(configFile, nssm, serviceName, exePath, dir string, extraOpts string) error {
	targetScript := filepath.Join(filepath.Dir(exePath), "run-generic-worker.bat")
	err := CreateRunGenericWorkerBatScript(targetScript, extraOpts)
	if err != nil {
		return err
	}
	return host.RunBatch(
		false,
		[]string{nssm, "install", serviceName, targetScript},
		[]string{nssm, "set", serviceName, "AppDirectory", dir},
		[]string{nssm, "set", serviceName, "DisplayName", serviceName},
		[]string{nssm, "set", serviceName, "Description", "A taskcluster worker that runs on all mainstream platforms"},
		[]string{nssm, "set", serviceName, "Start", "SERVICE_AUTO_START"},
		// By default, NSSM installs as LocalSystem, which we need since we call WTSQueryUserToken.
		// So let's not set it.
		// []string{nssm, "set", serviceName, "ObjectName", ".\\" + user.Name, user.Password},
		[]string{nssm, "set", serviceName, "Type", "SERVICE_WIN32_OWN_PROCESS"},
		[]string{nssm, "set", serviceName, "AppPriority", "NORMAL_PRIORITY_CLASS"},
		[]string{nssm, "set", serviceName, "AppNoConsole", "1"},
		[]string{nssm, "set", serviceName, "AppAffinity", "All"},
		[]string{nssm, "set", serviceName, "AppStopMethodSkip", "0"},
		[]string{nssm, "set", serviceName, "AppStopMethodConsole", "1500"},
		[]string{nssm, "set", serviceName, "AppStopMethodWindow", "1500"},
		[]string{nssm, "set", serviceName, "AppStopMethodThreads", "1500"},
		[]string{nssm, "set", serviceName, "AppThrottle", "1500"},
		[]string{nssm, "set", serviceName, "AppExit", "Default", "Exit"},
		[]string{nssm, "set", serviceName, "AppRestartDelay", "0"},
		[]string{nssm, "set", serviceName, "AppStdout", filepath.Join(dir, "generic-worker-service.log")},
		[]string{nssm, "set", serviceName, "AppStderr", filepath.Join(dir, "generic-worker-service.log")},
		[]string{nssm, "set", serviceName, "AppStdoutCreationDisposition", "4"},
		[]string{nssm, "set", serviceName, "AppStderrCreationDisposition", "4"},
		[]string{nssm, "set", serviceName, "AppRotateFiles", "1"},
		[]string{nssm, "set", serviceName, "AppRotateOnline", "1"},
		[]string{nssm, "set", serviceName, "AppRotateSeconds", "3600"},
		[]string{nssm, "set", serviceName, "AppRotateBytes", "0"},
	)
}

func ExePath() (string, error) {
	log.Printf("Command args: %#v", os.Args)
	prog := os.Args[0]
	p, err := filepath.Abs(prog)
	if err != nil {
		return "", err
	}
	fi, err := os.Stat(p)
	if err == nil {
		if !fi.Mode().IsDir() {
			return p, nil
		}
		err = fmt.Errorf("%s is directory", p)
	}
	if filepath.Ext(p) == "" {
		p += ".exe"
		fi, err = os.Stat(p)
		if err == nil {
			if !fi.Mode().IsDir() {
				return p, nil
			}
			err = fmt.Errorf("%s is directory", p)
		}
	}
	return "", err
}

func GrantSIDFullControlOfInteractiveWindowsStationAndDesktop(sid string) (err error) {

	stdlibruntime.LockOSThread()
	defer stdlibruntime.UnlockOSThread()

	var winsta win32.Hwinsta
	if winsta, err = win32.GetProcessWindowStation(); err != nil {
		return
	}

	var winstaName string
	winstaName, err = win32.GetUserObjectName(syscall.Handle(winsta))
	if err != nil {
		return
	}

	var desktop win32.Hdesk
	desktop, err = win32.GetThreadDesktop(win32.GetCurrentThreadId())
	if err != nil {
		return
	}

	var desktopName string
	desktopName, err = win32.GetUserObjectName(syscall.Handle(desktop))
	if err != nil {
		return
	}

	fmt.Printf("Windows Station:   %v\n", winstaName)
	fmt.Printf("Desktop:           %v\n", desktopName)

	var everyone *syscall.SID
	everyone, err = syscall.StringToSid(sid)
	if err != nil {
		return
	}

	err = win32.AddAceToWindowStation(winsta, everyone)
	if err != nil {
		return
	}

	err = win32.AddAceToDesktop(desktop, everyone)
	if err != nil {
		return
	}
	return
}

func waitForTaskUserSession(ctx *TaskContext) error {
	return gwruntime.WaitForLoginCompletion(5*time.Minute, ctx.User.Name)
}

func PreRebootSetup(nextTaskUser *gwruntime.OSUser) {
	// Wait for the User Profile Service to be running before any profile operations.
	// On first boot after sysprep, ProfSvc may not be initialized yet.
	// See: https://github.com/taskcluster/taskcluster/issues/8083
	err := gwruntime.WaitForProfileService(5 * time.Minute)
	if err != nil {
		panic(err)
	}

	// Create user profile before loading it to prevent temporary profile creation
	err = nextTaskUser.CreateUserProfile()
	if err != nil {
		panic(err)
	}

	// set APPDATA
	var loginInfo *process.LoginInfo
	loginInfo, err = process.NewLoginInfo(nextTaskUser.Name, nextTaskUser.Password)
	if err != nil {
		panic(err)
	}
	err = RedirectAppData(loginInfo.AccessToken(), filepath.Join(config.TasksDir, nextTaskUser.Name, "AppData"))
	if err != nil {
		panic(err)
	}
	err = loginInfo.Release()
	if err != nil {
		panic(err)
	}
}

func convertNilToEmptyString(val any) string {
	if val == nil {
		return ""
	}
	return val.(string)
}

func (task *TaskRun) generateInteractiveCommand(d2gConversionInfo any, ctx context.Context) (*interactive.ConPty, error) {
	envVars := []string{}
	for k, v := range task.Payload.Env {
		envVars = append(envVars, k+"="+win32.CMDExeEscape(v))
	}
	return interactive.StartConPty([]string{host.PowerShell()}, task.TaskDir(), envVars, windows.Token(task.pd.CommandAccessToken))
}

func (task *TaskRun) generateInteractiveIsReadyCommand(d2gConversionInfo any, ctx context.Context) (*exec.Cmd, error) {
	return nil, nil
}
