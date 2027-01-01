"""Synthetic source-inventory and plan contract tests, no compiled code loading."""
import hashlib
import json
import os
from pathlib import Path
import struct
import tempfile
import unittest
from unittest.mock import patch

import tori_native_addon_source_gate as gate


class PlanTests(unittest.TestCase):
    def test_exact_four_plans_are_blocked_and_no_legacy_opaque_inputs(self):
        p = gate.pins()
        self.assertEqual(p["node"]["module_abi"], 137)
        self.assertEqual(p["node"]["napi_max"], 10)
        self.assertEqual(p["pty"]["source_member_cdn_matches"], 29)
        self.assertFalse(p["pty"]["source_archive_exact"])
        self.assertTrue(p["sqlite"]["source_archive_exact"])
        curated = p["pty"]["curated_published_js"]
        self.assertEqual((curated["member_count"], curated["total_js_bytes"]), (13, 54873))
        self.assertEqual(sum(x["size"] for x in curated["files"]), 54873)
        self.assertEqual(curated["proof_sha256"], "b4ca9a48eac9e82cda53c53ef6184448c58c18510b2589a0c4b01c79a46a1686")
        self.assertTrue(curated["exact_published_text_match"])
        for key in ("source_transpile_exact_match", "npm_archive_equivalent", "materializer_approved", "runtime_verified", "release_ready"):
            self.assertFalse(curated[key])
        for t in gate.TARGETS:
            for c in gate.COMPONENTS:
                with self.subTest(target=t, component=c):
                    v = gate.build_plan(t, c, p)
                    self.assertEqual(v["status"], "blocked-source-only-native-plan")
                    for key in ("approved_toolchain", "output_created", "build_authorized", "native_build_verified", "runtime_verified", "release_ready"):
                        self.assertIs(v[key], False)
                    raw = json.dumps(v["compiler_argv_plan"])
                    for forbidden in ("prebuilds/", "conpty.dll", "OpenConsole.exe", "npm", "node-gyp", "winpty-agent", "curl"):
                        self.assertNotIn(forbidden, raw)
                    if t == "macos-arm64":
                        self.assertIn("-mmacosx-version-min=13.5", raw)
                        self.assertIn("arm64", raw)
                        self.assertNotIn("-lutil", raw)
                    else:
                        self.assertIn("/MACHINE:X64", raw)
                        self.assertIn("@verified-node-import-lib", raw)
                    if c == "pty":
                        evidence = v["published_wrapper_text_evidence"]
                        self.assertEqual((evidence["member_count"], evidence["total_js_bytes"]), (13, 54873))
                        self.assertTrue(evidence["exact_published_text_match"])
                        for field in ("source_transpile_exact_match", "npm_archive_equivalent", "materializer_approved", "runtime_verified"):
                            self.assertFalse(evidence[field])
                    else:
                        self.assertNotIn("published_wrapper_text_evidence", v)
                    outputs = [x["path"] for x in v["expected_compile_outputs"]]
                    if c == "sqlite":
                        self.assertEqual(outputs, ["better_sqlite3.node"])
                    elif t == "macos-arm64":
                        self.assertEqual(outputs, ["pty.node", "spawn-helper"])
                    else:
                        self.assertEqual(outputs, ["conpty.node", "conpty_console_list.node"])
                        self.assertTrue(any("WinPTY" in x for x in v["holds"]))

    def test_hard_refusal_before_any_file_or_command(self):
        with patch.object(gate, "pins", side_effect=AssertionError("must not read pins")), patch.object(gate, "file_record", side_effect=AssertionError("must not read paths")), patch("builtins.print") as output:
            for op in ("readiness", "build", "verify-release-candidate"):
                self.assertEqual(gate.main([op, "--artifact", "/never-read", "--force"]), 2)
                self.assertFalse(json.loads(output.call_args.args[0])["release_ready"])

    def test_pins_hash_rejects_unreviewed_change(self):
        with tempfile.TemporaryDirectory() as temp:
            path = Path(temp) / "pins.json"
            path.write_text("{}")
            with patch.object(gate, "PINS_PATH", path), self.assertRaisesRegex(gate.Blocked, "pins changed"):
                gate.pins()


