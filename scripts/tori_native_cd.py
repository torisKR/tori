"""Exact main-push native CD orchestration; current native readiness is blocked.

The triggering Source verification run and source checkout are independently
bound before any candidate or write operation. Preview commits have immutable
per-commit prerelease versions; stable versions are never retagged. There is
no flag, environment toggle or arbitrary artifact input that authorizes the
currently incomplete native pipeline.
"""
import argparse
import hashlib
import json
import os
from pathlib import Path
import re
import stat
import subprocess
import sys
import tempfile
from urllib.parse import quote

import tori_release_gate as gate


ROOT = Path(__file__).resolve().parents[1]
REPO = "torisKR/tori"
REPO_ID = 1518362903
TARGETS = ("macos-arm64", "windows-x64")
MANIFEST = "tori-release-manifest.json"
VERSION = re.compile(r"(0|[1-9][0-9]{0,4})\.(0|[1-9][0-9]{0,4})\.(0|[1-9][0-9]{0,4})(-dev)?\Z")
HEX64 = re.compile(r"[0-9a-f]{64}\Z")
MAX_ARTIFACT = 4 * 1024**3
MAX_JSON = 1024 * 1024
MAX_MANIFEST = 128 * 1024
RECEIPTS = ("build.json", "install-smoke.json", "platform-signature.json", "runtime-smoke.json", "sbom.json")


def need(ok, reason):
    if not ok:
        raise gate.Blocked(reason)


def version_policy(version, source):
    match = VERSION.fullmatch(version) if type(version) is str else None
    need(match and gate.SHA.fullmatch(source or "") and source != "0" * 40,
         "committed Tori version or source SHA invalid")
    parts = [int(v) for v in match.groups()[:3]]
    need(any(parts) and all(v <= 65535 for v in parts), "committed version outside native numeric bound")
    base = ".".join(str(v) for v in parts)
    channel = "preview" if match.group(4) else "stable"
    build_version = f"{base}-preview.g{source}" if channel == "preview" else base
    return {"version": base, "build_version": build_version, "tag": "v" + build_version,
            "channel": channel, "committed_version": version}


def exact_repo(obj):
    return type(obj) is dict and obj.get("full_name") == REPO and type(obj.get("id")) is int and obj["id"] == REPO_ID


def event_intent(event, *, event_name, repository, repo_id, build_run_id):
    need(event_name == "workflow_run" and repository == REPO and repo_id == str(REPO_ID)
         and gate.RUN_ID.fullmatch(build_run_id or ""), "not an owned native CD workflow-run context")
    need(type(event) is dict and event.get("action") == "completed" and exact_repo(event.get("repository")),
         "workflow event is not the exact owned repository completion")
    run = event.get("workflow_run")
    need(type(run) is dict and exact_repo(run.get("head_repository"))
         and run.get("head_branch") == "main" and run.get("event") == "push"
         and run.get("path") == ".github/workflows/check.yml"
         and run.get("status") == "completed" and run.get("conclusion") == "success",
         "source CI event is not a successful owned main push")
    commit = run.get("head_sha")
    need(type(commit) is str and gate.SHA.fullmatch(commit) and commit != "0" * 40,
         "source CI event commit invalid")
    need(all(gate.positive_integer(run.get(k)) for k in ("id", "run_attempt", "run_number")),
         "source CI event run/attempt/sequence invalid")
    return {"source_commit": commit, "run_id": run["id"], "source_ci_run_id": str(run["id"]),
            "source_ci_run_attempt": run["run_attempt"], "release_sequence": str(run["run_number"]),
            "build_run_id": build_run_id}


def local_tag(root, tag):
    # Presence check is separate from resolving the peeled object. Absence
    # cannot be used to authorize replacing an existing tag.
    env = {k: os.environ[k] for k in ("PATH", "SystemRoot", "PATHEXT") if k in os.environ}
    env.update(GIT_CONFIG_GLOBAL=os.devnull, GIT_CONFIG_NOSYSTEM="1", GIT_NO_REPLACE_OBJECTS="1",
               GIT_NO_LAZY_FETCH="1", GIT_ALLOW_PROTOCOL="", GIT_PROTOCOL_FROM_USER="0",
               GIT_OPTIONAL_LOCKS="0", GIT_TERMINAL_PROMPT="0", LC_ALL="C")
    r = subprocess.run(["git", "-C", str(root), "show-ref", "--verify", "--quiet", "refs/tags/" + tag],
                       stdin=subprocess.DEVNULL, stdout=subprocess.PIPE, stderr=subprocess.DEVNULL,
                       timeout=20, check=False, env=env)
    if r.returncode == 1:
        return None
    need(r.returncode == 0, "cannot check exact release tag")
    return gate.git_read(root, "rev-parse", "--verify", "refs/tags/" + tag + "^{commit}").strip().decode("ascii")


