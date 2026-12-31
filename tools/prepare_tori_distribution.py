"""Offline *blocked draft* of Tori distribution metadata; never installs/publishes.

Local checksums and structured operator review claims are not authentication.
There is intentionally no flag, environment switch or successful input that
changes release_ready to true.
"""
import argparse
import hashlib
import hmac
import json
import os
from pathlib import Path
import re
import stat
import sys


REPO_URL = "https://github.com/torisKR/tori"
EXPECTED_IDENTITY = "com.toris.tori.native"  # Proposed, not proven by a preview.
MAX_JSON_BYTES = 128 * 1024
MAX_ARTIFACT_BYTES = 4 * 1024**3
CHUNK_SIZE = 1024 * 1024
TARGETS = {
    ("macos", "arm64"): ("dmg", "dmg"),
    ("macos", "x86_64"): ("dmg", "dmg"),
    ("windows", "arm64"): ("exe", "nullsoft"),
    ("windows", "x64"): ("exe", "nullsoft"),
}
VERSION_RE = re.compile(r"(?:0|[1-9][0-9]{0,4})(?:\.(?:0|[1-9][0-9]{0,4})){2}")
HEX_40_RE = re.compile(r"[0-9a-f]{40}")
HEX_64_RE = re.compile(r"[0-9a-f]{64}")
WINGET_MANIFEST_VERSION = "1.28.0"


class Blocked(ValueError):
    """Input evidence is missing, inconsistent or outside the narrow contract."""


def need(condition, message):
    if not condition:
        raise Blocked(message)


def exact_keys(obj, keys, label):
    need(type(obj) is dict and obj.keys() == set(keys), f"{label} fields do not match schema")


def matches(pattern, value):
    return type(value) is str and pattern.fullmatch(value) is not None


def reject_duplicates(pairs):
    obj = {}
    for key, value in pairs:
        need(key not in obj, "duplicate JSON key")
        obj[key] = value
    return obj


def reject_nonfinite(_value):
    raise Blocked("JSON nonfinite numbers unsupported")


def json_object(data, label):
    try:
        obj = json.loads(data.decode("utf-8"), object_pairs_hook=reject_duplicates, parse_constant=reject_nonfinite)
    except Blocked:
        raise
    except (UnicodeError, ValueError, RecursionError) as exc:
        raise Blocked(f"{label} invalid JSON") from exc
    need(type(obj) is dict, f"{label} JSON must be an object")
    return obj


def regular(st):
    # On Windows also reject reparse points, including file junction variants.
    attrs = getattr(st, "st_file_attributes", 0)
    return stat.S_ISREG(st.st_mode) and not (attrs & getattr(stat, "FILE_ATTRIBUTE_REPARSE_POINT", 0x400))


def unchanged(before, after):
    return (
        before.st_dev, before.st_ino, before.st_size, before.st_mtime_ns, before.st_ctime_ns
    ) == (
        after.st_dev, after.st_ino, after.st_size, after.st_mtime_ns, after.st_ctime_ns
    )


def read_checked(path, max_size, label, *, keep_bytes=False, expected_size=None, artifact_type=None):
    """Read only a bounded, regular local file; no extraction or execution."""
    try:
        before = path.lstat()
        need(regular(before), f"{label} must be a regular file (no links or devices)")
        need(0 < before.st_size <= max_size, f"{label} size is empty or exceeds the limit")
        if expected_size is not None:
            need(before.st_size == expected_size, f"{label} size does not match reviewed evidence")
        flags = os.O_RDONLY | getattr(os, "O_BINARY", 0) | getattr(os, "O_NOFOLLOW", 0) | getattr(os, "O_NONBLOCK", 0)
        fd = os.open(path, flags)
        with os.fdopen(fd, "rb") as f:
            opened = os.fstat(f.fileno())
            need(regular(opened) and unchanged(before, opened), f"{label} changed before read")
            digest = hashlib.sha256()
            contents = bytearray() if keep_bytes else None
            remain = opened.st_size
            while remain:
                piece = f.read(min(remain, CHUNK_SIZE))
                need(bool(piece), f"{label} changed or was truncated")
                remain -= len(piece)
                digest.update(piece)
                if contents is not None:
                    contents.extend(piece)
            need(f.read(1) == b"", f"{label} grew during read")
            if artifact_type is not None:
                # Magic checks prevent accidental wrong-format input only. They
                # do not verify authenticity, payload arch, NSIS, or package ID.
                if artifact_type == "dmg":
                    need(opened.st_size > 512, f"{label} format: not a UDIF DMG")
                    f.seek(-512, os.SEEK_END)
                    need(f.read(4) == b"koly", f"{label} format: not a UDIF DMG")
                else:
                    need(opened.st_size >= 68, f"{label} format: not a PE executable")
                    f.seek(0)
                    need(f.read(2) == b"MZ", f"{label} format: not a PE executable")
                    f.seek(60)
                    offset = int.from_bytes(f.read(4), "little")
                    need(64 <= offset <= opened.st_size - 4, f"{label} format: invalid PE offset")
                    f.seek(offset)
                    need(f.read(4) == b"PE\0\0", f"{label} format: invalid PE signature marker")
            finished = os.fstat(f.fileno())
            need(unchanged(opened, finished), f"{label} changed during read")
        need(unchanged(finished, path.lstat()), f"{label} path changed during read")
    except OSError as exc:
        raise Blocked(f"{label} could not be read") from exc
    return digest.hexdigest(), opened.st_size, bytes(contents) if contents is not None else None


