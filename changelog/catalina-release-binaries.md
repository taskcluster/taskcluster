audience: worker-deployers
level: minor
---
Releases now include darwin/amd64 binaries for macOS 10.15 Catalina: `generic-worker-multiuser-darwin-amd64-catalina`, `generic-worker-insecure-darwin-amd64-catalina`, `livelog-darwin-amd64-catalina`, `start-worker-darwin-amd64-catalina` and `taskcluster-proxy-darwin-amd64-catalina`. Go 1.25 and later no longer run on macOS 10.15, so these are built with a Go toolchain patched to use the certificate chain API that Go 1.24 used.
