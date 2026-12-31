"""Synthetic byte files only; never download, install or run any artifact."""
import hashlib
import json
import os
from pathlib import Path
import shutil
import subprocess
import sys
import tempfile
import unittest
from unittest.mock import patch

import distribution_readiness as tool

SCRIPT = Path(__file__).with_name("distribution_readiness.py")
DECLARED_REVISION = "1234567890abcdef1234567890abcdef12345678"


class ReadinessTest(unittest.TestCase):
    def setUp(self):
        self.scratch = tempfile.TemporaryDirectory()
        self.addCleanup(self.scratch.cleanup)
        self.root = Path(self.scratch.name)
        self.payload = b"original synthetic fixture bytes; not an installer\x00\xff"

    def call(self, args=(), script=SCRIPT):
        # Do not inherit cloud/user credentials, package-manager config or HOME.
        env = {"HOME": self.scratch.name, "USERPROFILE": self.scratch.name,
               "TMPDIR": self.scratch.name, "TEMP": self.scratch.name, "TMP": self.scratch.name,
               "PYTHONNOUSERSITE": "1", "PYTHONDONTWRITEBYTECODE": "1"}
        if "SystemRoot" in os.environ:  # Windows subprocess startup, no account data
            env["SystemRoot"] = os.environ["SystemRoot"]
        return subprocess.run([sys.executable, str(script), *args], cwd=self.root,
                              env=env, text=True, capture_output=True, timeout=8)

    def args(self, path, manager="homebrew", platform="macos", arch="arm64", kind="dmg",
             version="1.2.3", revision=DECLARED_REVISION):
        return ["--manager", manager, "--platform", platform, "--arch", arch,
                "--artifact-type", kind, "--version", version, "--source-commit", revision,
                "--artifact", str(path)]

    def path(self, suffix="dmg"):
        path = self.root / ("inert fixture." + suffix)
        path.write_bytes(self.payload)
        return path

    def held(self, process):
        self.assertEqual(process.returncode, 1, process.stderr)
        self.assertEqual(process.stderr, "")
        report = json.loads(process.stdout)
        self.assertEqual(report["status"], "HOLD")
        self.assertIs(report["release_ready"], False)
        self.assertIn("source_preview_packaging_not_authorized", report["blockers"])
        return report

    def invalid(self, args, diagnostic=None):
        process = self.call(args)
        self.assertEqual(process.returncode, 2, process.stderr)
        self.assertEqual(process.stdout, "")
        if diagnostic:
            report = json.loads(process.stderr)
            self.assertEqual(report["status"], "INVALID_INPUT")
            self.assertEqual(report["diagnostic"], diagnostic)
            self.assertIs(report["release_ready"], False)
        return process

    def test_default_hold_without_artifact(self):
        report = self.held(self.call())
        self.assertIsNone(report["candidate_evidence"])
        self.assertEqual(report["source"]["name"], "tori")
        metadata = json.loads((SCRIPT.parent.parent / "package.json").read_text(encoding="utf-8"))
        self.assertEqual(report["source"]["checkout_version"], metadata["version"])
        self.assertEqual(len(report["blockers"]), 8)

    def test_candidate_hashes_inert_files_only(self):
        for manager, platform, arch, kind in (
            ("homebrew", "macos", "arm64", "dmg"),
            ("homebrew", "macos", "x64", "zip"),
            ("winget", "windows", "x64", "exe"),
            ("winget", "windows", "arm64", "exe"),
        ):
            with self.subTest(manager=manager, arch=arch, kind=kind):
                path = self.path(kind)
                before = path.stat()
                first = self.call(self.args(path, manager, platform, arch, kind))
                report = self.held(first)
                candidate = report["candidate_evidence"]
                self.assertEqual(candidate["classification"], "local_candidate_bytes_only")
                self.assertEqual(candidate["declared_architecture"], arch)
                self.assertEqual(candidate["declared_artifact_type"], kind)
                self.assertEqual(candidate["declared_version"], "1.2.3")
                self.assertEqual(candidate["declared_source_commit"], DECLARED_REVISION)
                self.assertIs(candidate["artifact_provenance_verified"], False)
                self.assertEqual(candidate["local_sha256"], hashlib.sha256(self.payload).hexdigest())
                self.assertEqual(candidate["local_byte_count"], len(self.payload))
                self.assertNotIn(str(path), first.stdout)
                self.assertNotIn("InstallerUrl", first.stdout)
                self.assertNotIn("PackageIdentifier", first.stdout)
                self.assertNotIn("https://", first.stdout)
                self.assertEqual(path.read_bytes(), self.payload)
                self.assertEqual(tool.stamp(path.stat()), tool.stamp(before))
                self.assertEqual(self.call(self.args(path, manager, platform, arch, kind)).stdout, first.stdout)

    def test_incomplete_and_unsupported_targets(self):
        path = self.path()
        self.invalid(["--manager", "homebrew"], "candidate-requires-all-seven-options")
        self.invalid(self.args(path, platform="windows"), "unsupported-manager-platform-type")
        self.invalid(self.args(path, manager="winget"), "unsupported-manager-platform-type")
        self.invalid(self.args(path, manager="winget", platform="windows"), "unsupported-manager-platform-type")
        self.invalid(self.args(path, arch="universal"))
        self.invalid(self.args(path, arch="x86"))
        self.invalid(self.args(path, kind="msi"))
        self.invalid(self.args(path, kind="zip"), "artifact-extension-type-mismatch")

    def test_version_and_revision_validation(self):
        path = self.path()
        for version in ("latest", "1.2", "1.2.3-beta", "01.2.3", "1.02.3", "1.2.3+build", "1.2.3\n", "１.2.3", "1234567890.2.3"):
            with self.subTest(version=version):
                self.invalid(self.args(path, version=version), "stable-version-required")
        for revision in ("short", "a" * 39, "A" * 40, "0" * 40, "a" * 41, "a" * 40 + "\n"):
            with self.subTest(revision=revision):
                self.invalid(self.args(path, revision=revision), "full-nonzero-source-commit-required")

    def test_path_restrictions_and_missing(self):
        self.invalid(self.args("https://"), "local-artifact-path-required")
        self.invalid(self.args("//not-a-local-file"), "local-artifact-path-required")
        self.invalid(self.args(r"\\not-a-local-file"), "local-artifact-path-required")
        self.invalid(self.args(self.root / "missing.dmg"), "file-unreadable-or-changed")
        empty = self.root / "empty.dmg"
        empty.touch()
        self.invalid(self.args(empty), "empty-file")
        folder = self.root / "directory.dmg"
        folder.mkdir()
        self.invalid(self.args(folder), "not-a-regular-file")

    def test_symlink_and_fifo_refused(self):
        target = self.path()
        link = self.root / "link.dmg"
        try:
            link.symlink_to(target)
        except (NotImplementedError, OSError):
            link = None  # Some Windows accounts have no symlink permission.
        if link is not None:
            self.invalid(self.args(link), "not-a-regular-file")
        if hasattr(os, "mkfifo"):
            fifo = self.root / "pipe.dmg"
            os.mkfifo(fifo)
            self.invalid(self.args(fifo), "not-a-regular-file")

    def test_streams_beyond_one_chunk(self):
        path = self.root / "multi-chunk.dmg"
        data = b"f" * (tool.CHUNK_BYTES + 17)
        path.write_bytes(data)
        evidence = self.held(self.call(self.args(path)))["candidate_evidence"]
        self.assertEqual(evidence["local_byte_count"], len(data))
        self.assertEqual(evidence["local_sha256"], hashlib.sha256(data).hexdigest())

    def test_byte_limit_and_identity_guards(self):
        path = self.path()
        # Exercise limit with a tiny fixture, never allocate a multi-GB file.
        with self.assertRaisesRegex(tool.InvalidEvidence, "file-size-out-of-bounds"):
            tool.digest_file(path, limit=2)
        other = self.root / "other.dmg"
        other.write_bytes(b"other inert fixture")
        with patch.object(tool.os, "fstat", return_value=other.stat()):
            with self.assertRaisesRegex(tool.InvalidEvidence, "file-identity-changed"):
                tool.digest_file(path)
        # Deterministically simulate the pathname changing after the read:
        # do not rely on a race, and never open the secondary file.
        with patch.object(tool, "regular_info", side_effect=[path.stat(), other.stat()]):
            with self.assertRaisesRegex(tool.InvalidEvidence, "file-identity-changed"):
                tool.digest_file(path)

    def test_wrong_source_metadata_cannot_hash(self):
        pretend = self.root / "other-source"
        (pretend / "tools").mkdir(parents=True)
        script = pretend / "tools" / SCRIPT.name
        shutil.copyfile(SCRIPT, script)
        (pretend / "package.json").write_text('{"name":"not-tori","version":"1.2.3"}', encoding="utf-8")
        artifact = self.path()
        process = self.call(self.args(artifact), script=script)
        self.assertEqual(process.returncode, 2)
        self.assertEqual(process.stdout, "")
        self.assertEqual(json.loads(process.stderr)["diagnostic"], "wrong-source-project")

    def test_stable_checkout_still_holds(self):
        pretend = self.root / "future-source"
        (pretend / "tools").mkdir(parents=True)
        script = pretend / "tools" / SCRIPT.name
        shutil.copyfile(SCRIPT, script)
        metadata = json.loads((SCRIPT.parent.parent / "package.json").read_text(encoding="utf-8"))
        metadata["version"] = "1.2.3"
        (pretend / "package.json").write_text(json.dumps(metadata), encoding="utf-8")
        candidate = self.held(self.call(self.args(self.path()), script=script))["candidate_evidence"]
        self.assertTrue(candidate["version_matches_this_checkout"])
        self.assertFalse(candidate["artifact_provenance_verified"])


if __name__ == "__main__":
    unittest.main()