def review_checks(platform):
    checks = {
        "source_isolation_reviewed",
        "artifact_provenance_sbom_and_held_assets_reviewed",
        "source_and_licenses_reviewed",
        "isolated_install_launch_upgrade_uninstall",
        "no_alma_takeover_or_shared_data",
        "native_signature_reviewed",
    }
    checks.add("macos_notarization_reviewed" if platform == "macos" else "windows_silent_install_uninstall")
    return checks


def checked_artifact(root, version, commit, record):
    exact_keys(record, ("platform", "architecture", "filename", "size", "sha256", "release_url", "review_report_sha256"), "artifact")
    platform, arch = record["platform"], record["architecture"]
    need(type(platform) is str and type(arch) is str and (platform, arch) in TARGETS, "artifact target unsupported")
    ext, artifact_type = TARGETS[(platform, arch)]
    filename = f"Tori-{version}-{platform}-{arch}.{ext}"
    need(record["filename"] == filename, "artifact filename does not match exact target")
    expected_url = f"{REPO_URL}/releases/download/v{version}/{filename}"
    # Equality (not a prefix allowlist) excludes URL encodings, credentials,
    # queries, alternate repos, schemes, and moving latest links. It cannot
    # inspect HTTP redirects, availability or served bytes.
    need(record["release_url"] == expected_url, "artifact URL must be exact Tori versioned GitHub release URL")
    size = record["size"]
    need(type(size) is int and 0 < size <= MAX_ARTIFACT_BYTES, "artifact size invalid")
    for field in ("sha256", "review_report_sha256"):
        need(matches(HEX_64_RE, record[field]), f"artifact {field} must be lowercase SHA-256")
    digest, actual_size, _ = read_checked(root / filename, MAX_ARTIFACT_BYTES, "artifact",
                                          expected_size=size, artifact_type=artifact_type)
    need(hmac.compare_digest(digest, record["sha256"]), "artifact SHA-256 does not match reviewed evidence")
    report_digest, _, raw = read_checked(root / (filename + ".review.json"), MAX_JSON_BYTES, "review report", keep_bytes=True)
    need(hmac.compare_digest(report_digest, record["review_report_sha256"]), "review report SHA-256 does not match evidence")
    report = json_object(raw, "review report")
    wanted = {
        "schema_version": 1, "source_commit": commit, "artifact_sha256": digest,
        "version": version, "platform": platform, "architecture": arch,
        "product_name": "Tori", "installed_identity": EXPECTED_IDENTITY, "artifact_type": artifact_type,
    }
    exact_keys(report, (*wanted, "checks"), "review report")
    for field, value in wanted.items():
        need(type(report[field]) is type(value) and report[field] == value, f"review report mismatch: {field}")
    exact_keys(report["checks"], review_checks(platform), "review report checks")
    need(all(v is True for v in report["checks"].values()), "review report contains an incomplete operator claim")
    return {
        "platform": platform, "architecture": arch, "filename": filename,
        "size": actual_size, "sha256": digest, "release_url": record["release_url"],
        "review_report_sha256": report_digest,
    }


