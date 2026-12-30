"""Report known held Alma import objects in an explicitly selected Tori HEAD.

This is a metadata report, not a licensing decision or a merge gate.
"""
from collections import Counter
import argparse
import hashlib
import json
import os
from pathlib import Path
import re
import signal
import subprocess
import sys
import threading
import time

ROOT = Path(__file__).resolve().parent.parent
POLICY = "docs/alma-import/held-audit.json"
POLICY_BLOB = "7b3b880c62f9d8301284ce1738021f3bd267df4f"
PIN = "4d1aee9d12f1e716472a132b5aed1176fd628243"
PARTS = tuple(f"held-{i:02}.jsonl" for i in range(6))
RECEIPTS = (
    ("docs/non-audio-supplement.json", "entries"),
    ("docs/lucide-supplement.json", "accepted"),
)
SHA = re.compile(r"[0-9a-f]{40}\Z")
HEX256 = re.compile(r"[0-9a-f]{64}\Z")
MAX_BYTES = 8 * 1024 * 1024
MAX_ENTRIES = 100_000


class Incomplete(ValueError):
    """Metadata is invalid or unavailable; never report a clean result."""


def need(ok, code):
    if not ok:
        raise Incomplete(code)


def safe_path(path):
    return (isinstance(path, str) and "\0" not in path
            and all(p not in ("", ".", "..") for p in path.split("/")))


def valid_sha(sha):
    return isinstance(sha, str) and SHA.fullmatch(sha) is not None


def unique_object(pairs):
    result = {}
    for k, v in pairs:
        need(k not in result, "duplicate_json_key")
        result[k] = v
    return result


def object_json(raw):
    try:
        v = json.loads(raw.decode("utf-8"), object_pairs_hook=unique_object)
        need(isinstance(v, dict), "invalid_json_object")
        return v
    except (UnicodeError, json.JSONDecodeError):
        raise Incomplete("invalid_json") from None


def blob_id(raw):
    return hashlib.sha1(b"blob " + str(len(raw)).encode("ascii") + b"\0" + raw).hexdigest()


def parse_tree(raw):
    """Parse git ls-tree -r -t -z --full-tree metadata, including directories."""
    need(len(raw) <= MAX_BYTES, "tree_too_large")
    need(not raw or raw.endswith(b"\0"), "incomplete_tree")
    result = {}
    for row in raw.split(b"\0")[:-1]:
        try:
            header, name = row.split(b"\t", 1)
            mode, kind, sha = header.decode("ascii").split(" ")
            path = name.decode("utf-8", errors="surrogateescape")
        except (ValueError, UnicodeError):
            raise Incomplete("invalid_tree_row") from None
        need(safe_path(path) and valid_sha(sha) and path not in result,
             "invalid_or_duplicate_tree_path")
        need((kind == "blob" and mode in ("100644", "100755", "120000"))
             or (kind == "tree" and mode == "040000")
             or (kind == "commit" and mode == "160000"), "invalid_tree_mode")
        need(len(result) < MAX_ENTRIES, "too_many_tree_entries")
        result[path] = (mode, sha)
    return result


