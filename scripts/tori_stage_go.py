#!/usr/bin/env python3
"""Create a private, deliberately incomplete Tori Go backend component stage.

This script compiles approved Git objects; it does not start any backend,
install software, run inherited packaging, download deps, or make releases.
Host support is Linux with a separately approved, local Go distribution archive.
Inputs (source commit, toolchain digest, Git executable and cache) are trusted
caller-provided approvals; this is not a sandbox for malicious compilers or
concurrent hostile filesystem writers.
"""

import argparse
import base64
import hashlib
import json
import os
from pathlib import Path, PurePosixPath
import re
import shutil
import stat
import struct
import subprocess
import sys
import tarfile
import tempfile

MODULE = "github.com/yetone/alma/server-go"
PACKAGE = MODULE + "/cmd/alma-server"
LOCAL_MODULE = "github.com/ncruces/go-sqlite3"
LOCAL_REPLACEMENT = "./third_party/go-sqlite3"
TARGETS = {
    "linux-x64": ("linux", "amd64"),
    "linux-arm64": ("linux", "arm64"),
    "macos-x86_64": ("darwin", "amd64"),
    "macos-arm64": ("darwin", "arm64"),
    "windows-x64": ("windows", "amd64"),
    "windows-arm64": ("windows", "arm64"),
}
MISSING = ["node-runtime", "node-server", "node-workers", "native-dependencies"]
HEX40 = re.compile(r"[0-9a-f]{40}\Z")
HEX64 = re.compile(r"[0-9a-f]{64}\Z")
VERSION = re.compile(r"(0|[1-9][0-9]{0,4})\.(0|[1-9][0-9]{0,4})\.(0|[1-9][0-9]{0,4})(?:-dev)?\Z")
GO_SUM = re.compile(r"h1:[A-Za-z0-9+/]{43}=\Z")


class StageError(Exception):
    pass


def require(ok, detail):
    if not ok:
        raise StageError(detail)


def checked_path(path, kind):
    path = Path(path)
    require(path.is_absolute() and path == Path(os.path.abspath(path)), "absolute canonical path required")
    try:
        real = path.resolve(strict=True)
        st = path.lstat()
    except (OSError, RuntimeError) as exc:
        raise StageError("explicit input path does not exist or is not canonical") from exc
    require(real == path, "symlink or alias input path")
    require((kind == "file" and stat.S_ISREG(st.st_mode)) or
            (kind == "dir" and stat.S_ISDIR(st.st_mode)), "unexpected input file type")
    if kind == "file":
        require(st.st_nlink == 1, "hardlinked input is not supported")
    return path


def new_stage_path(path):
    path = Path(path)
    require(path.is_absolute() and path == Path(os.path.abspath(path)), "absolute stage path required")
    require(path.name not in ("", ".", ".."), "stage must be a new subdirectory")
    parent = checked_path(path.parent, "dir")
    st = parent.stat()
    require(st.st_uid == os.geteuid() and not (st.st_mode & 0o022), "private stage parent must be owner-controlled")
    require(not os.path.lexists(path), "stage path already exists")
    return path


def valid_version(version):
    match = VERSION.fullmatch(version)
    return bool(match and any(int(p) for p in match.groups()) and all(int(p) <= 65535 for p in match.groups()))


def target_settings(target):
    require(target in TARGETS, "unsupported stage target")
    return TARGETS[target]


def sha_file(path):
    with path.open("rb") as f:
        return hashlib.file_digest(f, "sha256").hexdigest()


def safe_rel(name, root):
    require(isinstance(name, str) and len(name) <= 512 and not any(ord(c) < 32 or ord(c) == 127 for c in name)
            and "\\" not in name and ":" not in name, "unsafe relative input")
    p = PurePosixPath(name)
    require(not p.is_absolute() and p.parts and p.parts[0] == root
            and p.as_posix() == name and not any(x in ("", ".", "..") for x in p.parts), "unsafe or unexpected input path")
    return p


