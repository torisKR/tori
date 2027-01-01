# Exact Windows Node link input (compile input only)

The verified Node v24.24.0 runtime and Windows x64 import library can be paired
without loading either binary. A reviewed private source-input receipt records
the exact official signed manifest, the release signature verification and the
raw byte hashes. No binary or private receipt is included in this repository.
Neither this check nor matching symbols proves a compiled addon, target OS
runtime, installer or release.

The previously independently verified
[Node release checksum manifest](https://nodejs.org/dist/v24.24.0/SHASUMS256.txt)
has SHA-256 `b32739fdcdf461db1b6a446350f9fbc8fe147e65bc38976015c6553181de21cb`.
Its detached signature was reverified against the existing reviewed Node
release primary key fingerprint
`5BE8A3F6C8A5C01D106C0AD820B1A390B168D356`. The read-only verifier binds the
exact already-verified manifest bytes, not an arbitrary checksum file.

| Signed member | Verified bytes | SHA-256 |
| --- | ---: | --- |
| `win-x64/node.exe` | 91,081,032 | `48d1892809ac34d21aed7b21b3fbf6d6a4273b34a6637215e02f2d8fcefcb38e` |
| `win-x64/node.lib` | 2,988,566 | `a0a84aa03917b578d286010b7521837e9ff1136ffb2e4a406c14316c33fd06f7` |

Static verification of the actual PE32+ AMD64 executable found exactly
9,656 named exports. The actual COFF AMD64 import library contains 9,661
archive members; all 9,656 unique short import target names match the
paired Node executable exports exactly, including required Node-API and
module-registration symbols. The sorted name inventory has SHA-256
`ee318d0b7a9b795a3357dcce5442116eb3cd807a4e6f7d098cf2914b178f28bc`.
The Node header module ABI 137 is separately pinned by the reviewed native
addon source gate; matching exports does not prove ABI compatibility of a
future compiled addon.

Use only already independently acquired official inputs:

```sh
python3 -B tools/tori_windows_node_link_input.py \
 --manifest <absolute-exact-reviewed-SHASUMS256.txt> \
 --node-exe <absolute-exact-official-node.exe> \
 --node-lib <absolute-exact-official-node.lib>
```

Omit `--node-lib` to verify the exact runtime and expected import-library
pin without claiming import-library bytes are present. The script refuses
linked, aliased, changed, oversized, mismatched or malformed inputs before
reporting static verified facts. It does not download, execute or link
any binary. It does not resolve compiler tools or signing credentials.

The import library remains a private **compile input**, not an approved
redistribution or installer payload. Any future nativepack build must bind
the exact supplied runtime, signed-header inventory, import-library digest,
reviewed MSVC compiler/linker/CRT and Windows SDK inputs, and actual
target-specific build and runtime validation into its independently verified
payload manifest. NSIS/SignTool and installer evidence are separate.
The existing native CD readiness gate remains blocked.

```sh
python3 -B -m unittest discover -s tools -p test_tori_windows_node_link_input.py
```