def load_policy(read_blob, policy):
    """Only read the six fixed held manifests and two fixed supplement receipts."""
    need(policy.get("upstream_commit") == PIN, "wrong_upstream_pin")
    need(policy.get("held_count") == 2809, "wrong_held_count")
    parts = policy.get("held_manifest_parts", [])
    need([p.get("path") for p in parts] == list(PARTS), "invalid_held_parts")
    held = {}
    for p in parts:
        need(valid_sha(p.get("git_blob")), "invalid_held_manifest_blob")
        raw = read_blob("docs/alma-import/" + p["path"], p["git_blob"])
        digest = p.get("sha256")
        need(isinstance(digest, str) and HEX256.fullmatch(digest)
             and hashlib.sha256(raw).hexdigest() == digest
             and blob_id(raw) == p["git_blob"], "held_manifest_digest")
        lines = raw.splitlines()
        need(len(lines) == p.get("count"), "held_manifest_count")
        for line in lines:
            row = object_json(line)
            path, sha, mode = row.get("path"), row.get("sha"), row.get("mode")
            need(safe_path(path) and valid_sha(sha) and path not in held
                 and mode in ("100644", "100755", "120000")
                 and isinstance(row.get("size"), int) and row["size"] >= 0,
                 "invalid_held_entry")
            held[path] = (mode, sha)
    need(len(held) == policy["held_count"], "held_total")
    exceptions = {}
    receipts = policy.get("supplement_receipts", [])
    need([p.get("path") for p in receipts] == [x[0] for x in RECEIPTS],
         "invalid_supplement_receipts")
    for receipt, (path, key), expected_count in zip(receipts, RECEIPTS, (3, 73)):
        need(valid_sha(receipt.get("git_blob")), "invalid_supplement_receipt_blob")
        raw = read_blob(path, receipt["git_blob"])
        need(blob_id(raw) == receipt["git_blob"],
             "supplement_receipt_digest")
        data = object_json(raw)
        rows = data.get(key)
        need(data.get("commit") == PIN and isinstance(rows, list)
             and len(rows) == receipt.get("count") == expected_count,
             "supplement_receipt_count")
        for row in rows:
            p, sha = row.get("path"), row.get("sha")
            need(safe_path(p) and valid_sha(sha) and p not in exceptions
                 and p in held and held[p][1] == sha
                 and row.get("mode", held[p][0]) == held[p][0],
                 "invalid_supplement_exception")
            exceptions[p] = ("supplement", *held[p])
    originals = {sha for _, sha in held.values()}
    rows = policy.get("replacement_exceptions", [])
    need(len(rows) == 15, "replacement_exception_count")
    for row in rows:
        p, old, new, mode = (row.get(k) for k in
                             ("path", "original_blob", "replacement_blob", "mode"))
        need(safe_path(p) and p in held and p not in exceptions
             and old == held[p][1] and valid_sha(new) and new not in originals
             and mode == "100644", "invalid_replacement_exception")
        exceptions[p] = ("replacement", mode, new)
    need(len(exceptions) == 91, "exception_total")
    return held, exceptions


def report(tree, held, exceptions):
    originals = {sha for _, sha in held.values()}
    counts = Counter({
        "tracked_entries": sum(mode != "040000" for mode, _ in tree.values()),
        "tracked_directories": sum(mode == "040000" for mode, _ in tree.values()),
        "held_paths": len(held),
        "occupied_held_paths": 0, "matched_supplements": 0,
        "matched_replacements": 0, "held_original_blob": 0,
        "held_path_unreviewed": 0,
    })
    for path, (mode, sha) in tree.items():
        if path in held:
            counts["occupied_held_paths"] += 1
        entry = exceptions.get(path)
        if entry and (mode, sha) == entry[1:]:
            counts["matched_supplements" if entry[0] == "supplement"
                   else "matched_replacements"] += 1
        elif mode in ("100644", "100755", "120000") and sha in originals:
            counts["held_original_blob"] += 1
        elif path in held:
            counts["held_path_unreviewed"] += 1
    counts["absent_held_paths"] = len(held) - counts["occupied_held_paths"]
    counts["exceptions_not_exactly_present"] = len(exceptions) - (
        counts["matched_supplements"] + counts["matched_replacements"])
    return {"status": "review" if (counts["held_original_blob"]
                                   or counts["held_path_unreviewed"]) else "clean",
            "counts": dict(counts)}