def extract_toolchain(archive, expected_sha, out):
    require(HEX64.fullmatch(expected_sha), "expected toolchain SHA256 required")
    archive = checked_path(archive, "file")
    require(archive.stat().st_size <= 192 * 1024 * 1024, "toolchain archive exceeds size bound")
    # Check the same open input before and after extraction. No code from the
    # archive executes before both checks and the regular-file checks complete.
    with archive.open("rb") as f:
        require(hashlib.file_digest(f, "sha256").hexdigest() == expected_sha, "toolchain archive SHA256 mismatch")
        f.seek(0)
        seen = set()
        total = 0
        with tarfile.open(fileobj=f, mode="r:gz") as t:
            for member in t:
                rel = safe_rel(member.name.rstrip("/") if member.isdir() else member.name, "go")
                require(rel not in seen and len(seen) < 30000, "duplicate or too many toolchain entries")
                seen.add(rel)
                dst = out.joinpath(*rel.parts)
                require(member.isdir() or member.isfile(), "toolchain link or special entry")
                if member.isdir():
                    dst.mkdir(parents=True, exist_ok=True, mode=0o700)
                    continue
                total += member.size
                require(0 <= member.size <= 128 * 1024 * 1024 and total <= 512 * 1024 * 1024,
                        "toolchain unpack size limit")
                dst.parent.mkdir(parents=True, exist_ok=True, mode=0o700)
                inp = t.extractfile(member)
                require(inp is not None, "missing toolchain file")
                with inp, dst.open("xb") as fp:
                    shutil.copyfileobj(inp, fp)
                require(dst.stat().st_size == member.size, "short toolchain file")
                dst.chmod(0o700 if member.mode & 0o111 else 0o600)
        f.seek(0)
        require(hashlib.file_digest(f, "sha256").hexdigest() == expected_sha, "toolchain archive changed during extraction")
    binary = checked_path(out / "go/bin/go", "file")
    require(os.access(binary, os.X_OK), "toolchain has no native executable Go binary")
    return binary


def parse_git_tree(raw):
    require(raw.endswith(b"\0"), "invalid Git tree framing")
    rows = []
    seen = set()
    for item in raw[:-1].split(b"\0"):
        try:
            head, name_raw = item.split(b"\t", 1)
            mode, typ, oid = head.decode("ascii").split(" ")
            name = name_raw.decode("utf-8")
        except (ValueError, UnicodeError) as exc:
            raise StageError("invalid Git tree entry") from exc
        require(typ == "blob" and mode in ("100644", "100755") and HEX40.fullmatch(oid), "unsupported Git object type/mode")
        if name != "package.json":
            p = safe_rel(name, "server-go")
            require(len(p.parts) > 1 and re.fullmatch(r"[A-Za-z0-9._/+@-]+", name), "unsupported Git source filename")
            require(not any(x == ".git" for x in p.parts), "nested Git metadata in source")
        require(name.lower() not in seen and len(rows) < 10000, "duplicate or too many source entries")
        seen.add(name.lower())
        rows.append((name, mode, oid))
    require(rows and sum(name == "package.json" for name, _, _ in rows) == 1, "missing root Tori package metadata")
    return rows


def git_env(home):
    return {
        "HOME": str(home), "PATH": "", "LANG": "C", "LC_ALL": "C",
        "GIT_CONFIG_NOSYSTEM": "1", "GIT_CONFIG_GLOBAL": "/dev/null",
        "GIT_TERMINAL_PROMPT": "0", "GIT_NO_REPLACE_OBJECTS": "1",
        "GIT_OPTIONAL_LOCKS": "0", "GIT_NO_LAZY_FETCH": "1", "GIT_ALLOW_PROTOCOL": "",
    }


