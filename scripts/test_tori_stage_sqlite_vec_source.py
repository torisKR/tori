"""Synthetic text-only path/inventory tests; no compile, SQLite or app."""
import json
import os
from pathlib import Path
import stat
import tempfile
import unittest
from dataclasses import replace

import tori_stage_sqlite_vec_source as m


class SourceStageTests(unittest.TestCase):
    def setUp(self):
        self.temp = tempfile.TemporaryDirectory()
        self.addCleanup(self.temp.cleanup)
        self.root = Path(self.temp.name).resolve()
        self.roots = {k: self.root / k for k in ("vec", "sqlite", "tori")}
        for p in self.roots.values():
            p.mkdir(mode=0o700)
        self.parent = self.root / "output"
        self.parent.mkdir(mode=0o700)
        self.out = self.parent / "new"
        self.data = {("vec", "source.c"): b"/* inert synthetic source */\n",
                     ("sqlite", "header.h"): b"/* inert synthetic header */\n",
                     ("tori", "lock.yaml"): b"synthetic-only: true\n"}
        self.pins = []
        for (root, name), raw in self.data.items():
            p = self.roots[root] / name
            p.write_bytes(raw)
            p.chmod(0o600)
            self.pins.append(m.Pin(root, name, f"{root}/{name}", len(raw), m.sha256(raw), m.blob_sha(raw)))
        self.pins = tuple(self.pins)

    def run_stage(self, pins=None, target="macos-arm64", validator=lambda data: None):
        return m.stage(self.roots, self.out, target, pins=self.pins if pins is None else pins, validator=validator)

    def denied(self, **kw):
        with self.assertRaises((m.Refused, OSError)):
            self.run_stage(**kw)
        self.assertFalse(os.path.lexists(self.out))

    def test_exact_synthetic_copy_blocked(self):
        result = self.run_stage()
        self.assertEqual(result["status"], "synthetic-fixture-only")
        self.assertFalse(result["source_verified"])
        self.assertFalse(result["native_compiled"])
        self.assertFalse(result["native_runtime_verified"])
        self.assertFalse(result["release_ready"])
        self.assertFalse(result["planned_compile"]["compile_authorized"])
        self.assertEqual(result["planned_compile"]["entrypoint"], "sqlite3_vec_init")
        for pin in self.pins:
            p = self.out / pin.destination
            self.assertEqual(p.read_bytes(), self.data[(pin.root, pin.source)])
            self.assertEqual(stat.S_IMODE(p.stat().st_mode), 0o400)
            self.assertEqual(p.stat().st_nlink, 1)
        for p in self.out.rglob("*"):
            if p.is_dir():
                self.assertEqual(stat.S_IMODE(p.stat().st_mode), 0o700)
        self.assertEqual(json.loads((self.out / "source-manifest.json").read_text()), result)
        self.assertFalse((self.out / "out").exists())
        with self.assertRaises(m.Refused):
            self.run_stage()  # no overwrite
        self.assertEqual(json.loads((self.out / "source-manifest.json").read_text()), result)

    def test_tampered_bytes_before_write(self):
        p = self.roots["vec"] / "source.c"
        p.write_bytes(b"x" * self.pins[0].size)
        self.denied()

    def test_missing_input(self):
        (self.roots["vec"] / "source.c").unlink()
        self.denied()

    def test_hardlink_input(self):
        os.link(self.roots["vec"] / "source.c", self.root / "alias")
        self.denied()

    def test_symlink_input(self):
        p = self.roots["vec"] / "source.c"
        other = self.root / "other"
        other.write_bytes(p.read_bytes())
        p.unlink()
        p.symlink_to(other)
        self.denied()

    def test_symlink_root(self):
        other = self.root / "alias"
        other.symlink_to(self.roots["vec"])
        self.roots["vec"] = other
        self.denied()

    def test_world_writable_source_file(self):
        (self.roots["vec"] / "source.c").chmod(0o666)
        self.denied()

    def test_overlap(self):
        self.out = self.roots["vec"] / "output"
        self.denied()

    def test_private_output_parent(self):
        self.parent.chmod(0o755)
        self.denied()

    def test_unknown_target(self):
        self.denied(target="windows-arm64")

    def test_path_destination_traversal(self):
        pins = (replace(self.pins[0], destination="../outside"), *self.pins[1:])
        self.denied(pins=pins)

    def test_path_source_traversal(self):
        pins = (replace(self.pins[0], source="../vec/source.c"), *self.pins[1:])
        self.denied(pins=pins)

    def test_case_alias_parent(self):
        pins = (replace(self.pins[0], destination="Source/a.c"),
                replace(self.pins[1], destination="source/b.h"), self.pins[2])
        self.denied(pins=pins)

    def test_manifest_alias(self):
        pins = (replace(self.pins[0], destination="SOURCE-MANIFEST.JSON"), *self.pins[1:])
        self.denied(pins=pins)

    def test_same_file_destination(self):
        pins = (replace(self.pins[0], destination="same"), replace(self.pins[1], destination="same"), self.pins[2])
        self.denied(pins=pins)

    def test_wrong_git_blob(self):
        pins = (replace(self.pins[0], git_blob="1" * 40), *self.pins[1:])
        self.denied(pins=pins)

    def test_production_pins_not_synthetic(self):
        self.denied(pins=m.PINS)

    def test_precondition_validator_before_write(self):
        def bad(_):
            raise m.Refused("header or version mismatch")
        self.denied(validator=bad)

    def test_exact_tool_plan(self):
        mac = m.compile_plan("macos-arm64")
        win = m.compile_plan("windows-x64")
        self.assertEqual(mac["argv"], ["-fPIC", "-shared", "-Wall", "-Wextra", "-Isqlite-headers", "-O3", "-mcpu=apple-m1", "-DSQLITE_VEC_ENABLE_NEON", "src/sqlite-vec.c", "-o", "out/vec0.dylib"])
        self.assertEqual(win["argv"], ["-fPIC", "-shared", "-Wall", "-Wextra", "-Isqlite-headers", "-O3", "src/sqlite-vec.c", "-o", "out/vec0.dll"])
        for plan in (mac, win):
            self.assertFalse(plan["compile_authorized"])
            self.assertNotIn("-DSQLITE_CORE", plan["argv"])
            self.assertNotIn("-lsqlite3", plan["argv"])
            self.assertNotIn("-ffast-math", plan["argv"])


if __name__ == "__main__":
    unittest.main()
