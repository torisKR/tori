"""Synthetic, offline proof tests; no native addon or package JS is executed."""
import base64
import hashlib
import io
import json
import os
from unittest.mock import patch
from pathlib import Path
import struct
import tarfile
import tempfile
import unittest

import tori_sqlite_runtime_component as stage


def sha(data):
    return hashlib.sha256(data).hexdigest()


def git_blob(data):
    return hashlib.sha1(f"blob {len(data)}\0".encode() + data).hexdigest()


def integrity(data):
    return "sha512-" + base64.b64encode(hashlib.sha512(data).digest()).decode()


def tar_bytes(rows):
    out = io.BytesIO()
    with tarfile.open(fileobj=out, mode="w:gz") as t:
        for name, data, kind, mode in rows:
            m = tarfile.TarInfo(name)
            m.type = kind
            m.mode = mode
            if kind == tarfile.REGTYPE:
                m.size = len(data)
                t.addfile(m, io.BytesIO(data))
            else:
                m.linkname = "package/x"
                t.addfile(m)
    return out.getvalue()


def row(name, data):
    return {"name": name, "size": len(data), "sha256": sha(data),
            "blob": git_blob(data)}


def minimal_elf(symbol=b"node_register_module_v137", machine=62, etype=3, rpath=False):
    # Synthetic static ELF metadata, no functioning code or instructions.
    strings = b"\0" + symbol + b"\0libc.so.6\0GLIBC_2.38\0"
    symoff = 1
    liboff = strings.index(b"libc.so.6")
    veroff = strings.index(b"GLIBC_2.38")
    shstr = b"\0.shstrtab\0.dynstr\0.dynsym\0.dynamic\0.gnu.version_r\0.text\0"
    names = [b"", b".shstrtab", b".dynstr", b".dynsym", b".dynamic", b".gnu.version_r", b".text"]
    sym = bytes(24) + struct.pack("<IBBHQQ", symoff, 0x12, 0, 6, 1, 1)
    dyn = struct.pack("<qQ", 1, liboff)
    if rpath:
        dyn += struct.pack("<qQ", 29, liboff)
    dyn += struct.pack("<qQ", 0, 0)
    ver = struct.pack("<HHIII", 1, 1, liboff, 16, 0) + struct.pack("<IHHII", 0, 0, 2, veroff, 0)
    raw = bytearray(64)
    sections = [bytes(64)]
    for i, (data, typ, link, info, entsize) in enumerate(
        [(shstr, 3, 0, 0, 0), (strings, 3, 0, 0, 0),
         (sym, 11, 2, 1, 24), (dyn, 6, 2, 0, 16), (ver, 0x6ffffffe, 2, 1, 0), (b"\0", 1, 0, 0, 0)], 1):
        off = len(raw)
        raw += data
        sections.append(struct.pack("<IIQQQQIIQQ", shstr.index(names[i]), typ, 6 if i == 6 else 0, 1 if i == 6 else 0,
                                    off, len(data), link, info, 1, entsize))
    sectionoff = len(raw)
    raw += b"".join(sections)
    ident = b"\x7fELF\x02\x01\x01" + bytes(9)
    struct.pack_into("<16sHHIQQQIHHHHHH", raw, 0, ident, etype, machine, 1, 0, 0,
                     sectionoff, 0, 64, 0, 0, 64, len(sections), 1)
    return bytes(raw)


