//go:build multiuser

package main

const (
	MISSING_ED25519_PRIVATE_KEY ExitCode = 82
	INVALID_MLDSA65_PRIVATE_KEY ExitCode = 86
	INSECURE_PRIVATE_KEY        ExitCode = 87
	UNTRUSTED_PATH              ExitCode = 89
)

func headlessTasksUsage() string {
	return `
          headlessTasks                     If true, no dedicated graphical session will be available to tasks.
                                            There will also be no reboots between tasks and multiple workers
                                            can be run on the same host. Useful for tasks that don't require
                                            a graphical session, such as software builds. [default: false]`
}

func exitCode82() string {
	return `
    82     Missing ed25519 private key. Did you run generic-worker new-keypairs (or
           new-ed25519-keypair)?`
}

func exitCode86() string {
	return `
    86     The ML-DSA-65 private key mldsa65.key in config setting signingKeysDir is
           invalid.`
}

func exitCode87() string {
	return `
    87     A Chain of Trust private key, or a directory above it, can be read, created or
           replaced by someone other than root (posix) or SYSTEM and Administrators
           (Windows). The worker doesn't fix this itself, since the cause is unknown.`
}

func executableDefault(defaultValue, enabledBy string) string {
	return `
                                            Required if ` + enabledBy + ` is true, as an
                                            absolute path.`
}

func runAfterUserCreationPath() string {
	return `
                                            If set, it must be an absolute path.`
}

func exitCode89() string {
	return `
    89     The config file, a program the worker runs, the working directory, tasksDir,
           cachesDir, downloadsDir, reservedArtifactsDir, a state file in the working
           directory, a directory on the worker's PATH, or a directory above one of
           them, can be changed by someone other than root (posix) or SYSTEM and
           Administrators (Windows). The config file and state files must also be
           unreadable by others, as must cachesDir, downloadsDir and
           reservedArtifactsDir on Windows. Every PATH entry must be an absolute path
           without "..", and a PATH directory that doesn't exist must not be creatable
           by others. The worker doesn't fix this itself, since the cause is unknown.`
}