def call(args, env, cwd=None, timeout=600):
    result = subprocess.run([str(x) for x in args], env=env, cwd=cwd,
                            stdin=subprocess.DEVNULL, stdout=subprocess.PIPE, stderr=subprocess.PIPE,
                            check=False, timeout=timeout)
    if result.returncode:
        # Compiler diagnostics may contain private scratch paths. No raw output
        # or tracebacks make it into a stage manifest.
        raise StageError(f"offline command failed ({Path(args[0]).name}, exit {result.returncode})")
    return result.stdout


def batch_object(child, oid, kind, limit):
    require(HEX40.fullmatch(oid), "invalid Git object ID")
    child.stdin.write((oid + "\n").encode())
    child.stdin.flush()
    header = child.stdout.readline(128).decode("ascii").strip().split()
    require(len(header) == 3 and header[:2] == [oid, kind] and header[2].isdigit(),
            "invalid Git object response")
    size = int(header[2])
    require(size <= limit, "Git object exceeds limit")
    data = child.stdout.read(size)
    require(len(data) == size and child.stdout.read(1) == b"\n"
            and hashlib.sha1(f"{kind} {size}\0".encode() + data).hexdigest() == oid,
            "Git object hash mismatch")
    return data


def raw_tree_entries(raw):
    result = {}
    pos = 0
    while pos < len(raw):
        end = raw.find(b"\0", pos)
        require(end > pos and end + 21 <= len(raw), "invalid raw Git tree")
        mode, name = raw[pos:end].split(b" ", 1)
        require(mode in (b"40000", b"100644", b"100755", b"120000", b"160000")
                and name and b"/" not in name and name not in (b".", b"..")
                and name not in result and len(result) < 10000, "ambiguous raw Git tree")
        result[name] = (mode.decode("ascii"), raw[end + 1:end + 21].hex())
        pos = end + 21
    return result


def bound_source_rows(child, commit, tree):
    # Git's normal object reads can trust loose-object filenames. Rehash the
    # approved commit and every relevant tree to bind extracted blob paths to
    # that commit even if the local object database was corrupted. Unrelated
    # root entries are not materialized or followed.
    body = batch_object(child, commit, "commit", 4 * 1024 * 1024)
    require(body.startswith(("tree " + tree + "\n").encode()), "commit tree binding mismatch")
    root = raw_tree_entries(batch_object(child, tree, "tree", 4 * 1024 * 1024))
    require(b"package.json" in root and b"server-go" in root
            and root[b"server-go"][0] == "40000"
            and root[b"package.json"][0] in ("100644", "100755"), "required Tori source paths missing")
    rows = [("package.json", *root[b"package.json"])]
    pending = [("server-go", root[b"server-go"][1], 1)]
    count = 0
    while pending:
        prefix, oid, depth = pending.pop()
        count += 1
        require(count <= 10000 and depth <= 64, "source tree traversal limit")
        entries = raw_tree_entries(batch_object(child, oid, "tree", 4 * 1024 * 1024))
        for raw_name, (mode, blob) in entries.items():
            name = prefix + "/" + raw_name.decode("utf-8")
            safe_rel(name, "server-go")
            if mode == "40000":
                pending.append((name, blob, depth + 1))
            else:
                require(mode in ("100644", "100755") and len(rows) < 10000, "unsupported source Git mode")
                rows.append((name, mode, blob))
    return sorted(rows)


