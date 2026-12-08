audience: worker-deployers
level: major
---
Generic Worker can now also sign Chain of Trust artifacts with ML-DSA-65, a post-quantum signature scheme, as well as ed25519. If config setting `signingKeysDir` contains `mldsa65.key`, the worker uploads `public/chain-of-trust.json.mldsa65.sig` alongside `public/chain-of-trust.json.sig`. Without that key, behaviour is unchanged.

The new `generic-worker new-keypairs --dir DIR` command creates any missing keys in `DIR` (`ed25519.key`, `mldsa65.key`, and matching `.pub` files) without overwriting existing ones. `signingKeysDir` can replace `ed25519SigningKeyLocation`, which still works and takes precedence for the ed25519 key.

**Upgrading:** the multiuser engine now refuses to start (exit code 87) if a Chain of Trust private key, or any directory above it, could be read, created or replaced by anyone other than root (posix) or SYSTEM and Administrators (Windows). It no longer takes ownership of the key and fixes its permissions at startup. `new-keypairs` and `new-ed25519-keypair` now create keys that only root (or SYSTEM and Administrators) can read, and refuse to write them to directories that fail the same check, so run them as root or as an Administrator.