def checkout_intent(root, request):
    commit = request["source_commit"]
    need(gate.git_read(root, "rev-parse", "--verify", "HEAD^{commit}").strip().decode("ascii") == commit,
         "checkout differs from exact source CI commit")
    need(gate.git_read(root, "rev-parse", "--verify", "refs/remotes/origin/main^{commit}").strip().decode("ascii") == commit,
         "source CI commit is not the fetched current main head")
    tree = gate.git_read(root, "rev-parse", "--verify", "HEAD^{tree}").strip().decode("ascii")
    need(bool(gate.SHA.fullmatch(tree)) and tree != "0" * 40, "source tree missing")
    package = gate.parse_json(gate.git_read(root, "show", commit + ":package.json"))
    need(package.get("name") == "tori", "wrong committed product")
    req = {**request, **version_policy(package.get("version"), commit), "source_tree": tree}
    need(not gate.git_read(root, "status", "--porcelain", "--untracked-files=all"), "source checkout is not clean")
    found = local_tag(root, req["tag"])
    need(found is None or found == commit, "immutable release tag already points at another commit")
    return req


def check_source_ci(request, run, jobs):
    attempt = gate.check_ci_run(request, run)
    need(attempt == request["source_ci_run_attempt"] and
         gate.positive_integer(run.get("run_number")) and str(run["run_number"]) == request["release_sequence"] and
         exact_repo(run.get("head_repository")), "source CI run attempt/sequence/repository changed")
    gate.check_ci_jobs(request, attempt, jobs)


def preflight(request, run, jobs, held):
    check_source_ci(request, run, jobs)
    gate.check_held_report(held)
    # The existing independent hard gate is NOT softened, bypassed for
    # preview, or made dependent on a self-asserted receipt.
    try:
        gate.require_reviewed_native_pipeline()
    except gate.Blocked as exc:
        return {**request, "status": "native-cd-blocked", "native_gate_ready": False,
                "native_admitted": False, "release_ready": False, "reason": str(exc)}
    return {**request, "status": "source-gate-passed", "native_gate_ready": True,
            "native_admitted": False, "release_ready": False}


def exact_cli_env():
    # No credential is sent to build/readiness or native tests. The release
    # command receives GH_TOKEN only in the dedicated publish job.
    allowed = ("PATH", "HOME", "SystemRoot", "PATHEXT", "TEMP", "TMP", "TMPDIR",
               "RUNNER_TEMP", "GOTOOLCHAIN", "GOPROXY", "GOSUMDB", "GOMODCACHE", "GOCACHE")
    env = {k: os.environ[k] for k in allowed if k in os.environ}
    env.update(GIT_CONFIG_GLOBAL=os.devnull, GIT_CONFIG_NOSYSTEM="1", GIT_NO_REPLACE_OBJECTS="1",
               GIT_TERMINAL_PROMPT="0", PYTHONDONTWRITEBYTECODE="1", GOTOOLCHAIN="local")
    return env


def json_command(argv, *, env=None, timeout=60, cwd=ROOT):
    result = subprocess.run(argv, cwd=cwd, env=exact_cli_env() if env is None else env,
                            stdin=subprocess.DEVNULL, stdout=subprocess.PIPE, stderr=subprocess.PIPE,
                            timeout=timeout, check=False)
    need(result.returncode == 0 and len(result.stdout) <= MAX_JSON, "reviewed command unavailable or blocked")
    return gate.parse_json(result.stdout)


def manifest_tool(*args):
    return ["go", "run", "-mod=readonly", "./cmd/tori-release-verify", *args]


def recipe_tool(*args):
    return ["go", "-C", str(ROOT / "desktop-native"), "run", "-mod=readonly", "./packaging/tori/nativepack", *args]


def target_filename(request, target):
    need(target in TARGETS, "unreviewed CD native target")
    return "Tori-" + request["build_version"] + "-" + target + (".dmg" if target == "macos-arm64" else ".exe")


def intent_args(request):
    return ["--source-commit", request["source_commit"], "--source-tree", request["source_tree"],
            "--version", request["version"], "--build-version", request["build_version"], "--tag", request["tag"],
            "--channel", request["channel"], "--source-ci-run-id", request["source_ci_run_id"],
            "--source-ci-run-attempt", str(request["source_ci_run_attempt"]),
            "--release-sequence", request["release_sequence"], "--build-run-id", request["build_run_id"]]