def snapshot_source(source, commit, git, out, version):
    source = checked_path(source, "dir")
    git = checked_path(git, "file")
    require(HEX40.fullmatch(commit), "full expected source commit required")
    require(valid_version(version), "invalid candidate version")
    gitdir = checked_path(source / ".git", "dir")
    require(not (gitdir / "objects/info/alternates").exists(), "alternate object stores are not supported")
    env = git_env(out)
    cmd = [git, f"--git-dir={gitdir}", "-c", "core.fsmonitor=false"]
    require(call(cmd + ["rev-parse", "--verify", "HEAD^{commit}"], env).decode().strip() == commit, "source HEAD does not match approved commit")
    tree = call(cmd + ["rev-parse", "--verify", f"{commit}^{{tree}}"], env).decode().strip()
    require(HEX40.fullmatch(tree), "invalid source tree")
    rows = parse_git_tree(call(cmd + ["ls-tree", "-r", "-z", "--full-tree", commit, "--", "package.json", "server-go"], env))
    total = 0
    digest = hashlib.sha256()
    # A single batch process avoids one Git invocation for each source object.
    # Only explicit tracked objects are read; no checkout/export attributes,
    # no external commands, no untracked directory traversal.
    with subprocess.Popen([str(x) for x in cmd + ["cat-file", "--batch"]], env=env,
                          stdin=subprocess.PIPE, stdout=subprocess.PIPE, stderr=subprocess.DEVNULL) as child:
        try:
            require(bound_source_rows(child, commit, tree) == sorted(rows), "source path-to-blob binding mismatch")
            for name, mode, oid in rows:
                data = batch_object(child, oid, "blob", 16 * 1024 * 1024)
                total += len(data)
                require(total <= 128 * 1024 * 1024, "source snapshot too large")
                dst = out / name
                dst.parent.mkdir(parents=True, exist_ok=True, mode=0o700)
                with dst.open("xb") as f:
                    f.write(data)
                dst.chmod(0o600)  # no repo-supplied executable is run
                digest.update(f"{mode} {oid} {name}\n".encode())
            child.stdin.close()
            require(child.wait(timeout=10) == 0, "Git batch failed")
        except BaseException:
            child.kill()
            child.wait()
            raise
    package = json.loads((out / "package.json").read_bytes())
    require(package.get("name") == "tori" and package.get("version") == version, "approved Tori package/version mismatch")
    return {"source_commit": commit, "source_tree": tree, "tracked_files": len(rows), "source_inventory_sha256": digest.hexdigest()}


def go_mod_hash(data):
    value = f"{hashlib.sha256(data).hexdigest()}  go.mod\n".encode("ascii")
    return "h1:" + base64.b64encode(hashlib.sha256(value).digest()).decode("ascii")


def parse_json_stream(raw):
    text = raw.decode("utf-8")
    dec = json.JSONDecoder()
    out = []
    index = 0
    while index < len(text):
        while index < len(text) and text[index].isspace():
            index += 1
        if index == len(text):
            break
        value, index = dec.raw_decode(text, index)
        require(isinstance(value, dict) and len(out) < 10000, "invalid or oversized Go package list")
        out.append(value)
    return out


def inspect_cache(cache):
    # Caller must supply a dedicated, trusted module cache, not a general
    # filesystem root. Stat only (no unrelated module content is copied).
    require((cache / "cache/download").is_dir(), "not a Go module cache")
    count = 0
    for parent, dirs, files in os.walk(cache, followlinks=False):
        for name in dirs + files:
            count += 1
            path = Path(parent) / name
            st = path.lstat()
            require(count <= 500000 and (stat.S_ISDIR(st.st_mode) or
                    (stat.S_ISREG(st.st_mode) and st.st_nlink == 1)), "unsupported module cache entry")


def escape_module(value):
    # Go's module cache escapes uppercase ASCII letters with !lowercase.
    require(re.fullmatch(r"[A-Za-z0-9._/+~-]+", value) and not value.startswith("/")
            and all(part not in ("", ".", "..") for part in value.split("/")), "unsupported module path/version")
    return "".join("!" + c.lower() if "A" <= c <= "Z" else c for c in value)


