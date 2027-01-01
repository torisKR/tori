import hashlib
import io
from pathlib import Path
import tarfile
import tempfile
import unittest
from unittest import mock

import tori_windows_better_sqlite_fixture as f

def pinned(name, raw):
    return {"path": name, "size": len(raw), "sha256": hashlib.sha256(raw).hexdigest(),
            "source_blob_sha1": hashlib.sha1(b"blob " + str(len(raw)).encode() + b"\0" + raw).hexdigest()}

def archive(entries):
    stream = io.BytesIO()
    with tarfile.open(fileobj=stream, mode="w:gz") as out:
        for name, raw, kind in entries:
            m = tarfile.TarInfo("package/" + name)
            m.type = kind
            if kind == tarfile.REGTYPE:
                m.size = len(raw)
                out.addfile(m, io.BytesIO(raw))
            else:
                m.linkname = "package/another"
                out.addfile(m)
    return stream.getvalue()

class ArchiveFixtureTests(unittest.TestCase):
    def test_exact_public_proof_metadata(self):
        p = f.pins()
        self.assertEqual(len(p["all_members"]), 29)
        self.assertEqual(len(p["source_members"]), 10)
        self.assertEqual(len(p["wrapper_members"]), 13)
        self.assertIn("SQLITE_ENABLE_FTS5", p["sqlite_defines"])
        self.assertFalse(p["release_ready"])
        self.assertFalse(p["production_ready"])

    def test_inert_text_verification_and_private_materialization(self):
        raw = b"reviewed text\n"
        valid = archive([("lib/input.js", raw, tarfile.REGTYPE)])
        checked = f.verify_members(valid, [pinned("lib/input.js", raw)])
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp) / "source"
            f.materialize(root, ["lib/input.js"], checked)
            self.assertEqual((root / "lib/input.js").read_bytes(), raw)
            with self.assertRaises(f.Refused):
                f.materialize(root, ["lib/input.js"], checked)

    def test_archive_member_failures(self):
        good = b"fixture text"
        row = pinned("lib/input.js", good)
        for bad in [
            archive([("lib/input.js", b"tampered txt", tarfile.REGTYPE)]),
            archive([("lib/input.js", good, tarfile.REGTYPE), ("other", b"x", tarfile.REGTYPE)]),
            archive([("lib/input.js", b"", tarfile.SYMTYPE)]),
            archive([("lib/input.js", b"", tarfile.LNKTYPE)]),
            archive([("../input.js", good, tarfile.REGTYPE)]),
            archive([("lib/input.js", good, tarfile.REGTYPE), ("lib/Input.js", good, tarfile.REGTYPE)]),
            archive([("lib/input.js", good, tarfile.REGTYPE), ("lib/input.js", good, tarfile.REGTYPE)]),
            archive([]),
        ]:
            with self.subTest():
                with self.assertRaises(f.Refused):
                    f.verify_members(bad, [row])

    def test_pins_reject_duplicate_case_and_non_text(self):
        raw = b"\xff"
        with self.assertRaises(f.Refused):
            f.rows_by_name([pinned("a", b"a"), pinned("A", b"b")])
        with self.assertRaises(UnicodeDecodeError):
            f.verify_members(archive([("a", raw, tarfile.REGTYPE)]), [pinned("a", raw)])
        raw = b"a\0b"
        with self.assertRaises(f.Refused):
            f.verify_members(archive([("a", raw, tarfile.REGTYPE)]), [pinned("a", raw)])

    def test_pins_reject_wrong_git_blob(self):
        raw = b"fixture"
        row = pinned("file", raw)
        row["source_blob_sha1"] = "0" * 40
        with self.assertRaises(f.Refused):
            f.verify_members(archive([("file", raw, tarfile.REGTYPE)]), [row])

    def test_exact_archive_identity_refuses_before_parse(self):
        with self.assertRaises(f.Refused):
            f.verify_archive_identity(b"not the reviewed archive")

    def test_source_hash_drift_before_helper_eval(self):
        with tempfile.TemporaryDirectory() as tmp:
            path = Path(tmp) / "helper.py"
            path.write_bytes(b"not evaluated")
            with self.assertRaises(f.Refused):
                f.read_exact(path, "0" * 64, 1024)
            with mock.patch.object(f, "ABI_DRIVER", path):
                with self.assertRaises(f.Refused):
                    f.load_driver()

    def test_exact_reviewed_helper_hash_and_contract(self):
        driver = f.load_driver()
        self.assertEqual(driver.WINDOWS_EXE[0], 91081032)
        self.assertEqual(driver.WINDOWS_LIB[0], 2988566)
        self.assertEqual(driver.HEADER_INVENTORY,
                         "0f5daa6e5164833b458e117bc9e6856583de809af20d2710f89fd2debdfa04ec")
        self.assertTrue(callable(driver.trusted_context))

class NativePlanTests(unittest.TestCase):
    def test_fixed_windows_tool_argv_no_package_lifecycle(self):
        tools = {"cl": Path("C:/fixture/cl.exe"), "link": Path("C:/fixture/link.exe")}
        root = Path("C:/fixture")
        p = f.pins()
        plan = f.compile_plan(tools, root/"headers", root/"source", root/"out",
                              root/"node.lib", root/"kernel32.lib", p["sqlite_defines"])
        self.assertEqual([name for name, _ in plan], ["compile-sqlite-amalgamation",
            "compile-locked-better-sqlite3", "link-locked-better-sqlite3"])
        a = [str(v) for v in plan[0][1]]
        b = [str(v) for v in plan[1][1]]
        c = [str(v) for v in plan[2][1]]
        self.assertTrue(all("/D"+value in a for value in p["sqlite_defines"]))
        self.assertIn("/MD", a)
        self.assertIn("/MD", b)
        self.assertIn("/Zc:__cplusplus", b)
        self.assertIn("/std:c++20", b)
        self.assertIn("/MACHINE:X64", c)
        self.assertEqual(c[-2:], [str(root/"node.lib"), str(root/"kernel32.lib")])
        self.assertNotIn("npm", " ".join(a+b+c))
        self.assertNotIn("node-gyp", " ".join(a+b+c))
        self.assertNotIn("test_extension", " ".join(a+b+c))

    def test_smoke_scope_does_not_claim_application_or_release(self):
        p = f.smoke_expected()
        self.assertTrue(p["explicitNativeBinding"])
        self.assertTrue(p["inMemoryOnly"])
        self.assertFalse(p["normalBindingResolutionVerified"])
        self.assertFalse(p["actualAppRuntimeVerified"])
        self.assertFalse(p["releaseReady"])

if __name__ == "__main__":
    unittest.main()