def require_admission(request):
    # Recheck independently both on the read/build runner and before any
    # write token is used. An exit-0 placeholder is not readiness evidence.
    gate.require_reviewed_native_pipeline()
    recipe = json_command(recipe_tool("readiness"))
    need(recipe.get("status") == "ready" and recipe.get("native_recipe_ready") is True
         and recipe.get("targets") == list(TARGETS), "reviewed native recipe is not ready")
    manifest = json_command(manifest_tool("readiness"))
    need(manifest.get("schema_version") == 1 and manifest.get("status") == "ready" and manifest.get("release_ready") is False and all(manifest.get(k) is True for k in
         ("candidate_verification_ready", "manifest_signing_ready", "published_verification_ready")),
         "reviewed release-manifest verification/signing is not ready")
    return {**request, "status": "native-admitted", "native_gate_ready": True,
            "native_admitted": True, "release_ready": False}


def checked_regular(path, max_bytes):
    before = path.lstat()
    need(stat.S_ISREG(before.st_mode) and before.st_nlink == 1 and
         not getattr(before, "st_file_attributes", 0) & getattr(stat, "FILE_ATTRIBUTE_REPARSE_POINT", 0x400)
         and 0 < before.st_size <= max_bytes, "candidate asset is linked, empty or invalid")
    need(path.resolve(strict=True) == path and path.is_absolute(), "candidate asset path is aliased")
    if os.name == "posix":
        need(before.st_uid == os.geteuid() and not stat.S_IMODE(before.st_mode) & 0o7022,
             "candidate asset not owner-controlled")
    return before


def file_digest(path, max_bytes=MAX_ARTIFACT):
    before = checked_regular(path, max_bytes)
    flags = os.O_RDONLY | getattr(os, "O_BINARY", 0) | getattr(os, "O_NOFOLLOW", 0) | getattr(os, "O_NONBLOCK", 0)
    with os.fdopen(os.open(path, flags), "rb") as f:
        opened = os.fstat(f.fileno())
        need(os.path.samestat(before, opened) and opened.st_mode == before.st_mode and
             opened.st_nlink == 1 and opened.st_size == before.st_size, "candidate asset changed before read")
        h = hashlib.sha256()
        remain = opened.st_size
        while remain:
            part = f.read(min(remain, 1024 * 1024))
            need(part, "candidate truncated")
            h.update(part)
            remain -= len(part)
        finished = os.fstat(f.fileno())
        current = path.lstat()
        def snapshot(s):
            return (s.st_dev, s.st_ino, s.st_mode, s.st_nlink, s.st_size, s.st_mtime_ns, s.st_ctime_ns)
        need(not f.read(1) and snapshot(before) == snapshot(finished) == snapshot(current), "candidate asset changed during hashing")
    return {"filename": path.name, "size_bytes": before.st_size, "sha256": h.hexdigest()}


def checked_directory(path, *, private=False):
    current = path.lstat()
    need(path.is_absolute() and path.resolve(strict=True) == path and stat.S_ISDIR(current.st_mode) and
         not getattr(current, "st_file_attributes", 0) & getattr(stat, "FILE_ATTRIBUTE_REPARSE_POINT", 0x400),
         "candidate directory missing or aliased")
    if os.name == "posix":
        mode = stat.S_IMODE(current.st_mode)
        need(current.st_uid == os.geteuid() and not mode & 0o7022 and (not private or mode == 0o700),
             "candidate directory not owner-controlled/private")
    else:
        # Aggregation/promotion is intentionally Ubuntu only. A Windows
        # producer can provide target data, not an owner-private aggregate.
        need(not private, "owner-private aggregate requires verified POSIX host")
    return current


def exact_entries(path, names, *, private=False):
    checked_directory(path, private=private)
    need({x.name for x in path.iterdir()} == set(names), "candidate contains missing or extra paths")


def target_records(request, target, directory):
    filename = target_filename(request, target)
    exact_entries(directory, (filename, *RECEIPTS))
    return {"target": target, "asset": file_digest(directory / filename),
            "receipts": [file_digest(directory / name, MAX_MANIFEST) for name in RECEIPTS]}


def verify_target_candidate(request, target, directory):
    # The future native producer/verifier must authenticate every real native
    # transcript and return exact target/asset/five receipt digests. A magic
    # file, structural-only candidate check or status Boolean is insufficient.
    local = target_records(request, target, directory)
    verified = json_command(manifest_tool("verify-candidate", "--mode", "target", "--candidate-dir", str(directory),
                                          "--target", target, *intent_args(request)), timeout=300)
    need(verified == {"status": "verified-native-candidate", **local}, "independent target candidate verification failed")
    need(target_records(request, target, directory) == local, "target changed during independent verification")
    return local


