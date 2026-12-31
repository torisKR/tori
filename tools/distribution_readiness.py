#!/usr/bin/env python3
"""Offline, report-only evidence for a future Tori desktop release."""
import argparse
import hashlib
import json
import os
from pathlib import Path
import re
import stat
import sys

MAX_ARTIFACT_BYTES = 2 * 1024**3
CHUNK_BYTES = 1024**2
SOURCE_METADATA_LIMIT = 1024**2
STABLE = re.compile(r"(?:0|[1-9][0-9]{0,8})\.(?:0|[1-9][0-9]{0,8})\.(?:0|[1-9][0-9]{0,8})", re.ASCII)
COMMIT = re.compile(r"[0-9a-f]{40}", re.ASCII)
TARGETS = {
    ("homebrew", "macos"): {"dmg", "zip"},
    ("winget", "windows"): {"exe"},
}
BLOCKERS = (
    "source_preview_packaging_not_authorized",
    "independent_runtime_isolation_and_distribution_rights_review",
    "stable_release_and_exact_source_artifact_provenance",
    "independent_tori_install_identity_and_upgrade_uninstall_safety",
    "target_signing_and_macos_notarization_review",
    "published_immutable_github_release_asset_identity_and_digest_match",
    "target_os_arch_install_upgrade_uninstall_and_manager_validation",
    "manager_name_or_package_id_availability_and_submission_review",
)


class InvalidEvidence(ValueError):
    """A diagnostic only; never attempt recovery by following links or executing."""


def regular_info(path):
    result = path.lstat()
    reparse = getattr(stat, "FILE_ATTRIBUTE_REPARSE_POINT", 0)
    if not stat.S_ISREG(result.st_mode) or getattr(result, "st_file_attributes", 0) & reparse:
        raise InvalidEvidence("not-a-regular-file")
    return result


def stamp(info):
    return info.st_dev, info.st_ino, info.st_size, info.st_mtime_ns, info.st_ctime_ns


def digest_file(path, limit=MAX_ARTIFACT_BYTES):
    """Read exactly one explicitly selected file, not its archive contents."""
    try:
        before = regular_info(path)
        if before.st_size == 0:
            raise InvalidEvidence("empty-file")
        if not 0 < before.st_size <= limit:
            raise InvalidEvidence("file-size-out-of-bounds")
        # NONBLOCK prevents a changed path from blocking on a POSIX FIFO.
        # NOFOLLOW supplements the pre/post identity check where supported.
        flags = os.O_RDONLY
        for name in ("O_BINARY", "O_CLOEXEC", "O_NOFOLLOW", "O_NONBLOCK"):
            flags |= getattr(os, name, 0)
        digest = hashlib.sha256()
        count = 0
        with os.fdopen(os.open(path, flags), "rb") as stream:
            opened = os.fstat(stream.fileno())
            if not stat.S_ISREG(opened.st_mode) or stamp(opened) != stamp(before):
                raise InvalidEvidence("file-identity-changed")
            while count < before.st_size:
                chunk = stream.read(min(CHUNK_BYTES, before.st_size - count))
                if not chunk:
                    raise InvalidEvidence("file-size-changed")
                count += len(chunk)
                digest.update(chunk)
            if stream.read(1) or stamp(os.fstat(stream.fileno())) != stamp(before):
                raise InvalidEvidence("file-changed-during-read")
        if stamp(regular_info(path)) != stamp(before):
            raise InvalidEvidence("file-identity-changed")
        return count, digest.hexdigest()
    except (OSError, UnicodeError) as exc:
        # Don't echo a potentially sensitive local pathname.
        raise InvalidEvidence("file-unreadable-or-changed") from exc


