package host

import (
	"log"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows"
)

// SystemProgram returns the absolute path of the program at relPath under the
// Windows system directory (normally C:\Windows\System32).
func SystemProgram(relPath string) string {
	dir, err := windows.GetSystemDirectory()
	if err != nil {
		// Can't happen in practice; GetSystemDirectory only fails if its
		// buffer is too small, which x/sys/windows handles.
		panic(err)
	}
	return filepath.Join(dir, relPath)
}

// PowerShell returns the absolute path of Windows PowerShell.
func PowerShell() string {
	return SystemProgram(`WindowsPowerShell\v1.0\powershell.exe`)
}

func ImmediateReboot() {
	log.Println("Immediate reboot being issued...")
	err := Run(SystemProgram("shutdown.exe"), "/r", "/t", "3", "/c", "generic-worker requested reboot")
	if err != nil {
		log.Fatal(err)
	}
}

// EscapePowerShellSingleQuote escapes single quotes for use inside a
// PowerShell single-quoted string by doubling them (e.g. "it's" → "it”s").
func EscapePowerShellSingleQuote(s string) string {
	return strings.ReplaceAll(s, "'", "''")
}

func ImmediateShutdown(cause string) {
	log.Println("Immediate shutdown being issued...")
	err := Run(SystemProgram("shutdown.exe"), "/s", "/t", "3", "/c", cause)
	if err != nil {
		log.Fatal(err)
	}
}