def aggregate_records(request, root):
    # Exact Go verifier combined layout: installer files at root, one sibling
    # target directory containing only the five JSON binding receipts.
    names = [target_filename(request, t) for t in TARGETS]
    exact_entries(root, (*names, *TARGETS), private=True)
    records = {}
    for target, filename in zip(TARGETS, names):
        exact_entries(root / target, RECEIPTS, private=True)
        for path in (root / filename, *(root / target / name for name in RECEIPTS)):
            maximum = MAX_ARTIFACT if path.name == filename else MAX_MANIFEST
            need(stat.S_IMODE(checked_regular(path, maximum).st_mode) == 0o600,
                 "aggregate files require exact owner-private mode")
        records[target] = {"target": target, "asset": file_digest(root / filename),
                           "receipts": [file_digest(root / target / name, MAX_MANIFEST) for name in RECEIPTS]}
    return records


def copy_verified_file(source, destination, record, maximum):
    # Never copy unknown entries, symlinks, hardlinks, extra bytes, or an
    # existing destination. Open nofollow on the owner-private POSIX host,
    # bound the stream by the exact reviewed size, hash during copy, and
    # independently read back the final destination. No executable mode.
    need(os.name == "posix" and hasattr(os, "O_NOFOLLOW") and source.name == destination.name == record["filename"],
         "aggregate copy requires exact reviewed POSIX paths")
    before = checked_regular(source, maximum)
    need(before.st_size == record["size_bytes"], "verified source size changed")
    flags = os.O_RDONLY | os.O_NOFOLLOW | getattr(os, "O_NONBLOCK", 0)
    def snapshot(st):
        return (st.st_dev, st.st_ino, st.st_uid, st.st_mode, st.st_nlink, st.st_size, st.st_mtime_ns, st.st_ctime_ns)
    with os.fdopen(os.open(source, flags), "rb") as src:
        need(snapshot(before) == snapshot(os.fstat(src.fileno())), "verified source changed before copy")
        with os.fdopen(os.open(destination, os.O_WRONLY | os.O_CREAT | os.O_EXCL | os.O_NOFOLLOW, 0o600), "wb") as dst:
            remain = before.st_size
            h = hashlib.sha256()
            while remain:
                part = src.read(min(remain, 1024 * 1024))
                need(part, "verified source truncated")
                h.update(part)
                dst.write(part)
                remain -= len(part)
            need(not src.read(1) and h.hexdigest() == record["sha256"] and
                 snapshot(before) == snapshot(os.fstat(src.fileno())) == snapshot(source.lstat()),
                 "verified source changed while copying")
    need(file_digest(destination, maximum) == record and stat.S_IMODE(destination.lstat().st_mode) == 0o600,
         "aggregate readback differs from verified bytes")


def normalize_candidates(request, source, output, verified):
    need(os.name == "posix" and source.is_absolute() and output.is_absolute() and
         output.parent.resolve(strict=True) == output.parent and output == output.parent / output.name and
         not os.path.lexists(output) and not source.is_relative_to(output) and not output.is_relative_to(source),
         "aggregate output must be fresh, canonical, disjoint and owner-private")
    checked_directory(output.parent, private=True)
    exact_entries(source, TARGETS)
    local = {t: target_records(request, t, source / t) for t in TARGETS}
    need(local == verified, "source bytes or receipt inventory differs from independent verification")
    output.mkdir(mode=0o700)
    for target in TARGETS:
        target_dir = output / target
        target_dir.mkdir(mode=0o700)
        asset = local[target]["asset"]
        copy_verified_file(source / target / asset["filename"], output / asset["filename"], asset, MAX_ARTIFACT)
        for receipt in local[target]["receipts"]:
            name = receipt["filename"]
            receive = target_dir / name
            copy_verified_file(source / target / name, receive, receipt, MAX_MANIFEST)
    need(aggregate_records(request, output) == verified and
         {t: target_records(request, t, source / t) for t in TARGETS} == verified,
         "aggregate or input changed after copy")
    return output


def verify_aggregate_candidate(request, root, verified):
    need(aggregate_records(request, root) == verified, "aggregate bytes differ before verifier")
    # This future mode must authenticate the complete combined evidence, NOT
    # merely the current non-authorizing VerifyCandidateStructure helper.
    result = json_command(manifest_tool("verify-candidate", "--mode", "aggregate", "--candidate-root", str(root),
                                        *intent_args(request)), timeout=300)
    need(result == {"status": "verified-native-candidate-set", "targets": [verified[t] for t in TARGETS]} and
         aggregate_records(request, root) == verified, "independent aggregate native verification failed")



