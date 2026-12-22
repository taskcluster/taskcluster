package host

func failingCommand() []string {
	return []string{SystemProgram("cmd.exe"), "/c", "echo kaboom & exit 1"}
}

func successfulCommand() []string {
	return []string{SystemProgram("cmd.exe"), "/c", "exit 0"}
}
