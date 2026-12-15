audience: developers
level: silent
reference: issue 6378
---
`jsonschema2go` now supports opt-in `oneOf` code generation (`EnableOneOf`), emitting a sealed Go interface, `Unmarshal<Type>` variant dispatcher derived from schema `required` keys and allowed properties, and `UnmarshalJSON` on enclosing structs. `gw-codegen` enables this for Generic Worker and `d2g`, removing the hand-written `json.RawMessage` union decoding in `mounts_feature.go` and `tools/d2g`.