def build_target(request, target, output):
    require_admission(request)
    need(target in TARGETS and output.is_absolute() and not os.path.lexists(output),
         "candidate output must be a new explicit directory for a reviewed target")
    # Source-controlled recipe, not almapack or an ambient package tool.
    # Today recipe/readiness and the hard source gate stop before this call.
    result = json_command(recipe_tool("build", "--target", target, "--output", str(output),
                                      *intent_args(request)), timeout=1800)
    need(result.get("status") == "native-candidate-produced" and result.get("target") == target and
         result.get("source_commit") == request["source_commit"], "native recipe did not produce reviewed candidate")
    return verify_target_candidate(request, target, output)


def check_release_record(request, release, expected_id=None, *, draft=True):
    need(type(release) is dict and gate.positive_integer(release.get("id"))
         and (expected_id is None or release["id"] == expected_id)
         and release.get("tag_name") == request["tag"]
         and release.get("target_commitish") == request["source_commit"]
         and release.get("draft") is draft and release.get("prerelease") is (request["channel"] == "preview"),
         "GitHub release does not bind exact draft/tag/source/channel")
    return release["id"]


def expected_asset_urls(request, filename):
    return f"https://github.com/{REPO}/releases/download/{request['tag']}/{filename}"


def verify_uploaded_assets(request, release, expected):
    assets = release.get("assets")
    need(type(assets) is list and len(assets) == len(expected), "unexpected or missing GitHub release assets")
    seen, ids, result = set(), set(), []
    for asset in assets:
        need(type(asset) is dict, "invalid GitHub release asset")
        name = asset.get("name")
        aid = asset.get("id")
        need(name in expected and name not in seen and gate.positive_integer(aid) and aid not in ids,
             "unknown/duplicate release asset")
        row = expected[name]
        need(asset.get("state") == "uploaded" and type(asset.get("size")) is int and asset["size"] == row["size_bytes"]
             and asset.get("digest") == "sha256:" + row["sha256"]
             and asset.get("browser_download_url") == expected_asset_urls(request, name), "uploaded asset digest/size/URL differs")
        seen.add(name)
        ids.add(aid)
        result.append({**row, "asset_id": str(aid), "release_url": asset["browser_download_url"]})
    return sorted(result, key=lambda r: r["filename"])