def source_metadata():
    # Fixed local source metadata only: no Git commands, directory search or
    # release-service/config inspection. This is not commit attestation.
    path = Path(__file__).parent.parent / "package.json"
    try:
        info = regular_info(path)
        if not 0 < info.st_size <= SOURCE_METADATA_LIMIT:
            raise InvalidEvidence("invalid-source-metadata")
        with path.open("rb") as stream:
            raw = stream.read(SOURCE_METADATA_LIMIT + 1)
        if len(raw) > SOURCE_METADATA_LIMIT:
            raise InvalidEvidence("invalid-source-metadata")
        data = json.loads(raw)
        if data.get("name") != "tori" or data.get("repository", {}).get("url") != "https://github.com/torisKR/tori.git":
            raise InvalidEvidence("wrong-source-project")
        version = data.get("version")
        if not isinstance(version, str) or not re.fullmatch(r"[0-9A-Za-z.+-]{1,64}", version, re.ASCII):
            raise InvalidEvidence("invalid-source-version")
        return {"name": "tori", "checkout_version": version, "stable_version_syntax": bool(STABLE.fullmatch(version))}
    except (OSError, UnicodeError, json.JSONDecodeError, AttributeError) as exc:
        raise InvalidEvidence("invalid-source-metadata") from exc


def candidate_evidence(args, source):
    values = (args.manager, args.platform, args.arch, args.artifact_type, args.version, args.source_commit, args.artifact)
    if all(value is None for value in values):
        return None
    if any(value is None for value in values):
        raise InvalidEvidence("candidate-requires-all-seven-options")
    if args.artifact_type not in TARGETS.get((args.manager, args.platform), set()):
        raise InvalidEvidence("unsupported-manager-platform-type")
    if not STABLE.fullmatch(args.version):
        raise InvalidEvidence("stable-version-required")
    if not COMMIT.fullmatch(args.source_commit) or args.source_commit == "0" * 40:
        raise InvalidEvidence("full-nonzero-source-commit-required")
    # No URL/UNC/device namespace inputs. The tool cannot independently
    # determine whether a filesystem mount is remote; use local files only.
    if not args.artifact or args.artifact.startswith(("//", "\\\\")) or "://" in args.artifact or "\x00" in args.artifact:
        raise InvalidEvidence("local-artifact-path-required")
    path = Path(args.artifact)
    if path.suffix.lower() != "." + args.artifact_type:
        raise InvalidEvidence("artifact-extension-type-mismatch")
    count, digest = digest_file(path)
    return {
        "classification": "local_candidate_bytes_only",
        "declared_manager": args.manager,
        "declared_platform": args.platform,
        "declared_architecture": args.arch,
        "declared_artifact_type": args.artifact_type,
        "declared_version": args.version,
        "declared_source_commit": args.source_commit,
        "version_matches_this_checkout": args.version == source["checkout_version"],
        "local_byte_count": count,
        "local_sha256": digest,
        "artifact_provenance_verified": False,
    }


def main(argv=None):
    parser = argparse.ArgumentParser(description=__doc__, allow_abbrev=False)
    parser.add_argument("--manager", choices=("homebrew", "winget"))
    parser.add_argument("--platform", choices=("macos", "windows"))
    parser.add_argument("--arch", choices=("x64", "arm64"))
    parser.add_argument("--artifact-type", choices=("dmg", "zip", "exe"))
    parser.add_argument("--version", help="Declared stable Tori major.minor.patch (not an attestation)")
    parser.add_argument("--source-commit", help="Declared full source commit (syntax only)")
    parser.add_argument("--artifact", help="One local regular file, explicitly selected for byte hashing")
    args = parser.parse_args(argv)
    try:
        source = source_metadata()
        evidence = candidate_evidence(args, source)
    except InvalidEvidence as exc:
        print(json.dumps({"status": "INVALID_INPUT", "diagnostic": str(exc), "release_ready": False}), file=sys.stderr)
        return 2
    report = {
        "report_kind": "tori_distribution_evidence_v1",
        "status": "HOLD",
        "release_ready": False,
        "source": source,
        "blockers": list(BLOCKERS),
        "candidate_evidence": evidence,
    }
    print(json.dumps(report, indent=2, ensure_ascii=True))
    return 1  # Deliberately nonzero: this source preview cannot authorize release.


if __name__ == "__main__":
    sys.exit(main())
