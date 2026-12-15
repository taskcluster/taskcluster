package genericworker

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestProgramFromCommandLine(t *testing.T) {
	files := map[string]bool{
		`C:\nssm\nssm.exe`:                           true,
		`C:\Program Files\gw\generic-worker.exe`:     true,
		`C:\Program Files\gw dir\generic-worker.exe`: true,
		`C:\gw\generic-worker`:                       true,
		`C:\gw\generic-worker.exe`:                   true,
	}
	exists := func(p string) bool { return files[p] }
	for _, tc := range []struct {
		name, cmdline, want string
	}{
		{"quoted", `"C:\nssm\nssm.exe"`, `C:\nssm\nssm.exe`},
		{"quoted with args", `"C:\Program Files\gw\generic-worker.exe" run --config x`, `C:\Program Files\gw\generic-worker.exe`},
		{"unquoted", `C:\nssm\nssm.exe`, `C:\nssm\nssm.exe`},
		{"unquoted with args", `C:\nssm\nssm.exe -foo`, `C:\nssm\nssm.exe`},
		{"unquoted with tab before args", "C:\\nssm\\nssm.exe\t-foo", `C:\nssm\nssm.exe`},
		// as the Service Control Manager does, try each space in turn
		{"unquoted with spaces", `C:\Program Files\gw\generic-worker.exe run --config x`, `C:\Program Files\gw\generic-worker.exe`},
		{"unquoted with spaces, no extension", `C:\Program Files\gw dir\generic-worker run`, `C:\Program Files\gw dir\generic-worker.exe`},
		// Windows adds .exe to a program without an extension, quoted or not,
		// even if a file without the extension exists
		{"quoted, no extension", `"C:\nssm\nssm" -x`, `C:\nssm\nssm.exe`},
		{"unquoted, no extension, extensionless file exists", `C:\gw\generic-worker run`, `C:\gw\generic-worker.exe`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := programFromCommandLine(tc.cmdline, exists)
			require.NoError(t, err)
			require.Equal(t, tc.want, got)
		})
	}
	for _, cmdline := range []string{``, `"C:\unterminated`, `C:\no\such\program.exe arg`} {
		_, err := programFromCommandLine(cmdline, exists)
		require.Error(t, err, cmdline)
	}
}