def verified_modules(raw, source, cache, goroot):
    sums_file = source / "go.sum"
    sums = {}
    for row in sums_file.read_text(encoding="utf-8").splitlines():
        fields = row.split()
        require(len(fields) == 3 and GO_SUM.fullmatch(fields[2]), "invalid source go.sum")
        key = tuple(fields[:2])
        require(key not in sums, "ambiguous source go.sum")
        sums[key] = fields[2]
    result = {}
    seen_main = False
    for pkg in parse_json_stream(raw):
        require("Error" not in pkg, "Go package could not resolve")
        path = checked_path(Path(pkg["Dir"]), "dir")
        m = pkg.get("Module")
        if not m:
            require(path.is_relative_to(goroot / "src"), "non-module package outside GOROOT")
            continue
        name = m["Path"]
        if m.get("Main"):
            seen_main = True
            require(name == MODULE and path.is_relative_to(source), "wrong main module or source")
            continue
        v = m.get("Version", "")
        require(isinstance(v, str) and v, "missing module version")
        if m.get("Replace"):
            replacement = m["Replace"]
            root = source / "third_party/go-sqlite3"
            require(name == LOCAL_MODULE and replacement.get("Path") == LOCAL_REPLACEMENT
                    and not replacement.get("Version") and checked_path(Path(m["Dir"]), "dir") == root
                    and path.is_relative_to(root), "unapproved module replacement")
            verified = {"path": name, "version": v, "replacement": LOCAL_REPLACEMENT}
            require(name not in result or result[name] == verified, "ambiguous local module")
            result[name] = verified
            continue
        esc_name, esc_version = escape_module(name), escape_module(v)
        root = cache / f"{esc_name}@{esc_version}"
        require(checked_path(Path(m["Dir"]), "dir") == root and path.is_relative_to(root), "module source outside explicit cache")
        base = cache / "cache/download" / esc_name / "@v" / esc_version
        checked_path(Path(str(base) + ".zip"), "file")  # the archive must be present for go mod verify
        checksum = checked_path(Path(str(base) + ".ziphash"), "file").read_text().strip()
        mod_sum = go_mod_hash(checked_path(Path(str(base) + ".mod"), "file").read_bytes())
        require(checksum == sums.get((name, v)) == m.get("Sum")
                and mod_sum == sums.get((name, v + "/go.mod")) == m.get("GoModSum"), "module checksum does not match committed go.sum")
        verified = {"path": name, "version": v, "sum": checksum, "go_mod_sum": mod_sum}
        require(name not in result or result[name] == verified, "ambiguous selected module")
        result[name] = verified
    require(seen_main and result, "empty selected backend dependency graph")
    return sorted(result.values(), key=lambda m: m["path"])


def check_header(data, goos, goarch):
    if goos == "linux":
        require(len(data) >= 64 and data[:6] == b"\x7fELF\x02\x01"
                and struct.unpack_from("<H", data, 18)[0] == {"amd64":62, "arm64":183}[goarch], "ELF target architecture mismatch")
    elif goos == "darwin":
        require(len(data) >= 32 and data[:4] == b"\xcf\xfa\xed\xfe"
                and struct.unpack_from("<I", data, 4)[0] == {"amd64":0x01000007, "arm64":0x0100000C}[goarch], "Mach-O target architecture mismatch")
    elif goos == "windows":
        require(len(data) >= 64 and data[:2] == b"MZ", "Windows executable header invalid")
        offset = struct.unpack_from("<I", data, 60)[0]
        require(offset <= len(data) - 6 and data[offset:offset+4] == b"PE\0\0"
                and struct.unpack_from("<H", data, offset+4)[0] == {"amd64":0x8664, "arm64":0xAA64}[goarch], "PE target architecture mismatch")
    else:
        raise StageError("unknown executable format")


