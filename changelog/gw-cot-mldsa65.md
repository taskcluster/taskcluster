audience: worker-deployers
level: minor
---
Generic Worker can now also sign Chain of Trust artifacts with ML-DSA-65, a post-quantum signature scheme, as well as ed25519. If config setting `signingKeysDir` contains `mldsa65.key`, the worker uploads `public/chain-of-trust.json.mldsa65.sig` alongside `public/chain-of-trust.json.sig`. Without that key, behaviour is unchanged.

The new `generic-worker new-keypairs --dir DIR` command creates any missing keys in `DIR` (`ed25519.key`, `mldsa65.key`, and matching `.pub` files) without overwriting existing ones. `signingKeysDir` can replace `ed25519SigningKeyLocation`, which still works and takes precedence for the ed25519 key.