def prepare(root):
    try:
        entry = root.lstat()
    except OSError as exc:
        raise Blocked("evidence directory not accessible") from exc
    attrs = getattr(entry, "st_file_attributes", 0)
    need(stat.S_ISDIR(entry.st_mode) and not (attrs & getattr(stat, "FILE_ATTRIBUTE_REPARSE_POINT", 0x400)),
         "evidence root must be a directory (not a link)")
    _, _, raw = read_checked(root / "evidence.json", MAX_JSON_BYTES, "evidence", keep_bytes=True)
    evidence = json_object(raw, "evidence")
    exact_keys(evidence, ("schema_version", "version", "source_commit", "artifacts"), "evidence")
    need(type(evidence["schema_version"]) is int and evidence["schema_version"] == 1, "evidence schema version unsupported")
    version, commit = evidence["version"], evidence["source_commit"]
    need(matches(VERSION_RE, version) and version != "0.0.0", "release version must be a stable numeric X.Y.Z")
    need(matches(HEX_40_RE, commit) and commit != "0" * 40, "source commit must be a full nonzero lowercase SHA")
    records = evidence["artifacts"]
    need(type(records) is list and 1 <= len(records) <= len(TARGETS), "artifacts must contain 1–4 target records")
    verified, seen_targets, seen_hashes = [], set(), set()
    for record in records:
        row = checked_artifact(root, version, commit, record)
        target = (row["platform"], row["architecture"])
        need(target not in seen_targets, "duplicate artifact target")
        need(row["sha256"] not in seen_hashes, "duplicate artifact bytes for distinct targets")
        seen_targets.add(target)
        seen_hashes.add(row["sha256"])
        verified.append(row)
    verified.sort(key=lambda row: (row["platform"], row["architecture"]))
    result = {
        "status": "blocked-draft",
        "release_ready": False,
        "source_commit": commit, "candidate_version": version,
        "verification_scope": [
            "local file sizes, SHA-256 and coarse format markers",
            "exact versioned URL syntax and internally consistent operator review report",
        ],
        "operator_claims_unverified": True,
        "not_verified": [
            "native signature and notarization/authenticode",
            "installed identity, installer type, actual architecture and native runtime",
            "reviewer authority, source provenance, SBOM, licenses and held asset exclusions",
            "remote release URL availability and content",
            "package manager schema, token/namespace availability and catalog acceptance",
            "release authorization and source-preview release guard removal",
        ],
        "artifacts": verified,
    }
    mac = [row for row in verified if row["platform"] == "macos"]
    if mac:
        cask = {
            "token": "toriskr-tori", "version": version, "name": "Tori",
            "desc": "Desktop AI agent workspace", "homepage": REPO_URL, "app": "Tori.app",
            "artifacts": [
                {"architecture": row["architecture"], "sha256": row["sha256"], "url": row["release_url"]}
                for row in mac
            ],
        }
        if len(mac) == 1:
            cask["depends_on_arch"] = "arm64" if mac[0]["architecture"] == "arm64" else "intel"
        result["homebrew_cask_draft"] = cask
    windows = [row for row in verified if row["platform"] == "windows"]
    if windows:
        common = {"PackageIdentifier": "TorisKR.Tori", "PackageVersion": version,
                  "ManifestVersion": WINGET_MANIFEST_VERSION}
        result["winget_manifest_draft"] = {
            "version": {**common, "DefaultLocale": "en-US", "ManifestType": "version"},
            "installer": {
                **common, "InstallerType": "nullsoft", "ManifestType": "installer",
                "Installers": [
                    {"Architecture": row["architecture"], "InstallerUrl": row["release_url"],
                     "InstallerSha256": row["sha256"].upper()}
                    for row in windows
                ],
            },
            "defaultLocale": {
                **common, "PackageLocale": "en-US", "Publisher": "TorisKR", "PackageName": "Tori",
                "PackageUrl": REPO_URL, "License": "MIT and additional third-party licenses",
                "ShortDescription": "Desktop AI agent workspace", "ManifestType": "defaultLocale",
            },
        }
    return result


def main(argv=None):
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--evidence-root", required=True, type=Path,
                        help="trusted local directory containing evidence.json, files and review records")
    args = parser.parse_args(argv)
    try:
        result = prepare(args.evidence_root)
    except Blocked as exc:
        print(f"Blocked: {exc}", file=sys.stderr)
        return 2
    print(json.dumps(result, ensure_ascii=False, indent=2))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