class ArchiveTests(unittest.TestCase):
    def test_exact_regular_data(self):
        b = b"original"
        raw = tar_bytes([("package/x", b, tarfile.REGTYPE, 0o644)])
        self.assertEqual(stage.archive_members(raw, [row("x", b)]), {"x": b})

    def test_symlink(self):
        raw = tar_bytes([("package/x", b"", tarfile.SYMTYPE, 0o644)])
        with self.assertRaises(stage.StageError): stage.archive_members(raw, [row("x", b"")])

    def test_hardlink(self):
        raw = tar_bytes([("package/x", b"", tarfile.LNKTYPE, 0o644)])
        with self.assertRaises(stage.StageError): stage.archive_members(raw, [row("x", b"")])

    def test_traversal(self):
        raw = tar_bytes([("package/../x", b"x", tarfile.REGTYPE, 0o644)])
        with self.assertRaises(stage.StageError): stage.archive_members(raw, [row("../x", b"x")])

    def test_absolute_path(self):
        raw = tar_bytes([("/package/x", b"x", tarfile.REGTYPE, 0o644)])
        with self.assertRaises(stage.StageError): stage.archive_members(raw, [row("x", b"x")])

    def test_case_alias(self):
        raw = tar_bytes([("package/x", b"x", tarfile.REGTYPE, 0o644),
                         ("package/X", b"x", tarfile.REGTYPE, 0o644)])
        with self.assertRaises(stage.StageError): stage.archive_members(raw, [row("x", b"x"), row("X", b"x")])

    def test_unexpected_member(self):
        raw = tar_bytes([("package/x", b"x", tarfile.REGTYPE, 0o644),
                         ("package/extra", b"e", tarfile.REGTYPE, 0o644)])
        with self.assertRaises(stage.StageError): stage.archive_members(raw, [row("x", b"x")])

    def test_duplicate_member(self):
        raw = tar_bytes([("package/x", b"x", tarfile.REGTYPE, 0o644)]*2)
        with self.assertRaises(stage.StageError): stage.archive_members(raw, [row("x", b"x")])

    def test_setuid_mode(self):
        raw = tar_bytes([("package/x", b"x", tarfile.REGTYPE, 0o4755)])
        with self.assertRaises(stage.StageError): stage.archive_members(raw, [row("x", b"x")])

    def test_group_writable_mode(self):
        raw = tar_bytes([("package/x", b"x", tarfile.REGTYPE, 0o664)])
        with self.assertRaises(stage.StageError): stage.archive_members(raw, [row("x", b"x")])

    def test_unexpected_executable_archive_payload(self):
        raw = tar_bytes([("package/x", b"x", tarfile.REGTYPE, 0o755)])
        with self.assertRaises(stage.StageError):
            stage.archive_members(raw,[row("x",b"x")])

    def test_pax_header_is_not_reviewed_regular_member(self):
        out=io.BytesIO()
        with tarfile.open(fileobj=out,mode="w:gz",format=tarfile.PAX_FORMAT) as t:
            member=tarfile.TarInfo("package/x")
            member.size=1
            member.mode=0o644
            member.pax_headers={"comment":"unreviewed extension"}
            t.addfile(member,io.BytesIO(b"x"))
        with self.assertRaises(stage.StageError): stage.archive_members(out.getvalue(),[row("x",b"x")])

    def test_decompressed_stream_limit(self):
        raw = tar_bytes([("package/x", b"x", tarfile.REGTYPE, 0o644)])
        with patch.object(stage,"MAX_TAR",100):
            with self.assertRaises(stage.StageError): stage.archive_members(raw,[row("x",b"x")])


    def test_member_digest_mismatch(self):
        raw = tar_bytes([("package/x", b"x", tarfile.REGTYPE, 0o644)])
        with self.assertRaises(stage.StageError): stage.archive_members(raw, [row("x", b"y")])

    def test_source_git_blob_mismatch(self):
        raw = tar_bytes([("package/x", b"x", tarfile.REGTYPE, 0o644)])
        with self.assertRaises(stage.StageError):
            stage.archive_members(raw, [row("x", b"x") | {"blob": "a"*40}])

    def test_member_missing(self):
        raw = tar_bytes([("package/x", b"x", tarfile.REGTYPE, 0o644)])
        with self.assertRaises(stage.StageError): stage.archive_members(raw, [row("x", b"x"), row("y", b"y")])


class ElfTests(unittest.TestCase):
    def test_static_abi(self):
        result = stage.inspect_elf(minimal_elf())
        self.assertEqual(result["registration_symbol"], "node_register_module_v137")
        self.assertEqual(result["needed"], ["libc.so.6"])
        self.assertEqual(result["version_requirements"], ["GLIBC_2.38"])

    def test_wrong_abi(self):
        with self.assertRaises(stage.StageError): stage.inspect_elf(minimal_elf(b"node_register_module_v127"))

    def test_wrong_machine(self):
        with self.assertRaises(stage.StageError): stage.inspect_elf(minimal_elf(machine=183))

    def test_executable_not_addon(self):
        with self.assertRaises(stage.StageError): stage.inspect_elf(minimal_elf(etype=2))

    def test_rpath(self):
        with self.assertRaises(stage.StageError): stage.inspect_elf(minimal_elf(rpath=True))

    def test_truncated_elf(self):
        with self.assertRaises(stage.StageError): stage.inspect_elf(minimal_elf()[:100])

    def test_registration_symbol_in_nonexecutable_section(self):
        fake = bytearray(minimal_elf())
        off = struct.unpack_from("<Q", fake, 40)[0]
        struct.pack_into("<Q", fake, off + 6*64 + 8, 0)
        with self.assertRaises(stage.StageError):
            stage.inspect_elf(bytes(fake))


def lock_fixture():
    digest = integrity(b"fixture")
    packages = "".join(f"  {name}:\n    resolution: {{integrity: {digest}}}\n\n"
                       for name in stage.PACKAGES)
    return ("lockfileVersion: '9.0'\n\npackages:\n"+packages+"snapshots:\n"
            "  better-sqlite3@12.2.0:\n    dependencies:\n      bindings: 1.5.0\n"
            "      prebuild-install: 7.1.3\n\n  bindings@1.5.0:\n    dependencies:\n"
            "      file-uri-to-path: 1.0.0\n\n  file-uri-to-path@1.0.0: {}\n").encode()


