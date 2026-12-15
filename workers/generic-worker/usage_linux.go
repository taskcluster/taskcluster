package main

func disableNativePayloads() string {
	return `
          disableNativePayloads             Disables native Generic Worker payloads. D2G should be
                                            enabled (d2gConfig.enableD2G) when this is set to true.
                                            Tasks submitted with native payloads will be resolved
                                            as exception/malformed-payload. [default: false]`
}

func d2gConfig() string {
	return `
          d2gConfig                         D2G-specific (Docker Worker to Generic Worker payload
                                            transformation) configuration. This allows finer tuning
                                            of the internal D2G payload translation. Available
                                            config with provided defaults:
                                              * enableD2G - Enables D2G. [default: false]
                                              * allowChainOfTrust - Allows Chain of Trust. [default: true]
                                              * allowDisableSeccomp - Allows disabling Seccomp. [default: true]
                                              * allowGPUs - Allows the use of NVIDIA GPUs. [default: false]
                                              * allowHostSharedMemory - Allows Host Shared Memory. [default: true]
                                              * allowInteractive - Allows Interactive. [default: true]
                                              * allowKVM - Allows KVM. [default: true]
                                              * allowLoopbackAudio - Allows Loopback Audio. [default: true]
                                              * allowLoopbackVideo - Allows Loopback Video. [default: true]
                                              * allowPrivileged - Allows Privileged. [default: true]
                                              * allowPtrace - Allows Ptrace. [default: true]
                                              * allowTaskclusterProxy - Allows Taskcluster Proxy. [default: true]
                                              * gpus - The NVIDIA GPUs to make available to the running container.
                                                Only used if allowGPUs is true. [default: "all"]
                                              * logTranslation (unused) - Logs the D2G-translated task definition to the task logs.
                                                [default: true]
          dockerExecutable                  Absolute path of the docker client, used for every
                                            docker command the worker runs when D2G is enabled.
                                            The multiuser engine requires it when
                                            d2gConfig.enableD2G is true. The insecure engine
                                            looks up docker in PATH if it is not set.`
}

func loopbackDeviceNumbers() string {
	return `
          loopbackAudioDeviceNumber         The audio loopback device number. The resulting devices inside /dev/snd
                                            will take the form controlC<DEVICE_NUMBER>, pcmC<DEVICE_NUMBER>D0c,
                                            pcmC<DEVICE_NUMBER>D0p, pcmC<DEVICE_NUMBER>D1c, pcmC<DEVICE_NUMBER>D1p
                                            where <DEVICE_NUMBER> is an integer between 0 and 31.
                                            [default: 16]
          loopbackVideoDeviceNumber         The video loopback device number. Its value will take the form
                                            /dev/video<DEVICE_NUMBER> where <DEVICE_NUMBER> is an integer
                                            between 0 and 255. This setting may be used to change it.
                                            [default: 0]`
}

func requiredDockerDiskSpace() string {
	return `
          requiredDockerDiskSpaceMegabytes  When D2G is enabled and no tasks are running, the
                                            garbage collector will prune unused docker resources
                                            if fewer than this number of megabytes of disk space
                                            are available in the docker data-root, which may be
                                            on a different filesystem than tasksDir. If it is on
                                            the same filesystem, this should not be lower than
                                            requiredDiskSpaceMegabytes. If zero,
                                            requiredDiskSpaceMegabytes is used. [default: 0]`
}