class GitHubTransport:
    """Least-write transport, constructed only after independent admission."""
    def __init__(self):
        need(os.environ.get("GH_TOKEN"), "release write token unavailable")
        self.env = {**exact_cli_env(), "GH_TOKEN": os.environ["GH_TOKEN"], "GH_PROMPT_DISABLED": "1"}

    def api(self, path, method="GET", args=()):
        return json_command(["gh", "api", "--hostname", "github.com", "--method", method, path, *args],
                            env=self.env, timeout=120)

    def current_main(self):
        result = self.api(f"repos/{REPO}/git/ref/heads/main")
        need(result.get("ref") == "refs/heads/main" and result.get("object", {}).get("type") == "commit",
             "remote main ref unavailable")
        return result["object"].get("sha")

    def get_list(self, path):
        result = subprocess.run(["gh", "api", "--hostname", "github.com", "--method", "GET", path],
                                cwd=ROOT, env=self.env, stdin=subprocess.DEVNULL,
                                capture_output=True, timeout=120, check=False)
        need(result.returncode == 0 and len(result.stdout) <= MAX_JSON, "release inventory unavailable")
        return gate.parse_json(b'{"items":' + result.stdout + b'}')["items"]

    def optional_get(self, path):
        # Only an explicit REST HTTP 404 is evidence of absence. A timeout,
        # auth denial, server error or malformed response never allows mutation.
        r = subprocess.run(["gh", "api", "--hostname", "github.com", "--method", "GET", "--include", path],
                           cwd=ROOT, env=self.env, stdin=subprocess.DEVNULL,
                           capture_output=True, timeout=120, check=False)
        raw = r.stdout.replace(b"\r\n", b"\n")
        head, sep, body = raw.partition(b"\n\n")
        status = re.fullmatch(rb"HTTP/[0-9.]+ ([0-9]{3})(?: [^\r\n]*)?", head.split(b"\n", 1)[0])
        need(sep and status and len(body) <= MAX_JSON, "unverifiable GitHub response")
        if status[1] == b"404" and r.returncode != 0 and gate.parse_json(body).get("message") == "Not Found":
            return None
        need(status[1] == b"200" and r.returncode == 0, "GitHub exact lookup failed")
        return gate.parse_json(body)

    @staticmethod
    def check_tag(request, result):
        need(type(result) is dict and result.get("ref") == f"refs/tags/{request['tag']}"
             and result.get("object", {}).get("type") == "commit"
             and result["object"].get("sha") == request["source_commit"], "immutable lightweight tag differs from source")

    def verify_tag(self, request):
        self.check_tag(request, self.api(f"repos/{REPO}/git/ref/tags/{request['tag']}"))

    def verify_source_ci(self, request):
        # Do not reuse the earlier admission job's success after a long build.
        # The official run could have been rerun, cancelled, or superseded.
        run_id, attempt = request["run_id"], request["source_ci_run_attempt"]
        need(gate.positive_integer(run_id) and gate.positive_integer(attempt), "invalid source CI identity")
        run = self.api(f"repos/{REPO}/actions/runs/{run_id}")
        jobs = self.api(f"repos/{REPO}/actions/runs/{run_id}/attempts/{attempt}/jobs?per_page=100")
        check_source_ci(request, run, jobs)

    def check_release_inventory(self, request, own_draft_id=None):
        # Authenticated releases API includes drafts when the token has write
        # access. Bound page scan; incomplete or changing inventory blocks.
        # Stable promotion requires a strictly higher numeric version than
        # every already published stable release, not merely an unused tag.
        if own_draft_id is not None:
            need(gate.positive_integer(own_draft_id), "invalid own release id")
        stable = request["channel"] == "stable"
        candidate = tuple(int(v) for v in request["version"].split("."))
        seen_ids, seen_tags = set(), set()
        own_seen = False
        for page in range(1, 101):
            rows = self.get_list(f"repos/{REPO}/releases?per_page=100&page={page}")
            need(type(rows) is list and len(rows) <= 100, "invalid release inventory")
            for row in rows:
                need(type(row) is dict and type(row.get("tag_name")) is str and row["tag_name"] and
                     gate.positive_integer(row.get("id")) and type(row.get("draft")) is bool and
                     type(row.get("prerelease")) is bool, "invalid release inventory")
                rid, tag = row["id"], row["tag_name"]
                need(rid not in seen_ids and tag not in seen_tags, "duplicate release inventory; no overwrite")
                seen_ids.add(rid)
                seen_tags.add(tag)
                if tag == request["tag"] or rid == own_draft_id:
                    need(own_draft_id is not None and rid == own_draft_id and tag == request["tag"] and
                         row["draft"] and row["prerelease"] is (not stable),
                         "release or draft already exists/changed; no overwrite")
                    own_seen = True
                    continue
                if stable and not row["draft"] and not row["prerelease"]:
                    match = VERSION.fullmatch(tag[1:]) if tag.startswith("v") else None
                    need(match and match.group(4) is None, "published stable release has unreviewed version")
                    published = tuple(int(v) for v in match.groups()[:3])
                    need(any(published) and all(v <= 65535 for v in published),
                         "published stable version outside native numeric bound")
                    need(candidate > published, "stable version must exceed every published stable release")
            if len(rows) < 100:
                need(own_draft_id is None or own_seen, "exact release draft absent from inventory")
                return
        raise gate.Blocked("release inventory exceeds reviewed scan bound")

    def check_no_release(self, request):
        self.check_release_inventory(request)

    def create_or_verify_tag(self, request):
        self.check_no_release(request)
        path = f"repos/{REPO}/git/ref/tags/{request['tag']}"
        existing = self.optional_get(path)
        if existing is None:
            existing = self.api(f"repos/{REPO}/git/refs", "POST",
                                ("-f", f"ref=refs/tags/{request['tag']}", "-f", f"sha={request['source_commit']}"))
        self.check_tag(request, existing)
        self.verify_tag(request)

    def create_draft(self, request):
        self.check_no_release(request)
        return self.api(f"repos/{REPO}/releases", "POST",
                        ("-f", f"tag_name={request['tag']}", "-f", f"target_commitish={request['source_commit']}",
                         "-f", f"name=Tori {request['build_version']}", "-F", "draft=true",
                         "-F", "prerelease=" + str(request["channel"] == "preview").lower(), "-f", "make_latest=false",
                         "-f", f"body=Verified native Tori {request['channel']} release."))

    def upload(self, release_id, path):
        # Bind exact draft release ID, never an ambiguous tag lookup, and
        # do not request an asset replacement or retry a partial mutation.
        need(gate.positive_integer(release_id), "invalid release id")
        url = f"https://uploads.github.com/repos/{REPO}/releases/{release_id}/assets?name={quote(path.name, safe='')}"
        r = subprocess.run(["gh", "api", "--hostname", "github.com", "--method", "POST", url,
                           "-H", "Content-Type: application/octet-stream", "--input", str(path)],
                           cwd=ROOT, env=self.env, stdin=subprocess.DEVNULL, capture_output=True, timeout=600, check=False)
        need(r.returncode == 0, "draft asset upload failed; no retry/overwrite")

    def release(self, release_id):
        return self.api(f"repos/{REPO}/releases/{release_id}")

    def publish(self, release_id, request):
        return self.api(f"repos/{REPO}/releases/{release_id}", "PATCH",
                        ("-F", "draft=false", "-F", "prerelease=" + str(request["channel"] == "preview").lower(),
                         "-f", "make_latest=" + ("true" if request["channel"] == "stable" else "false")))