def parse_buildinfo(text, goos, goarch):
    lines = text.splitlines()
    require(lines and ": " in lines[0], "missing Go build info")
    goversion = lines[0].rsplit(": ", 1)[1]
    require(re.fullmatch(r"go1\.\d+\.\d+", goversion), "unsupported Go compiler version")
    paths, mods, settings = [], [], {}
    for line in lines[1:]:
        parts = line.split("\t")
        if parts[:2] == ["", "path"]:
            paths.append(parts[2])
        elif parts[:2] == ["", "mod"]:
            mods.append(parts[2])
        elif parts[:2] == ["", "build"] and len(parts) == 3 and "=" in parts[2]:
            k, v = parts[2].split("=", 1)
            require(k not in settings, "ambiguous Go build setting")
            settings[k] = v
    require(paths == [PACKAGE] and mods == [MODULE], "wrong Go backend package/module")
    for k, v in {"CGO_ENABLED":"0", "GOOS":goos, "GOARCH":goarch,
                 "-trimpath":"true", "-buildmode":"exe", "-compiler":"gc"}.items():
        require(settings.get(k) == v, "Go build setting mismatch: " + k)
    # -trimpath builds omit -ldflags in buildinfo; the stamp is build input
    # evidence, not independently verified by reading selected executable bytes.
    return {"go_version": goversion, "goos": goos, "goarch": goarch,
            "package": PACKAGE, "module": MODULE, "cgo_enabled": False,
            "trimpath": True, "embedded_version_verified": False}


def make_manifest(target, version, commit, digest, size):
    goos, _ = target_settings(target)
    require(valid_version(version) and HEX40.fullmatch(commit) and HEX64.fullmatch(digest) and 0 < size <= 256 * 1024 * 1024, "invalid component manifest inputs")
    path = "bin/tori-server.exe" if goos == "windows" else "bin/tori-server"
    return {"schema_version":1, "status":"incomplete", "release_ready":False,
            "target":target, "version":version, "source_commit":commit,
            "files":[{"role":"go-backend", "path":path, "sha256":digest, "size":size}],
            "missing":list(MISSING)}


def build_environment(root, goroot, cache, goos, goarch):
    return {"HOME":str(root / "home"), "XDG_CONFIG_HOME":str(root / "home/.config"),
            "PATH":"", "TMPDIR":str(root / "tmp"), "GOMAXPROCS":"2", "GO111MODULE":"on",
            "LANG":"C", "LC_ALL":"C", "GOROOT":str(goroot), "GOCACHE":str(root / "cache"),
            "GOPATH":str(root / "gopath"), "GOMODCACHE":str(cache), "GOENV":"off",
            "GOTOOLCHAIN":"local", "GOWORK":"off", "GOFLAGS":"", "GOPROXY":"off",
            "GOSUMDB":"off", "GOVCS":"*:off", "GIT_ALLOW_PROTOCOL":"",
            "GOOS":goos, "GOARCH":goarch, "CGO_ENABLED":"0"}


def list_flags():
    return ["list", "-p", "2", "-deps", "-mod=readonly", "-json", "./cmd/alma-server"]


def build_flags(version):
    return ["build", "-p", "2", "-mod=readonly", "-buildvcs=false", "-trimpath",
            "-ldflags=-s -w -X main.buildVersion=" + version]