class SourceTests(unittest.TestCase):
    def fixtures(self, root):
        s, h, lock = root/"source", root/"headers", root/"lock"
        s.mkdir()
        h.mkdir()
        (s/"src").mkdir()
        (s/"src/a.cpp").write_text("synthetic source only")
        (h/"node_version.h").write_text("#define NODE_MODULE_VERSION 137\n#define NODE_API_SUPPORTED_VERSION_MAX 10\n")
        lock.write_text("synthetic lock; not real authority")
        sr, hr = gate.inventory(s), gate.inventory(h)
        return s,h,lock,{"lock_sha256":hashlib.sha256(lock.read_bytes()).hexdigest(),
                         "sqlite":{"source_commit":"a"*40,"selected_files":sr,"inventory_sha256":gate.canonical_hash(sr),"source_archive_exact":True},
                         "node":{"header_count":len(hr),"header_inventory_sha256":gate.canonical_hash(hr)}}

    def test_actual_synthetic_source_hashes_and_headers(self):
        with tempfile.TemporaryDirectory() as temp:
            s,h,l,p=self.fixtures(Path(temp))
            r=gate.verify_inputs("sqlite",s,h,l,p)
            self.assertEqual(r["source_members"],1)
            self.assertEqual(r["headers_members"],1)
            self.assertFalse(r["native_build_verified"])
            self.assertFalse(r["release_ready"])

    def test_lock_source_header_unknown_directory_symlink_hardlink(self):
        for case in ("lock", "source", "header", "extra", "emptydir", "symlink", "hardlink", "case", "header-other-abi"):
            with self.subTest(case=case), tempfile.TemporaryDirectory() as temp:
                root=Path(temp);s,h,l,p=self.fixtures(root)
                if case=="lock": l.write_text("changed")
                elif case=="source": (s/"src/a.cpp").write_text("changed")
                elif case=="header": (h/"node_version.h").write_text("changed")
                elif case=="extra": (s/"prebuild.node").write_text("fake")
                elif case=="emptydir": (s/"empty").mkdir()
                elif case=="symlink": (s/"alias").symlink_to(s/"src/a.cpp")
                elif case=="hardlink": os.link(s/"src/a.cpp",root/"alias")
                elif case=="case": (s/"src/A.cpp").write_text("different")
                elif case=="header-other-abi":
                    (h/"node_version.h").write_text("#define NODE_MODULE_VERSION 136\n#define NODE_API_SUPPORTED_VERSION_MAX 9\n")
                    p["node"]["header_inventory_sha256"]=gate.canonical_hash(gate.inventory(h))
                with self.assertRaises(gate.Blocked):
                    gate.verify_inputs("sqlite",s,h,l,p)

    def test_prior_linux_exact_byte_recheck_only(self):
        with tempfile.TemporaryDirectory() as temp:
            path=Path(temp)/"synthetic.node"
            raw=bytearray(64)
            raw[:6]=b"\x7fELF\x02\x01"
            struct.pack_into("<HH",raw,16,3,62)
            path.write_bytes(raw)
            p={"sqlite":{"source_archive_exact":True,"linux_compile_only":{"size":len(raw),"sha256":hashlib.sha256(raw).hexdigest(),
                "proof_sha256":"a"*64,"registration_symbol":"node_register_module_v137","module_abi":137,"elf_version_requirements":[]}}}
            r=gate.recheck_prior_linux("sqlite",path,p)
            self.assertFalse(r["distribution_compatible"])
            self.assertFalse(r["release_ready"])
            raw[-1]=1;path.write_bytes(raw)
            with self.assertRaisesRegex(gate.Blocked,"bytes differ"):
                gate.recheck_prior_linux("sqlite",path,p)
            struct.pack_into("<H",raw,18,183);path.write_bytes(raw)
            p["sqlite"]["linux_compile_only"]["sha256"]=hashlib.sha256(raw).hexdigest()
            with self.assertRaisesRegex(gate.Blocked,"not ELF64"):
                gate.recheck_prior_linux("sqlite",path,p)


if __name__ == "__main__":
    unittest.main()