def promote(request, assets, verified_assets, transport, signer, verify_manifest):
    """Transport sequencing. Caller must independently verify native assets,
    active signing trust and the candidate set before constructing transport.
    No rollback deletes tags, drafts or assets after an uncertain mutation.
    """
    expected = {}
    for path in assets:
        row = file_digest(path)
        need(row["filename"] not in expected, "duplicate candidate asset")
        expected[row["filename"]] = row
    need(set(expected) == {target_filename(request, target) for target in TARGETS}, "exact two native installer candidates required")
    need(expected == verified_assets, "candidate bytes differ from independent verification")
    transport.verify_source_ci(request)
    need(transport.current_main() == request["source_commit"], "main moved before release creation")
    transport.create_or_verify_tag(request)
    draft = transport.create_draft(request)
    release_id = check_release_record(request, draft)
    need(draft.get("assets") == [], "release draft already has assets; no overwrite")
    for path in assets:
        need(file_digest(path) == expected[path.name], "candidate changed before upload")
        transport.upload(release_id, path)
    draft = transport.release(release_id)
    check_release_record(request, draft, release_id)
    rows = verify_uploaded_assets(request, draft, expected)
    manifest_path = signer(request, release_id, rows, draft)
    need(manifest_path.name == MANIFEST, "signed manifest asset name mismatch")
    manifest = file_digest(manifest_path)
    need(manifest["size_bytes"] <= MAX_MANIFEST, "signed release manifest too large")
    # Signer must independently verify signature, intent and actual candidate evidence
    # before returning the complete envelope; exact release binding follows upload.
    transport.upload(release_id, manifest_path)
    expected[MANIFEST] = manifest
    draft = transport.release(release_id)
    check_release_record(request, draft, release_id)
    verify_uploaded_assets(request, draft, expected)
    verify_manifest(request, manifest_path, draft, False)
    transport.verify_source_ci(request)
    transport.check_release_inventory(request, release_id)
    need(transport.current_main() == request["source_commit"], "main moved before publication; draft retained")
    transport.verify_tag(request)
    published = transport.publish(release_id, request)
    check_release_record(request, published, release_id, draft=False)
    verify_uploaded_assets(request, published, expected)
    verify_manifest(request, manifest_path, published, True)
    return {"status": "verified-native-release", "release_id": release_id, "tag": request["tag"], "release_ready": True}


def sign_verified_draft(intent, release_id, release, aggregate, receipts, verified):
    # Independently bind exact draft and assigned installer IDs before asking
    # the future signer. Sign and verify-intent receive the SAME release JSON,
    # release ID, verified combined evidence and full source CI intent.
    check_release_record(intent, release, release_id)
    records = aggregate_records(intent, aggregate)
    need(records == verified, "aggregate receipt bytes changed after independent verification")
    verify_uploaded_assets(intent, release, {r["asset"]["filename"]: r["asset"] for r in records.values()})
    checked_directory(receipts, private=True)
    path = receipts / MANIFEST
    receipt = receipts / "draft-release-api.json"
    need(not os.path.lexists(path) and not os.path.lexists(receipt), "draft manifest output already exists")
    with os.fdopen(os.open(receipt, os.O_WRONLY | os.O_CREAT | os.O_EXCL | os.O_NOFOLLOW, 0o600), "w", encoding="utf-8") as f:
        json.dump(release, f)
    draft_record = file_digest(receipt, MAX_JSON)
    arguments = ["--release-json", str(receipt), "--release-id", str(release_id), "--candidate-root", str(aggregate), *intent_args(intent)]
    result = json_command(manifest_tool("sign-draft", "--output", str(path), *arguments), timeout=300)
    need(result.get("status") == "signed-and-verified-release-manifest", "signer did not verify exact envelope")
    signed = file_digest(path, MAX_MANIFEST)
    checked = json_command(manifest_tool("verify-intent", "--manifest", str(path), *arguments), timeout=120)
    need(checked.get("status") == "verified-release-intent" and file_digest(path, MAX_MANIFEST) == signed and
         aggregate_records(intent, aggregate) == verified and file_digest(receipt, MAX_JSON) == draft_record and
         gate.receipt(receipt) == release,
         "signed release intent or draft ID binding failed")
    return path


