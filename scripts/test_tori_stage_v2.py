"""Private data-only stage manifest tests; no fixture is executed."""
import hashlib
import json
import os
from pathlib import Path
import struct
import tempfile
import unittest

import tori_stage_v2 as stage

COMMIT = "a" * 40
VERSION = "0.1.0-dev"
TARGET = "linux-x64"
NODE_VERSION = "24.24.0"
GO_PATH = "bin/tori-server"
NODE_ROOT = "node-v24.24.0-linux-x64"


def sha(data):
    return hashlib.sha256(data).hexdigest()


def write(path, data, mode=0o600):
    path.parent.mkdir(mode=0o700, parents=True, exist_ok=True)
    path.write_bytes(data)
    path.chmod(mode)
    return path


def receipt(root, name, value):
    p = write(root / name, json.dumps(value).encode())
    return p, sha(p.read_bytes())


def elf():
    b = bytearray(64)
    b[:6] = b"\x7fELF\x02\x01"
    struct.pack_into("<HH", b, 16, 2, 62)
    return bytes(b)


class StageTests(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.root = Path(self.tmp.name)
        self.go = self.root / "go"
        self.node = self.root / "node"
        self.out = self.root / "combined"
        self.go.mkdir(mode=0o700)
        self.node.mkdir(mode=0o700)
        self.go_data = elf()
        self.node_data = elf() + b"node fixture"
        write(self.go / GO_PATH, self.go_data, 0o700)
        rec = {"role": "go-backend", "path": GO_PATH,
               "size": len(self.go_data), "sha256": sha(self.go_data)}
        self.go_manifest = {"schema_version": 1, "status": "incomplete",
            "release_ready": False, "target": TARGET, "version": VERSION,
            "source_commit": COMMIT, "files": [rec], "missing":
            ["node-runtime", "node-server", "node-workers", "native-dependencies"]}
        write(self.go / "backend-manifest.json", json.dumps(self.go_manifest).encode())
        self.go_proof = {"manifest": self.go_manifest, "source_commit": COMMIT,
            "build_version_input": VERSION, "backend_started": False,
            "native_runtime_verified": False, "release_ready": False,
            "buildinfo": {"goos": "linux", "goarch": "amd64",
                "package": "github.com/yetone/alma/server-go/cmd/alma-server",
                "module": "github.com/yetone/alma/server-go", "cgo_enabled": False,
                "trimpath": True, "embedded_version_verified": False,
                "go_version": "go1.26.0"}}
        write(self.node / "node", self.node_data)
        write(self.node / "LICENSE", b"test-only license")
        selected = {}
        for name, archive_path in (("node", "bin/node"), ("LICENSE", "LICENSE")):
            data = (self.node / name).read_bytes()
            selected[f"{NODE_ROOT}/{archive_path}"] = {"file": name,
                "bytes": len(data), "sha256": sha(data), "private_mode": "0600",
                "archive_executable_mode": name == "node"}
        self.node_proof = {"schema_version": 1, "status": "private-inputs-only",
            "node_version": NODE_VERSION, "runtime_executed": False,
            "release_ready": False, "npm_executed": False, "npm_extracted": False,
            "node_module_abi_declared_by_exact_source": 137,
            "source_commit": "b" * 40, "source_license_sha256": sha(b"test-only license"),
            "manifest_sha256": "a"*64, "keyring_sha256": "b"*64,
            "signed_source_tag_sha1": "c"*40, "keyring_source_commit": "d"*40,
            "clearsigned_fingerprint": "A"*40, "detached_signature_fingerprint": "A"*40,
            "source_tag_signature_fingerprint": "A"*40,
            "source_license_bytes": len(b"test-only license"),
            "outputs": [{"target": TARGET, "archive": NODE_ROOT + ".tar.xz",
                "archive_sha256": "c" * 64, "header": {"format": "ELF64",
                  "machine": "x86_64", "type": "EXEC"},
                "license_matches_after_crlf_normalization": True,
                "license_exact_tagged_source": True,
                "selected": selected}]}
        self.refresh()

    def tearDown(self):
        self.tmp.cleanup()

    def refresh(self):
        self.go_receipt, self.go_sha = receipt(self.root, "go.json", self.go_proof)
        self.node_receipt, self.node_sha = receipt(self.root, "node.json", self.node_proof)

    def args(self):
        return dict(stage_root=self.out, target=TARGET, version=VERSION,
            commit=COMMIT, go_root=self.go, go_receipt=self.go_receipt,
            go_sha=self.go_sha, node_root=self.node, node_receipt=self.node_receipt,
            node_sha=self.node_sha)

    def assemble(self, **kw):
        return stage.assemble(**(self.args() | kw))

    def verify(self, **kw):
        return stage.verify(**(self.args() | kw))

    def rejects(self, **kw):
        with self.assertRaises(stage.StageError):
            self.assemble(**kw)

    def test_partial_data_only_stage(self):
        m = self.assemble()
        self.assertEqual(m, self.verify())
        self.assertFalse(m["release_ready"])
        self.assertFalse(m["runtime_verified"])
        self.assertIn("native-dependencies", m["missing"])
        self.assertIn("node-server", m["missing"])
        self.assertEqual({f["path"] for f in m["files"]},
                         {GO_PATH, "bin/node", "licenses/node/LICENSE"})
        for f in self.out.rglob("*"):
            self.assertEqual(f.stat().st_mode & 0o777, 0o700 if f.is_dir() else 0o600)

    def test_receipt_digest(self):
        self.rejects(node_sha="0" * 64)

    def test_commit(self):
        self.rejects(commit="d" * 40)

    def test_version(self):
        self.rejects(version="0.1.1-dev")

    def test_wrong_target(self):
        self.rejects(target="macos-arm64")

    def test_go_hash(self):
        write(self.go / GO_PATH, self.go_data + b"x", 0o700)
        self.rejects()

    def test_node_hash(self):
        write(self.node / "node", self.node_data + b"x")
        self.rejects()

    def test_symlink(self):
        path = self.node / "node"
        target = write(self.root / "copy", self.node_data)
        path.unlink()
        path.symlink_to(target)
        self.rejects()

    def test_hardlink(self):
        os.link(self.node / "node", self.root / "other")
        self.rejects()

    def test_extra_input_file(self):
        write(self.node / "npm", b"unexpected")
        self.rejects()

    def test_mode(self):
        (self.node / "node").chmod(0o700)
        self.rejects()

    def test_unexpected_go_start(self):
        self.go_proof["backend_started"] = True
        self.refresh()
        self.rejects()

    def test_node_runtime_executed(self):
        self.node_proof["runtime_executed"] = True
        self.refresh()
        self.rejects()

    def test_missing_signing_evidence(self):
        del self.node_proof["manifest_sha256"]
        self.refresh()
        self.rejects()

    def test_conflicting_signing_fingerprint(self):
        self.node_proof["source_tag_signature_fingerprint"] = "B"*40
        self.refresh()
        self.rejects()

    def test_malformed_node_target(self):
        self.node_proof["outputs"][0]["target"] = []
        self.refresh()
        self.rejects()


    def test_node_wrong_arch_even_with_fresh_receipt(self):
        data = bytearray(self.node_data)
        struct.pack_into("<H", data, 18, 183)
        write(self.node / "node", bytes(data))
        s = self.node_proof["outputs"][0]["selected"][f"{NODE_ROOT}/bin/node"]
        s["sha256"] = sha(data)
        self.refresh()
        self.rejects()

    def test_shared_library_is_not_executable(self):
        data = bytearray(self.node_data)
        struct.pack_into("<H", data, 16, 3)
        write(self.node / "node", bytes(data))
        self.node_proof["outputs"][0]["selected"][f"{NODE_ROOT}/bin/node"]["sha256"] = sha(data)
        self.refresh()
        self.rejects()


    def test_duplicate_json_key(self):
        data = b'{"schema_version": 1,' + self.node_receipt.read_bytes()[1:]
        write(self.node_receipt, data)
        self.rejects(node_sha=sha(data))

    def test_path_alias_rejected(self):
        self.rejects(node_root=str(self.node) + "/../node")

    def test_no_write_inside_go_input(self):
        nested = self.go / "new-stage"
        self.rejects(stage_root=nested)
        self.assertFalse(nested.exists())
        self.assertEqual({p.name for p in self.go.iterdir()}, {"bin", "backend-manifest.json"})

    def test_no_write_inside_node_input(self):
        nested = self.node / "new-stage"
        self.rejects(stage_root=nested)
        self.assertFalse(nested.exists())
        self.assertEqual({p.name for p in self.node.iterdir()}, {"node", "LICENSE"})

    def test_no_write_inside_go_bin_input(self):
        nested = self.go / "bin/new-stage"
        self.rejects(stage_root=nested)
        self.assertFalse(nested.exists())
        self.assertEqual({p.name for p in (self.go / "bin").iterdir()}, {"tori-server"})

    def test_no_write_into_receipt_ancestor(self):
        # Existing ancestor: no output may be created here or receipt overwritten.
        self.rejects(stage_root=self.root)
        self.assertTrue(self.go_receipt.exists())
        self.assertTrue(self.node_receipt.exists())
        self.assertFalse((self.root / "backend-manifest.json").exists())

    def test_no_stage_at_receipt(self):
        old = self.go_receipt.read_bytes()
        self.rejects(stage_root=self.go_receipt)
        self.assertEqual(self.go_receipt.read_bytes(), old)

    def test_no_stage_below_receipt_file(self):
        self.rejects(stage_root=self.go_receipt / "new-stage")

    def test_no_stage_alias_inside_input(self):
        alias = self.root / "alias"
        alias.symlink_to(self.node, target_is_directory=True)
        self.rejects(stage_root=alias / "new-stage")
        self.assertFalse((self.node / "new-stage").exists())


    def test_no_lexical_stage_alias_inside_input(self):
        nested = self.node / "new-stage"
        self.rejects(stage_root=str(self.node) + "/../node/new-stage")
        self.assertFalse(nested.exists())

    def test_verify_rejects_receipt_inside_stage_before_parsing(self):
        self.assemble()
        inside = write(self.out / "receipt.json", self.go_receipt.read_bytes())
        with self.assertRaisesRegex(stage.StageError, "stage path overlaps explicit input go_receipt"):
            self.verify(go_receipt=inside)


    def test_existing_stage(self):
        self.out.mkdir()
        self.rejects()

    def test_verify_tamper_manifest(self):
        m = self.assemble()
        m["release_ready"] = True
        write(self.out / "backend-manifest.json", json.dumps(m).encode())
        with self.assertRaises(stage.StageError):
            self.verify()

    def test_verify_extra_file(self):
        self.assemble()
        write(self.out / "secret", b"unexpected")
        with self.assertRaises(stage.StageError):
            self.verify()

    def test_verify_tamper_mode(self):
        self.assemble()
        (self.out / GO_PATH).chmod(0o700)
        with self.assertRaises(stage.StageError):
            self.verify()

    def test_verify_tamper_payload(self):
        self.assemble()
        write(self.out / "bin/node", b"wrong")
        with self.assertRaises(stage.StageError):
            self.verify()

    def compile_inputs(self):
        self.comp = self.root / "compile"
        self.comp.mkdir(mode=0o700)
        self.lib = self.comp / "lib"
        self.lib.mkdir(mode=0o700)
        paths = sorted({"lib/server.mjs", "lib/chunk-ABCDEFGH.mjs"} | stage.WORKERS)
        rows = []
        for path in paths:
            data = b"// inert fixture"
            write(self.comp / path, data)
            rows.append({"role": stage.role_for(path), "path": path, "sha256": sha(data), "size": len(data)})
        externals = sorted(stage.NATIVE_MINIMUM | {"express"})
        edges = {p: [] for p in paths}
        edges["lib/server.mjs"] = ["lib/chunk-ABCDEFGH.mjs"]
        self.comp_proof = {"schema_version": 1, "source_commit": COMMIT,
            "target": TARGET, "version": VERSION, "files": rows,
            "missing": stage.COMPILE_MISSING, "runtime_executed": False, "release_ready": False,
            "dependency_closure": {"resolution_complete": False,
             "external_specifiers": externals, "unresolved_specifiers": externals,
             "native_dependencies": sorted(stage.NATIVE_MINIMUM), "local_edges": edges}}
        return self.compile_args()

    def compile_args(self):
        rec, digest = receipt(self.root, "compile.json", self.comp_proof)
        return {"compile_root": self.comp, "compile_receipt": rec, "compile_sha": digest}

    def test_compiled_stage_still_incomplete(self):
        args = self.compile_inputs()
        m = self.assemble(**args)
        self.assertEqual(m, self.verify(**args))
        self.assertEqual(len(m["files"]), 12)
        self.assertFalse(m["runtime_verified"])
        self.assertFalse(m["release_ready"])
        self.assertNotIn("node-workers", m["missing"])
        self.assertIn("native-dependencies", m["missing"])
        self.assertIn("dependency-closure", m["missing"])
        self.assertFalse(m["dependency_closure"]["resolution_complete"])

    def test_no_write_inside_compile_input(self):
        args = self.compile_inputs()
        nested = self.comp / "lib/new-stage"
        self.rejects(**(args | {"stage_root": nested}))
        self.assertFalse(nested.exists())
        self.assertEqual(len(list(self.lib.iterdir())), 9)


    def test_compile_receipt_hash(self):
        args = self.compile_inputs()
        self.rejects(**(args | {"compile_sha": "1"*64}))

    def test_partial_compile_arguments(self):
        args = self.compile_inputs()
        self.rejects(compile_root=args["compile_root"])

    def test_compile_cross_target_mismatch(self):
        self.compile_inputs()
        self.comp_proof["target"] = "macos-arm64"
        self.rejects(**self.compile_args())

    def test_compile_source_commit_mismatch(self):
        self.compile_inputs()
        self.comp_proof["source_commit"] = "e"*40
        self.rejects(**self.compile_args())

    def test_compile_payload_tamper(self):
        args = self.compile_inputs()
        write(self.comp / "lib/server.mjs", b"wrong")
        self.rejects(**args)

    def test_missing_worker(self):
        args = self.compile_inputs()
        (self.comp / "lib/whisper.worker.js").unlink()
        self.rejects(**args)

    def test_compile_role_alias(self):
        self.compile_inputs()
        self.comp_proof["files"][0]["role"] = "node-server"
        self.rejects(**self.compile_args())

    def test_compile_unexpected_file(self):
        args = self.compile_inputs()
        write(self.comp / "lib/node_modules/package.json", b"{}")
        self.rejects(**args)

    def test_compile_path_traversal(self):
        self.compile_inputs()
        self.comp_proof["files"][0]["path"] = "lib/../server.mjs"
        self.rejects(**self.compile_args())

    def test_compile_claims_complete(self):
        self.compile_inputs()
        self.comp_proof["dependency_closure"]["resolution_complete"] = True
        self.rejects(**self.compile_args())

    def test_compile_false_resolved_specifier(self):
        self.compile_inputs()
        self.comp_proof["dependency_closure"]["unresolved_specifiers"] = []
        self.rejects(**self.compile_args())

    def test_compile_native_dependency_omitted(self):
        self.compile_inputs()
        self.comp_proof["dependency_closure"]["native_dependencies"] = []
        self.rejects(**self.compile_args())

    def test_compile_dependency_path_traversal(self):
        self.compile_inputs()
        c = self.comp_proof["dependency_closure"]
        c["external_specifiers"] = c["unresolved_specifiers"] = ["foo/../../bar"]
        self.rejects(**self.compile_args())

    def test_compile_dangling_local_edge(self):
        self.compile_inputs()
        self.comp_proof["dependency_closure"]["local_edges"]["lib/server.mjs"] = ["lib/missing.mjs"]
        self.rejects(**self.compile_args())

    def test_compile_unreachable_chunk(self):
        self.compile_inputs()
        self.comp_proof["dependency_closure"]["local_edges"]["lib/server.mjs"] = []
        self.rejects(**self.compile_args())

    def test_compile_total_size_bound(self):
        self.compile_inputs()
        for row in self.comp_proof["files"]:
            row["size"] = stage.MAX_PAYLOAD
        self.rejects(**self.compile_args())
        self.assertFalse(self.out.exists())


    def test_compile_receipt_unexpected_key(self):
        self.compile_inputs()
        self.comp_proof["extra"] = 1
        self.rejects(**self.compile_args())

    def test_compile_worker_path_alias(self):
        self.compile_inputs()
        self.comp_proof["files"][0]["path"] = "lib/WHISPER.worker.js"
        self.rejects(**self.compile_args())


if __name__ == "__main__":
    unittest.main()