def bounded_output(argv, env, *, max_bytes=MAX_BYTES, timeout=30):
    """Read at most max_bytes + 1 bytes, then stop and reap our own child."""
    need(isinstance(max_bytes, int) and max_bytes >= 0 and timeout > 0,
         "invalid_metadata_limit")
    own_group = os.name == "posix"
    deadline = time.monotonic() + timeout
    try:
        p = subprocess.Popen(argv, env=env, stdin=subprocess.DEVNULL,
                             stdout=subprocess.PIPE, stderr=subprocess.DEVNULL,
                             bufsize=0, start_new_session=own_group)
    except OSError:
        raise Incomplete("git_unavailable") from None
    data = bytearray()
    read_error = None
    normal_eof = False
    done = threading.Event()

    def read_pipe():
        nonlocal read_error, normal_eof
        try:
            while len(data) <= max_bytes:
                chunk = p.stdout.read(min(65536, max_bytes + 1 - len(data)))
                if chunk == b"":
                    normal_eof = True
                    return
                if not isinstance(chunk, bytes):
                    read_error = "git_metadata_unavailable"
                    return
                data.extend(chunk)
                if len(data) > max_bytes:
                    read_error = "git_metadata_too_large"
                    return
        except BaseException:
            # This is the worker, not the main thread. No incomplete prefix
            # may be returned as a successful read, even on unexpected faults.
            read_error = "git_metadata_unavailable"
        finally:
            done.set()

    reader = threading.Thread(target=read_pipe, daemon=True)
    failed = True
    try:
        try:
            reader.start()
        except RuntimeError:
            raise Incomplete("git_metadata_unavailable") from None
        need(done.wait(max(0, deadline - time.monotonic())), "git_metadata_timeout")
        need(normal_eof and read_error is None, read_error or "git_metadata_unavailable")
        try:
            rc = p.wait(timeout=max(0, deadline - time.monotonic()))
        except subprocess.TimeoutExpired:
            raise Incomplete("git_metadata_timeout") from None
        need(time.monotonic() <= deadline, "git_metadata_timeout")
        need(rc == 0, "git_metadata_unavailable")
        failed = False
        return bytes(data)
    finally:
        interrupted = isinstance(sys.exc_info()[1], (KeyboardInterrupt, SystemExit))
        cleanup_failed = False
        if failed and (p.poll() is None or reader.is_alive()):
            # Only the fresh child group on POSIX, or the direct child elsewhere.
            # No lookup or signal of an unrelated user process.
            if own_group:
                try:
                    os.killpg(p.pid, signal.SIGKILL)
                except OSError:
                    pass
            if p.poll() is None:
                try:
                    p.kill()
                except OSError:
                    pass
        try:
            p.wait(timeout=2)
        except (subprocess.TimeoutExpired, OSError):
            cleanup_failed = True
        if reader.ident is not None:
            reader.join(timeout=2)
        try:
            p.stdout.close()
        except (OSError, ValueError):
            cleanup_failed = True
        if (cleanup_failed or reader.is_alive()) and not interrupted:
            raise Incomplete("git_cleanup_failed") from None


def local_git(root, *args):
    need(os.name == "posix", "platform_unverified")
    # Fixed metadata commands only, no shell, remotes, hooks or worktree blobs.
    # No lazy object fetch; omit inherited Git routing/config/credential env.
    env = {k: os.environ[k] for k in ("PATH", "SystemRoot", "PATHEXT")
           if k in os.environ}
    env.update(GIT_CONFIG_NOSYSTEM="1", GIT_CONFIG_GLOBAL=os.devnull,
               GIT_NO_REPLACE_OBJECTS="1", GIT_NO_LAZY_FETCH="1",
               GIT_ALLOW_PROTOCOL="", GIT_PROTOCOL_FROM_USER="0",
               GIT_TERMINAL_PROMPT="0", GIT_OPTIONAL_LOCKS="0",
               LC_ALL="C")
    return bounded_output(["git", "-C", str(root), *args], env)


def run_head(expected, git, *, policy_blob=POLICY_BLOB):
    need(valid_sha(expected), "invalid_head")
    actual = git("rev-parse", "--verify", "HEAD^{commit}").decode("ascii").strip()
    need(actual == expected, "head_mismatch")
    tree = parse_tree(git("ls-tree", "-r", "-t", "-z", "--full-tree", expected))

    def read_blob(path, expected_blob):
        # Only the exact reviewed manifest blobs; stop BEFORE reading a changed path.
        need(valid_sha(expected_blob) and tree.get(path) == ("100644", expected_blob),
             "manifest_tree_mismatch")
        raw = git("cat-file", "blob", f"{expected}:{path}")
        need(blob_id(raw) == expected_blob, "manifest_tree_mismatch")
        return raw

    policy = object_json(read_blob(POLICY, policy_blob))
    held, exceptions = load_policy(read_blob, policy)
    return report(tree, held, exceptions)


def main(argv=None):
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--head", required=True, help="exact 40-hex current HEAD commit")
    args = parser.parse_args(argv)
    try:
        result = run_head(args.head, lambda *a: local_git(ROOT, *a))
    except (Incomplete, KeyError, TypeError, AttributeError, UnicodeError) as error:
        code = str(error) if isinstance(error, Incomplete) else "invalid_metadata"
        print(json.dumps({"status": "incomplete", "reason": code}, sort_keys=True))
        return 2
    print(json.dumps(result, sort_keys=True))
    return 0   # report only: review is not a blocker, and zero is not clearance


if __name__ == "__main__":
    raise SystemExit(main())
