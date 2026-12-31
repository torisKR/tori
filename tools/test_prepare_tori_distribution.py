"""Synthetic, non-installable fixtures for the blocked distribution draft tool."""
import hashlib
import json
import os
from pathlib import Path
import subprocess
import sys
import tempfile
import unittest

TOOL = Path(__file__).with_name("prepare_tori_distribution.py")
VERSION = "0.2.0"
COMMIT = "0123456789abcdef0123456789abcdef01234567"
BASE = "https://github.com/torisKR/tori/releases/download/v" + VERSION + "/"


def sha(data):
    return hashlib.sha256(data).hexdigest()


def check_names(platform):
    return [
        "source_isolation_reviewed",
        "artifact_provenance_sbom_and_held_assets_reviewed",
        "source_and_licenses_reviewed",
        "isolated_install_launch_upgrade_uninstall",
        "no_alma_takeover_or_shared_data",
        "native_signature_reviewed",
        "macos_notarization_reviewed" if platform == "macos" else "windows_silent_install_uninstall",
    ]


def artifact_bytes(platform, arch):
    # Minimal recognizable header/footer markers only, NOT real packages.
    # Include distinct deterministic bytes so architecture labels cannot share a hash.
    if platform == "macos":
        return b"synthetic-" + arch.encode() + b"koly" + b"\0" * 508
    data = bytearray(128)
    data[:2] = b"MZ"
    data[60:64] = (64).to_bytes(4, "little")
    data[64:68] = b"PE\0\0"
    data[80:80 + len(arch)] = arch.encode()
    return bytes(data)


