audience: admins
level: patch
reference: issue 7836
---
Worker-manager now includes Azure providers whose setup failed at startup when deciding which providers `workerScannerAzure` scans. Previously such a provider was scanned by `workerScanner` instead, until the service was restarted.