def publish_candidates(request, root):
    require_admission(request)
    # Same-workflow native artifacts only. The independent native verifier
    # must authenticate each target, then the exact combined layout before
    # any write transport exists. Both modes are blocked in source preview.
    exact_entries(root, TARGETS)
    verified = {target: verify_target_candidate(request, target, root / target) for target in TARGETS}
    with tempfile.TemporaryDirectory(prefix="tori-release-evidence-") as tmp:
        receipts = Path(tmp)
        aggregate = normalize_candidates(request, root, receipts / "combined", verified)
        verify_aggregate_candidate(request, aggregate, verified)
        assets = [aggregate / verified[target]["asset"]["filename"] for target in TARGETS]
        verified_assets = {r["asset"]["filename"]: r["asset"] for r in verified.values()}
        def signer(intent, release_id, rows, release):
            return sign_verified_draft(intent, release_id, release, aggregate, receipts, verified)
        def verify(intent, path, release, published):
            name = "published-release-api.json" if published else "draft-release-verify-api.json"
            receipt = receipts / name
            need(aggregate_records(intent, aggregate) == verified, "verified aggregate changed before release verification")
            with os.fdopen(os.open(receipt, os.O_WRONLY | os.O_CREAT | os.O_EXCL | os.O_NOFOLLOW, 0o600), "w", encoding="utf-8") as f:
                json.dump(release, f)
            release_record = file_digest(receipt, MAX_JSON)
            manifest_record = file_digest(path, MAX_MANIFEST)
            result = json_command(manifest_tool("verify-release", "--release-json", str(receipt),
                                               "--release-id", str(release["id"]), "--candidate-root", str(aggregate),
                                               "--manifest", str(path), "--mode", "published" if published else "draft-review",
                                               *intent_args(intent)), timeout=120)
            need(result.get("status") == "verified-release-manifest" and aggregate_records(intent, aggregate) == verified and
                 file_digest(receipt, MAX_JSON) == release_record and file_digest(path, MAX_MANIFEST) == manifest_record,
                 "independent signed manifest/release binding failed")
        return promote(request, assets, verified_assets, GitHubTransport(), signer, verify)


def write_outputs(path, obj):
    keys = ("source_commit", "source_tree", "version", "build_version", "tag", "channel", "source_ci_run_id",
            "source_ci_run_attempt", "release_sequence", "build_run_id", "native_gate_ready", "native_admitted")
    with path.open("a", encoding="utf-8") as f:
        for key in keys:
            if key in obj:
                value = obj[key]
                value = str(value).lower() if type(value) is bool else str(value)
                need(not any(c in value for c in "\n\r\x00"), "invalid workflow output")
                f.write(f"{key}={value}\n")


def main(argv=None):
    parser = argparse.ArgumentParser(description=__doc__)
    sub = parser.add_subparsers(dest="command", required=True)
    for cmd in ("intent", "preflight", "readiness", "build", "publish"):
        x = sub.add_parser(cmd)
        x.add_argument("--event", required=True, type=Path)
        if cmd in ("intent", "preflight", "readiness"):
            x.add_argument("--github-output", type=Path)
        if cmd == "preflight":
            for name in ("run", "jobs", "held"):
                x.add_argument("--" + name, required=True, type=Path)
        if cmd == "build":
            x.add_argument("--target", required=True, choices=TARGETS)
            x.add_argument("--output", required=True, type=Path)
        if cmd == "publish":
            x.add_argument("--candidate-root", required=True, type=Path)
    args = parser.parse_args(argv)
    try:
        req = checkout_intent(ROOT, event_intent(gate.receipt(args.event),
                              event_name=os.environ.get("GITHUB_EVENT_NAME"), repository=os.environ.get("GITHUB_REPOSITORY"),
                              repo_id=os.environ.get("GITHUB_REPOSITORY_ID"), build_run_id=os.environ.get("GITHUB_RUN_ID")))
        if args.command == "intent":
            out = {**req, "status": "exact-main-source-intent", "release_ready": False}
        elif args.command == "preflight":
            out = preflight(req, gate.receipt(args.run), gate.receipt(args.jobs), gate.receipt(args.held))
        elif args.command == "readiness":
            out = require_admission(req)
        elif args.command == "build":
            out = build_target(req, args.target, args.output)
        else:
            out = publish_candidates(req, args.candidate_root)
        if getattr(args, "github_output", None):
            write_outputs(args.github_output, out)
        print(json.dumps(out))
        return 0
    except (gate.Blocked, OSError, AttributeError, TypeError, KeyError, ValueError, subprocess.SubprocessError) as exc:
        print(json.dumps({"status": "blocked", "release_ready": False, "reason": str(exc) if isinstance(exc, gate.Blocked) else "invalid or unavailable trusted CD input"}))
        return 2


if __name__ == "__main__":
    sys.exit(main())
