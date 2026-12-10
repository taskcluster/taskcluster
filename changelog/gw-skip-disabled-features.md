audience: worker-deployers
level: patch
---
Generic worker no longer initialises disabled features. For example, with `enableChainOfTrust: false` it no longer needs a signing key or `ed25519SigningKeyLocation`, and with `enableMounts: false` its garbage collector no longer deletes the contents of `cachesDir`. D2G now removes Docker containers and networks leaked by earlier worker runs even when `enableTaskclusterProxy` is false.