class DraftTests(unittest.TestCase):
    def setUp(self):
        self.temp = tempfile.TemporaryDirectory()
        self.addCleanup(self.temp.cleanup)
        self.root = Path(self.temp.name)
        self.evidence = {"schema_version": 1, "version": VERSION, "source_commit": COMMIT, "artifacts": []}

    def add_artifact(self, platform="macos", arch="arm64"):
        ext = "dmg" if platform == "macos" else "exe"
        filename = f"Tori-{VERSION}-{platform}-{arch}.{ext}"
        raw = artifact_bytes(platform, arch)
        (self.root / filename).write_bytes(raw)
        artifact = {
            "platform": platform, "architecture": arch,
            "filename": filename, "size": len(raw), "sha256": sha(raw),
            "release_url": BASE + filename, "review_report_sha256": "",
        }
        report = {
            "schema_version": 1,
            "source_commit": COMMIT, "artifact_sha256": artifact["sha256"],
            "version": VERSION, "platform": platform, "architecture": arch,
            "product_name": "Tori", "installed_identity": "com.toris.tori.native",
            "artifact_type": "dmg" if platform == "macos" else "nullsoft",
            "checks": {name: True for name in check_names(platform)},
        }
        self.write_report(artifact, report)
        self.evidence["artifacts"].append(artifact)
        return artifact, report

    def write_report(self, artifact, report):
        raw = json.dumps(report).encode()
        (self.root / (artifact["filename"] + ".review.json")).write_bytes(raw)
        artifact["review_report_sha256"] = sha(raw)

    def run_tool(self, *, write=True):
        if write:
            (self.root / "evidence.json").write_text(json.dumps(self.evidence), encoding="utf-8")
        before = {p.name for p in self.root.iterdir()}
        result = subprocess.run(
            [sys.executable, str(TOOL), "--evidence-root", str(self.root)],
            text=True, capture_output=True, timeout=5,
        )
        self.assertEqual(before, {p.name for p in self.root.iterdir()})
        return result

    def accepted(self):
        p = self.run_tool()
        self.assertEqual(p.returncode, 0, p.stderr)
        obj = json.loads(p.stdout)
        self.assertEqual(obj["status"], "blocked-draft")
        self.assertIs(obj["release_ready"], False)
        self.assertIn("native signature and notarization/authenticode", obj["not_verified"])
        self.assertIn("remote release URL availability and content", obj["not_verified"])
        return obj

    def rejected(self, needle=None, *, write=True):
        p = self.run_tool(write=write)
        self.assertEqual(p.returncode, 2, p.stderr)
        self.assertEqual(p.stdout, "", "failure must not emit a partial draft")
        self.assertTrue(p.stderr.startswith("Blocked:"), p.stderr)
        if needle:
            self.assertIn(needle, p.stderr)

    def test_valid_four_local_candidates_generate_blocked_manifest_data(self):
        self.add_artifact("macos", "arm64")
        self.add_artifact("macos", "x86_64")
        self.add_artifact("windows", "arm64")
        self.add_artifact("windows", "x64")
        out = self.accepted()
        self.assertEqual(out["source_commit"], COMMIT)
        self.assertEqual(out["homebrew_cask_draft"]["app"], "Tori.app")
        self.assertEqual(out["homebrew_cask_draft"]["token"], "toriskr-tori")
        self.assertEqual([a["architecture"] for a in out["homebrew_cask_draft"]["artifacts"]], ["arm64", "x86_64"])
        installer = out["winget_manifest_draft"]["installer"]
        self.assertEqual(installer["PackageIdentifier"], "TorisKR.Tori")
        self.assertEqual(installer["InstallerType"], "nullsoft")
        self.assertEqual(installer["ManifestVersion"], "1.28.0")
        self.assertEqual([a["Architecture"] for a in installer["Installers"]], ["arm64", "x64"])
        self.assertEqual(installer["Installers"][0]["InstallerSha256"], self.evidence["artifacts"][2]["sha256"].upper())
        self.assertNotIn("brew install", json.dumps(out))
        self.assertNotIn("winget install", json.dumps(out))

    def test_one_arch_does_not_advertise_other_platform(self):
        self.add_artifact()
        out = self.accepted()
        self.assertEqual(out["homebrew_cask_draft"]["depends_on_arch"], "arm64")
        self.assertNotIn("winget_manifest_draft", out)

    def test_empty_evidence_blocks(self):
        self.rejected("artifacts")

    def test_duplicate_json_keys_block(self):
        self.add_artifact()
        text = json.dumps(self.evidence)
        (self.root / "evidence.json").write_text(text.replace('"schema_version": 1', '"schema_version": 1, "schema_version": 1'))
        self.rejected("duplicate", write=False)

    def test_malformed_or_deep_json_blocks(self):
        (self.root / "evidence.json").write_text("[" * 5000)
        self.rejected("JSON", write=False)

    def test_missing_artifact_blocks(self):
        artifact, _ = self.add_artifact()
        (self.root / artifact["filename"]).unlink()
        self.rejected("artifact")

    def test_modified_bytes_block_even_with_valid_header(self):
        artifact, _ = self.add_artifact()
        path = self.root / artifact["filename"]
        raw = path.read_bytes()
        path.write_bytes(b"x" + raw[1:])
        self.rejected("SHA-256")

    def test_declared_size_must_match_and_be_integer(self):
        artifact, _ = self.add_artifact()
        for invalid in (True, 0, artifact["size"] + 1):
            with self.subTest(invalid=invalid):
                original = artifact["size"]
                artifact["size"] = invalid
                self.rejected("size")
                artifact["size"] = original

    def test_wrong_format_marker_even_with_matching_digest(self):
        artifact, report = self.add_artifact("windows", "x64")
        raw = b"not a PE package" * 12
        (self.root / artifact["filename"]).write_bytes(raw)
        artifact["sha256"] = sha(raw)
        artifact["size"] = len(raw)
        report["artifact_sha256"] = sha(raw)
        self.write_report(artifact, report)
        self.rejected("format")

    def test_unsafe_urls_block(self):
        artifact, _ = self.add_artifact()
        valid = artifact["release_url"]
        for url in (valid + "?x=1", valid + "#x", valid.replace("https://", "http://"),
                    valid.replace("github.com/", "github.com.evil/"),
                    valid.replace("github.com/", "user@github.com/"),
                    valid.replace("github.com/", "github.com:443/"),
                    valid.replace("/releases/", "\\releases/"),
                    valid.replace("download/v0.2.0", "latest/download"),
                    valid.replace("torisKR/tori/", "yetone/alma/"),
                    valid.replace("Tori-", "%54ori-"),
                    valid + "\n  app \"Other.app\""):
            with self.subTest(url=url):
                artifact["release_url"] = url
                self.rejected("URL")
        artifact["release_url"] = valid

    def test_absolute_traversal_and_mismatched_names_block(self):
        artifact, _ = self.add_artifact()
        for name in ("../other.dmg", "/tmp/other.dmg", "Tori-0.2.0-macos-x86_64.dmg", "Other.dmg"):
            with self.subTest(name=name):
                artifact["filename"] = name
                self.rejected("filename")

    @unittest.skipUnless(hasattr(os, "symlink"), "symlink unsupported")
    def test_symlink_artifact_blocks(self):
        artifact, _ = self.add_artifact()
        path = self.root / artifact["filename"]
        other = self.root / "other"
        path.rename(other)
        try:
            path.symlink_to(other)
        except OSError:
            self.skipTest("symlinks not permitted")
        self.rejected("regular")

    @unittest.skipUnless(hasattr(os, "mkfifo"), "FIFO unsupported")
    def test_fifo_artifact_blocks_without_opening(self):
        artifact, _ = self.add_artifact()
        path = self.root / artifact["filename"]
        path.unlink()
        os.mkfifo(path)
        self.rejected("regular")

    def test_duplicate_platform_arch_blocks(self):
        artifact, _ = self.add_artifact()
        self.evidence["artifacts"].append(dict(artifact))
        self.rejected("duplicate")

    def test_missing_or_changed_review_report_blocks(self):
        artifact, report = self.add_artifact()
        report_path = self.root / (artifact["filename"] + ".review.json")
        report_path.unlink()
        self.rejected("review report")
        self.write_report(artifact, report)
        report_path.write_bytes(report_path.read_bytes() + b" ")
        self.rejected("review report SHA-256")

    def test_report_not_bound_to_artifact_version_identity_or_commit_blocks(self):
        artifact, report = self.add_artifact()
        for key, bad in (("artifact_sha256", "a" * 64), ("source_commit", "b" * 40),
                         ("version", "0.3.0"), ("architecture", "x86_64"),
                         ("installed_identity", "com.yetone.alma"), ("product_name", "Alma"),
                         ("artifact_type", "zip")):
            with self.subTest(key=key):
                changed = dict(report, **{key: bad})
                self.write_report(artifact, changed)
                self.rejected("review report")

    def test_unreviewed_or_nonboolean_checks_block(self):
        artifact, report = self.add_artifact()
        for value in (False, 1, "true"):
            report["checks"]["native_signature_reviewed"] = value
            self.write_report(artifact, report)
            self.rejected("review")
        del report["checks"]["native_signature_reviewed"]
        self.write_report(artifact, report)
        self.rejected("review")

    def test_unknown_fields_and_unsupported_versions_block(self):
        artifact, _ = self.add_artifact()
        original = self.evidence["version"]
        for version in ("latest", "v0.2.0", "0.02.0", "0.2.0-beta", "0.0.0", 1, "0.2.0\n"):
            self.evidence["version"] = version
            self.rejected("version")
        self.evidence["version"] = original
        artifact["shell"] = "anything"
        self.rejected("artifact")

    def test_source_commit_and_unknown_review_fields_block(self):
        artifact, report = self.add_artifact()
        for commit in ("0" * 40, "a" * 39, "a" * 41, "A" * 40, "HEAD"):
            self.evidence["source_commit"] = commit
            self.rejected("source commit")
        self.evidence["source_commit"] = COMMIT
        report["unexpected"] = True
        self.write_report(artifact, report)
        self.rejected("review report fields")
        del report["unexpected"]
        report["checks"]["unreviewed"] = True
        self.write_report(artifact, report)
        self.rejected("review report checks")

    def test_duplicate_bytes_across_two_declared_architectures_block(self):
        first, _ = self.add_artifact("macos", "arm64")
        second, report = self.add_artifact("macos", "x86_64")
        raw = (self.root / first["filename"]).read_bytes()
        (self.root / second["filename"]).write_bytes(raw)
        second["sha256"], second["size"] = sha(raw), len(raw)
        report["artifact_sha256"] = sha(raw)
        self.write_report(second, report)
        self.rejected("duplicate artifact bytes")

    @unittest.skipUnless(hasattr(os, "symlink"), "symlink unsupported")
    def test_symlink_evidence_and_report_block(self):
        artifact, _ = self.add_artifact()
        evidence_path = self.root / "evidence.json"
        evidence_path.write_text(json.dumps(self.evidence))
        real = self.root / "evidence-copy"
        evidence_path.rename(real)
        try:
            evidence_path.symlink_to(real)
        except OSError:
            self.skipTest("symlinks not permitted")
        self.rejected("regular", write=False)
        evidence_path.unlink()
        real.rename(evidence_path)
        report = self.root / (artifact["filename"] + ".review.json")
        other = self.root / "report-copy"
        report.rename(other)
        report.symlink_to(other)
        self.rejected("regular", write=False)

    def test_large_or_nonfinite_json_blocks_cleanly(self):
        path = self.root / "evidence.json"
        for raw in (b" " * (128 * 1024 + 1), b'{"schema_version":' + b"1" * 5000 + b"}",
                    b'{"schema_version":NaN}', b'{"schema_version":Infinity}'):
            path.write_bytes(raw)
            self.rejected(write=False)

    def test_second_artifact_failure_does_not_leak_first_draft(self):
        self.add_artifact()
        artifact, _ = self.add_artifact("windows", "x64")
        (self.root / artifact["filename"]).unlink()
        self.rejected("artifact")


if __name__ == "__main__":
    unittest.main()
