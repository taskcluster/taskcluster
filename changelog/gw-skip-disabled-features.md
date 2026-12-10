audience: worker-deployers
level: patch
---
Generic worker no longer initialises disabled features. For example, with `enableChainOfTrust: false` it no longer needs signing keys, `ed25519SigningKeyLocation` or `signingKeysDir`, and with `enableMounts: false` its garbage collector no longer deletes the contents of `cachesDir`. If pruning Docker fails, the garbage collector still evicts caches.
