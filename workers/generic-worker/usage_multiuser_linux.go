//go:build multiuser

package main

func enableTaskFeatures() string {
	return `
          enableInteractive                 Enables the Interactive feature to be used in the
                                            task payload. [default: true]
          enableLoopbackAudio               Enables the Loopback Audio feature to be used in the
                                            task payload. [default: true]
          enableLoopbackVideo               Enables the Loopback Video feature to be used in the
                                            task payload. [default: true]
          enableRunTaskAsCurrentUser        Enables the Run Task As Current User feature to be
                                            used in the task payload. Automatically disabled
                                            when capacity > 1 to preserve task isolation.
                                            [default: true]`
}

func exitCode83() string {
	return ""
}

func customTargetsSummary() string {
	return "\n    generic-worker launch-agent"
}

func customTargets() string {
	return "\n    launch-agent                            Run the experimental graphical session agent."
}