def build_component(args):
    require(sys.platform == "linux" and hasattr(os, "geteuid"), "Linux build host required")
    source = checked_path(args.source, "dir")
    git = checked_path(args.git, "file")
    require(HEX64.fullmatch(args.git_sha256) and sha_file(git) == args.git_sha256, "Git executable checksum mismatch")
    cache = checked_path(args.module_cache, "dir")
    stage = new_stage_path(args.stage)
    require(not stage.is_relative_to(source) and not stage.is_relative_to(cache), "stage must be outside source and module cache")
    require(HEX40.fullmatch(args.source_commit) and valid_version(args.version), "exact source/version required")
    goos, goarch = target_settings(args.target)
    inspect_cache(cache)
    with tempfile.TemporaryDirectory(prefix="tori-go-component-", dir=stage.parent) as tmp:
        root = Path(tmp)
        snapshot = root / "source"
        snapshot.mkdir()
        proof = snapshot_source(source, args.source_commit, git, snapshot, args.version)
        toolroot = root / "toolchain"
        toolroot.mkdir()
        go = extract_toolchain(args.go_archive, args.go_archive_sha256, toolroot)
        goroot = toolroot / "go"
        for sub in ("home", "cache", "gopath", "tmp"):
            (root / sub).mkdir(mode=0o700)
        env = build_environment(root, goroot, cache, goos, goarch)
        work = snapshot / "server-go"
        require((work / "go.mod").is_file() and (work / "go.sum").is_file(), "missing tracked Go module")
        # Disable Go compiler telemetry in the isolated build home before any
        # ordinary toolchain command. This does not mutate the caller's setting.
        call([go, "telemetry", "off"], env, work)
        require(call([go, "env", "GOTELEMETRY"], env, work).strip() == b"off", "Go telemetry disable not confirmed")
        mod_before = sha_file(work / "go.mod")
        sum_before = sha_file(work / "go.sum")
        # The explicit cache must already be populated with approved dependency
        # inputs. Nothing is fetched here, including a different toolchain.
        packages = call([go, *list_flags()], env, work)
        deps = verified_modules(packages, work, cache, goroot)
        require(call([go, "mod", "verify"], env, work).strip() == b"all modules verified", "Go cache verification failed")
        binary = root / ("tori-server.exe" if goos == "windows" else "tori-server")
        flags = build_flags(args.version)
        call([go, *flags, "-o", binary, "./cmd/alma-server"], env, work, timeout=1800)
        require(sha_file(work / "go.mod") == mod_before and sha_file(work / "go.sum") == sum_before, "Go module files changed")
        require(call([go, "mod", "verify"], env, work).strip() == b"all modules verified", "Go cache verification failed after compile")
        require(verified_modules(call([go, *list_flags()], env, work),
                                 work, cache, goroot) == deps, "selected dependency graph changed")
        binary = checked_path(binary, "file")
        with binary.open("rb") as f:
            check_header(f.read(1024 * 1024), goos, goarch)
        buildinfo = parse_buildinfo(call([go, "version", "-m", binary], env, work).decode("utf-8"), goos, goarch)
        digest = sha_file(binary)
        manifest = make_manifest(args.target, args.version, args.source_commit, digest, binary.stat().st_size)
        # Only now create the previously absent stage. No overwrite, no legacy
        # path cleanup, no release-ready marker even if the stage is complete.
        stage = new_stage_path(stage)
        stage.mkdir(mode=0o700)
        (stage / "bin").mkdir(mode=0o700)
        dst = stage / manifest["files"][0]["path"]
        with binary.open("rb") as src, dst.open("xb") as out:
            shutil.copyfileobj(src, out)
        dst.chmod(0o700)
        require(sha_file(dst) == digest and dst.stat().st_size == binary.stat().st_size, "staged Go component changed")
        with (stage / "backend-manifest.json").open("x", encoding="utf-8", newline="\n") as f:
            json.dump(manifest, f, indent=2, sort_keys=True)
            f.write("\n")
        return {"manifest":manifest, **proof, "go_archive_sha256":args.go_archive_sha256,
                "go_executable_sha256":sha_file(go), "git_sha256":args.git_sha256,
                "go_mod_sha256":mod_before, "go_sum_sha256":sum_before,
                "buildinfo":buildinfo, "build_version_input":args.version, "dependencies":deps,
                "build_flags":flags + ["-o", "<private component>", "./cmd/alma-server"],
                "dependency_list_flags":list_flags(), "gomaxprocs":2, "go_telemetry":"off",
                "backend_started":False, "native_runtime_verified":False, "release_ready":False}


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    for name in ("source", "git", "go-archive", "module-cache", "stage"):
        parser.add_argument("--" + name, type=Path, required=True)
    for name in ("source-commit", "git-sha256", "go-archive-sha256", "version", "target"):
        parser.add_argument("--" + name, required=True)
    args = parser.parse_args()
    try:
        evidence = build_component(args)
    except (StageError, OSError, ValueError, KeyError, subprocess.SubprocessError, tarfile.TarError) as exc:
        # Avoid echoing arbitrary paths or local parser output.
        print("Tori Go component stage failed: " + (str(exc) if isinstance(exc, StageError) else type(exc).__name__), file=sys.stderr)
        return 2
    print(json.dumps(evidence, indent=2, sort_keys=True))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