class LockAndProofTests(unittest.TestCase):
    def test_exact_lock_graph(self):
        self.assertEqual(stage.lock_entries(lock_fixture()), {p:integrity(b"fixture") for p in stage.PACKAGES})

    def test_changed_snapshot(self):
        with self.assertRaises(stage.StageError):
            stage.lock_entries(lock_fixture().replace(b"bindings: 1.5.0",b"bindings: 1.6.0"))

    def test_duplicate_lock_entry(self):
        duplicate = lock_fixture().replace(b"snapshots:\n", b"  bindings@1.5.0:\n\nsnapshots:\n")
        with self.assertRaises(stage.StageError): stage.lock_entries(duplicate)

    def test_allowed_npmignore_mapping_is_narrow(self):
        r = {"name":".npmignore","sha256":"a"*64,"size":14,"source_blob_sha1":"b"*40,"source_path":".gitignore"}
        self.assertEqual(stage.package_records({"package":"file-uri-to-path@1.0.0","files":[r]},False)[0]["name"],".npmignore")
        with self.assertRaises(stage.StageError):
            stage.package_records({"package":"bindings@1.5.0","files":[r]},False)

    def test_wrong_receipt_hash(self):
        with tempfile.TemporaryDirectory() as d:
            p = Path(d)/"receipt.json"; p.write_bytes(b"{}")
            with self.assertRaises(stage.StageError): stage.bounded_bytes(p,1024,"0"*64)

    def test_archive_symlink_input(self):
        with tempfile.TemporaryDirectory() as d:
            p = Path(d)/"archive"; p.write_bytes(b"data")
            link=Path(d)/"symlink"; link.symlink_to(p)
            with self.assertRaises(stage.StageError): stage.bounded_bytes(link,1024)

    def test_archive_hardlink_input(self):
        with tempfile.TemporaryDirectory() as d:
            p = Path(d)/"archive"; p.write_bytes(b"data")
            os.link(p,Path(d)/"other")
            with self.assertRaises(stage.StageError): stage.bounded_bytes(p,1024)


class StageBoundaryTests(unittest.TestCase):
    def setUp(self):
        self.tmp=tempfile.TemporaryDirectory()
        self.addCleanup(self.tmp.cleanup)
        self.base=Path(self.tmp.name)
        self.out=self.base/"stage"
        arc=self.base/"archives"
        arc.mkdir(mode=0o700)
        self.kw={"stage_root":self.out,"archives_root":arc}
        for key in ("lock","sqlite_proof","js_proof","addon","addon_proof"):
            p=self.base/key
            p.write_bytes(b"independent")
            self.kw[key]=p
        self.payload={"node_modules/fake/package.json":b"test only"}
        self.manifest={"status":"incomplete","release_ready":False}
        self.plan=patch.object(stage,"plan",return_value=(self.manifest,self.payload))
        self.plan.start()
        self.addCleanup(self.plan.stop)

    def test_inert_assembly_and_readback_no_ambient(self):
        with patch.dict(os.environ,{"PATH":"/nonexistent","NODE_PATH":"/nonexistent",
                                   "HOME":"/nonexistent"},clear=True):
            self.assertEqual(stage.assemble(**self.kw),self.manifest)
            self.assertEqual(stage.verify(**self.kw),self.manifest)
        self.assertEqual((self.out/"node_modules/fake/package.json").stat().st_mode & 0o777,0o600)

    def test_overlap_refused_before_output(self):
        nested=self.kw["archives_root"]/"nested"
        with self.assertRaises(stage.StageError):
            stage.assemble(**(self.kw|{"stage_root":nested}))
        self.assertFalse(nested.exists())
        self.assertEqual(list(self.kw["archives_root"].iterdir()),[])

    def test_existing_stage_untouched(self):
        self.out.mkdir()
        p=self.out/"sentinel";p.write_bytes(b"unchanged")
        with self.assertRaises(stage.StageError): stage.assemble(**self.kw)
        self.assertEqual(p.read_bytes(),b"unchanged")

    def test_verify_modified_payload(self):
        stage.assemble(**self.kw)
        (self.out/"node_modules/fake/package.json").write_bytes(b"changed")
        with self.assertRaises(stage.StageError): stage.verify(**self.kw)

    def test_verify_manifest_tamper(self):
        stage.assemble(**self.kw)
        (self.out/stage.MANIFEST).write_text('{"release_ready":true}')
        with self.assertRaises(stage.StageError): stage.verify(**self.kw)

    def test_verify_extra_file(self):
        stage.assemble(**self.kw)
        (self.out/"extra").write_bytes(b"unreviewed")
        with self.assertRaises(stage.StageError): stage.verify(**self.kw)

    def test_verify_executable_payload(self):
        stage.assemble(**self.kw)
        (self.out/"node_modules/fake/package.json").chmod(0o700)
        with self.assertRaises(stage.StageError): stage.verify(**self.kw)


if __name__ == "__main__":
    unittest.main()
