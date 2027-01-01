#!/usr/bin/env python3
"""Materialize fixed, independently reviewed sqlite-vec source inputs only.

Linux private source staging. No download, package manager, compiler,
SQLite extension load, app execution, signing or release authorization.
"""
from __future__ import annotations

import argparse
import hashlib
import json
import os
from pathlib import Path
import stat
import sys
from dataclasses import dataclass


VEC_VERSION = "v0.1.7-alpha.2"
VEC_COMMIT = "bdc336d1cf2a2222b6227784bd30c6631603279b"
BINDINGS_COMMIT = "944dcafcb2324dc558af00b9336bcd22756a8ea9"
BETTER_COMMIT = "0380025df4ba3547a24c3d340263131c07179cdf"
AUDITED_TORI_TREE = "9b2780c5d3f2399a7c4f32b50d0edefc738263a4"
TARGETS = {"macos-arm64", "windows-x64"}
MAX_INPUT = 1 << 20
MAX_TOTAL = 4 << 20


@dataclass(frozen=True)
class Pin:
    root: str
    source: str
    destination: str | None
    size: int
    sha256: str
    git_blob: str


# Every production input is exact source/notice text. The GitHub wrapper
# npm archive, platform dylib/DLL packages and arbitrary source paths are
# not accepted. The generated binding header is pinned separately from its
# upstream template; never regenerate it using a timestamp or mutable tag.
PINS = (
    Pin("vec", "sqlite-vec.c", "src/sqlite-vec.c", 305219, "b01013b29c27981f4036286e7d1411a5bb8887fd6e1fd704023f96ddee091ab8", "3cc802f069f4a304d9580a40e651d7ec0a6fb32c"),
    Pin("vec", "sqlite-vec.h", "src/sqlite-vec.h", 838, "23a6a4a22ece29e1ac96a84b9ce88ec2e8bd6a0e5e55e531852537e096f338d8", "16c6ad13b81a450f9846ce7f812e6a520f82d515"),
    Pin("vec", "sqlite-vec.h.tmpl", "evidence/sqlite-vec.h.tmpl", 831, "259d7a7f7f4b2ada97def925c4d249856a62f073514dbe4aef838ecb284a2a25", "f49f62f6552b45ac612d236af96979aaba5bac8c"),
    Pin("vec", "Makefile", "evidence/upstream-Makefile.txt", 7744, "4c5297902ea5e28abe9ef82c2e7d95e879087371e588a5f6e5359bbc26ee256c", "43e1d980941bcbd4e2ed72e4e8af94d754e10b98"),
    Pin("vec", "LICENSE-MIT", "licenses/sqlite-vec/LICENSE-MIT", 1068, "6ce72bbe12d975bd5286e5ab0a064c069693300c47bccbc57bec18485f1621ea", "9c106bc48c760f7ed9f5b8255dea7adeef029cbe"),
    Pin("vec", "LICENSE-APACHE", "licenses/sqlite-vec/LICENSE-APACHE", 10931, "a38070a94d4afd9cd710e3ce67bd1de78097cfe1784c1f0109ac95d3c196bfdc", "abbef71fa08fc8040d469ea4e6e99f0ff8edd6cb"),
    Pin("sqlite", "deps/sqlite3/sqlite3.h", "sqlite-headers/sqlite3.h", 661946, "7db44ac3e95c465c30eea8d45d81474c7cda49ab76e8a681e752e535d1560f2e", "f56dd8d86a2ddaa5ea393870815b770e818c1ad7"),
    Pin("sqlite", "deps/sqlite3/sqlite3ext.h", "sqlite-headers/sqlite3ext.h", 38321, "9a91de0d5e5ccc04ec59041275c67972d6f8894f7543a10033e387b69987beb5", "cf775dfbde0fdf634df5e64f9bef34e050e67df1"),
    Pin("sqlite", "LICENSE", "licenses/better-sqlite3/LICENSE", 1078, "09856b52897c91ab67e7456ef43067019f31dfd3b87fda72e655736b1ebdee55", "228f29b4f768cda5e982949bd93c0032d0440c9b"),
    Pin("tori", "package.json", None, 5780, "83dd5a21ea6b8d95f071be83dd5e9b6130a13510a0925449db207a3ac9c09d20", "c3263e55ecd7f13f0b2f0fdfc642dcaa62d869d8"),
    Pin("tori", "pnpm-lock.yaml", None, 497599, "b807ad943760472c8d367ceb24e13e9b565a2a57bc1f117cfaccbdc21d582c68", "762201c369b79f3c4a5cdc1168bd623f4df32b55"),
    Pin("tori", "docs/non-audio-supplement.json", None, 2988, "06b98119c51944c45e9310624e515f83ea7fa1b6ad083e9007b06d36f0a78c0e", "af48af1fbadc3bf8a13a438b6051905e0579f75e"),
    Pin("tori", "docs/non-audio-licenses/SQLITE-VEC-MIT.txt", None, 1068, "6ce72bbe12d975bd5286e5ab0a064c069693300c47bccbc57bec18485f1621ea", "9c106bc48c760f7ed9f5b8255dea7adeef029cbe"),
    Pin("tori", "docs/non-audio-licenses/SQLITE-VEC-APACHE.txt", None, 10931, "a38070a94d4afd9cd710e3ce67bd1de78097cfe1784c1f0109ac95d3c196bfdc", "abbef71fa08fc8040d469ea4e6e99f0ff8edd6cb"),
)

class Refused(ValueError):
    pass


def sha256(b: bytes) -> str:
    return hashlib.sha256(b).hexdigest()


def blob_sha(b: bytes) -> str:
    return hashlib.sha1(b"blob " + str(len(b)).encode("ascii") + b"\0" + b).hexdigest()


def relative(s: str) -> tuple[str, ...]:
    parts = tuple(s.split("/"))
    if not parts or any(not p or p in {".", ".."} or not all(c.isascii() and (c.isalnum() or c in "._-") for c in p) for p in parts):
        raise Refused("unreviewed relative source path")
    return parts


def canonical_absolute(s: str) -> Path:
    if not s.startswith("/") or s.startswith("//") or os.path.normpath(s) != s or s == "/":
        raise Refused("explicit canonical absolute path required")
    return Path(s)


def same(a: os.stat_result, b: os.stat_result) -> bool:
    return (a.st_dev, a.st_ino, a.st_mode, a.st_uid, a.st_gid, a.st_nlink, a.st_size, a.st_mtime_ns, a.st_ctime_ns) == (
        b.st_dev, b.st_ino, b.st_mode, b.st_uid, b.st_gid, b.st_nlink, b.st_size, b.st_mtime_ns, b.st_ctime_ns)


def owner_dir(p: Path, *, private: bool = False) -> os.stat_result:
    if p.resolve(strict=True) != p:
        raise Refused("aliased directory")
    s = p.lstat()
    if not stat.S_ISDIR(s.st_mode) or s.st_uid != os.geteuid() or s.st_mode & 0o022:
        raise Refused("directory not owner-controlled")
    if private and stat.S_IMODE(s.st_mode) != 0o700:
        raise Refused("output parent must be owner-private")
    return s


def overlap(a: Path, b: Path) -> bool:
    return a == b or a in b.parents or b in a.parents


def dir_identity(a: os.stat_result, b: os.stat_result) -> bool:
    return (a.st_dev,a.st_ino,a.st_uid,a.st_gid,a.st_mode)==(b.st_dev,b.st_ino,b.st_uid,b.st_gid,b.st_mode)


def checked_child_dir(parentfd: int, name: str, device: int, *, private: bool, create: bool=False) -> int:
    if create:
        try:
            os.mkdir(name,0o700,dir_fd=parentfd)
        except FileExistsError:
            pass
    before=os.stat(name,dir_fd=parentfd,follow_symlinks=False)
    if (not stat.S_ISDIR(before.st_mode) or before.st_uid!=os.geteuid() or before.st_mode&0o022
            or before.st_dev!=device or private and stat.S_IMODE(before.st_mode)!=0o700):
        raise Refused("unreviewed linked/mounted/non-private directory")
    fd=os.open(name,os.O_RDONLY|os.O_DIRECTORY|os.O_NOFOLLOW|os.O_CLOEXEC,dir_fd=parentfd)
    if not dir_identity(before,os.fstat(fd)):
        os.close(fd)
        raise Refused("directory changed on open")
    return fd


def read_pinned(root: Path, pin: Pin) -> bytes:
    if pin.size <= 0 or pin.size > MAX_INPUT:
        raise Refused("unreviewed source size")
    parts = relative(pin.source)
    root_before = owner_dir(root)
    flags = os.O_RDONLY | os.O_DIRECTORY | os.O_NOFOLLOW | os.O_CLOEXEC
    rootfd = os.open(root, flags)
    pfd=os.dup(rootfd)
    try:
        if not same(root_before, os.fstat(rootfd)):
            raise Refused("source root changed")
        # Traverse only fixed exact relative components on retained directory
        # handles. Never follow a symlink/mount or materialize a path elsewhere.
        for component in parts[:-1]:
            fd=checked_child_dir(pfd,component,root_before.st_dev,private=False)
            os.close(pfd)
            pfd=fd
        parent_before=os.fstat(pfd)
        before = os.stat(parts[-1], dir_fd=pfd, follow_symlinks=False)
        if (not stat.S_ISREG(before.st_mode) or before.st_uid != os.geteuid() or before.st_nlink != 1
                or before.st_mode & 0o022 or before.st_size != pin.size or before.st_dev != root_before.st_dev):
            raise Refused("source must be exact owner-controlled single-link text")
        fd = os.open(parts[-1], os.O_RDONLY | os.O_NOFOLLOW | os.O_NONBLOCK | os.O_CLOEXEC, dir_fd=pfd)
        with os.fdopen(fd, "rb") as f:
            if not same(before, os.fstat(f.fileno())):
                raise Refused("source changed on open")
            raw = f.read(pin.size + 1)
            if not same(before, os.fstat(f.fileno())):
                raise Refused("source changed while reading")
        if (not same(before, os.stat(parts[-1], dir_fd=pfd, follow_symlinks=False))
                or not same(parent_before, os.fstat(pfd))
                or not same(parent_before, owner_dir(root.joinpath(*parts[:-1])))
                or not same(root_before, os.fstat(rootfd))
                or not same(root_before, owner_dir(root))):
            raise Refused("source directory or file changed")
    finally:
        os.close(pfd)
        os.close(rootfd)
    if len(raw) != pin.size or sha256(raw) != pin.sha256 or blob_sha(raw) != pin.git_blob:
        raise Refused("exact source bytes do not match reviewed pins")
    try:
        raw.decode("utf-8", errors="strict")
    except UnicodeError as e:
        raise Refused("not reviewed UTF-8 source text") from e
    if b"\0" in raw:
        raise Refused("not reviewed source text")
    return raw


def check_bound_sources(data: dict[tuple[str, str], bytes]) -> None:
    template = data[("vec", "sqlite-vec.h.tmpl")]
    for macro, value in (
        (b"${VERSION}", b"0.1.7-alpha.2"),
        (b"${DATE}", b"2025-01-10T22:55:07Z+0000"),
        (b"${SOURCE}", VEC_COMMIT.encode("ascii")),
        (b"${VERSION_MAJOR}", b"0"), (b"${VERSION_MINOR}", b"1"), (b"${VERSION_PATCH}", b"7"),
    ):
        if template.count(macro) != 1:
            raise Refused("unexpected header template substitution")
        template = template.replace(macro, value)
    if template != data[("vec", "sqlite-vec.h")]:
        raise Refused("generated binding header does not match exact upstream template")
    for f in ("MIT", "APACHE"):
        if data[("vec", f"LICENSE-{f}")] != data[("tori", f"docs/non-audio-licenses/SQLITE-VEC-{f}.txt")]:
            raise Refused("source license differs from reviewed Tori notice")
    sqlite = data[("sqlite", "deps/sqlite3/sqlite3.h")]
    if b'#define SQLITE_VERSION        "3.50.2"' not in sqlite or b"#define SQLITE_VERSION_NUMBER 3050002" not in sqlite:
        raise Refused("unexpected better-sqlite3 embedded SQLite headers")
    package = json.loads(data[("tori", "package.json")])
    if package.get("dependencies", {}).get("sqlite-vec") != "0.1.7-alpha.2" or package.get("dependencies", {}).get("better-sqlite3") != "^12.2.0":
        raise Refused("audited dependency identity changed")


def compile_plan(target: str) -> dict:
    if target not in TARGETS:
        raise Refused("unsupported reviewed native target")
    ext = "dylib" if target == "macos-arm64" else "dll"
    flags = ["-fPIC", "-shared", "-Wall", "-Wextra", "-Isqlite-headers", "-O3"]
    if target == "macos-arm64":
        flags.extend(["-mcpu=apple-m1", "-DSQLITE_VEC_ENABLE_NEON"])
    return {
        "tool": "independently-pinned-target-native-C-compiler",
        "argv": flags + ["src/sqlite-vec.c", "-o", f"out/vec0.{ext}"],
        "entrypoint": "sqlite3_vec_init",
        "native_output": f"vec0.{ext}",
        "compile_authorized": False,
        "required": [
            "reviewed target SDK/compiler identity and exact architecture/minimum OS flags",
            "no SQLITE_CORE, SQLITE_VEC_STATIC or separate system SQLite linkage",
            "inspect native format, export, dynamic dependencies, platform signature and exact artifact digest",
            "target Node ABI 137/better-sqlite3 12.2.0 SQLite3.50.2 and explicit extension entrypoint interop proof",
            "exact source/profile provenance and independent full runtime/redistribution review",
        ],
    }


def write_exclusive(rootfd: int, root: Path, rel: str, raw: bytes) -> None:
    parts = relative(rel)
    root_info=os.fstat(rootfd)
    if not dir_identity(root_info,owner_dir(root,private=True)):
        raise Refused("private output root changed")
    pfd=os.dup(rootfd)
    try:
        for component in parts[:-1]:
            fd=checked_child_dir(pfd,component,root_info.st_dev,private=True,create=True)
            os.close(pfd)
            pfd=fd
        parent_info=os.fstat(pfd)
        fd = os.open(parts[-1], os.O_WRONLY | os.O_CREAT | os.O_EXCL | os.O_NOFOLLOW | os.O_CLOEXEC, 0o400, dir_fd=pfd)
        with os.fdopen(fd, "wb") as f:
            f.write(raw)
            f.flush()
            os.fsync(f.fileno())
            written = os.fstat(f.fileno())
        current = os.stat(parts[-1], dir_fd=pfd, follow_symlinks=False)
        if (not same(written, current) or not stat.S_ISREG(current.st_mode) or current.st_nlink != 1
                or stat.S_IMODE(current.st_mode) != 0o400 or current.st_size != len(raw)
                or current.st_uid != os.geteuid() or current.st_dev != root_info.st_dev):
            raise Refused("private source copy metadata readback failed")
        fd = os.open(parts[-1], os.O_RDONLY | os.O_NOFOLLOW | os.O_NONBLOCK | os.O_CLOEXEC, dir_fd=pfd)
        with os.fdopen(fd, "rb") as f:
            if not same(current, os.fstat(f.fileno())) or f.read(len(raw)+1) != raw or not same(current, os.fstat(f.fileno())):
                raise Refused("private source copy bytes readback failed")
        if (not dir_identity(parent_info,owner_dir(root.joinpath(*parts[:-1]),private=True))
                or not dir_identity(root_info,owner_dir(root,private=True))
                or not same(current, os.stat(parts[-1], dir_fd=pfd, follow_symlinks=False))):
            raise Refused("output identity changed")
    finally:
        os.close(pfd)


def stage(roots: dict[str, Path], output: Path, target: str, *, pins: tuple[Pin, ...] = PINS, validator=check_bound_sources) -> dict:
    """Fixed CLI invokes default source pins. Dependency injection is for synthetic tests only."""
    if not sys.platform.startswith("linux") or set(roots) != {"vec", "sqlite", "tori"}:
        raise Refused("only independent private Linux source staging is supported")
    plan = compile_plan(target)
    if canonical_absolute(str(output)) != output:
        raise Refused("invalid explicit output")
    parent_before = owner_dir(output.parent, private=True)
    if os.path.lexists(output):
        raise Refused("output already exists")
    for root in roots.values():
        if canonical_absolute(str(root)) != root:
            raise Refused("invalid explicit input root")
        owner_dir(root)
        if overlap(root, output):
            raise Refused("source and output overlap")
    root_list = list(roots.values())
    if any(overlap(a, b) for i, a in enumerate(root_list) for b in root_list[i+1:]):
        raise Refused("source roots must be disjoint")
    total = 0
    data = {}
    names: dict[str, tuple[str, bool]] = {}
    rows = []
    for pin in pins:
        ident = (pin.root, pin.source)
        if pin.root not in roots or ident in data:
            raise Refused("unreviewed or duplicate source rule")
        raw = read_pinned(roots[pin.root], pin)
        total += len(raw)
        if total > MAX_TOTAL:
            raise Refused("source inventory exceeds bound")
        data[ident] = raw
        if pin.destination is not None:
            parts = relative(pin.destination)
            for index in range(1, len(parts)+1):
                name = "/".join(parts[:index])
                folded = name.lower()
                leaf = index == len(parts)
                if folded == "source-manifest.json" or (folded in names and (names[folded][0] != name or names[folded][1] or leaf)):
                    raise Refused("duplicate/aliased destination")
                names[folded] = (name, leaf)
        rows.append({"root": pin.root, "source": pin.source, "path": pin.destination,
                     "bytes": len(raw), "sha256": sha256(raw), "git_blob": blob_sha(raw)})
    validator(data)
    production = pins is PINS and validator is check_bound_sources
    # Nothing written before every source, license, path, layout and identity check.
    if not same(parent_before, owner_dir(output.parent, private=True)):
        raise Refused("private output parent changed")
    flags=os.O_RDONLY|os.O_DIRECTORY|os.O_NOFOLLOW|os.O_CLOEXEC
    parentfd=os.open(output.parent,flags)
    try:
        if not same(parent_before,os.fstat(parentfd)):
            raise Refused("output parent changed on open")
        # Exclusive fresh root creation on retained parent handle; no delete.
        os.mkdir(output.name,0o700,dir_fd=parentfd)
        rootfd=checked_child_dir(parentfd,output.name,parent_before.st_dev,private=True)
        try:
            if not dir_identity(os.fstat(rootfd),owner_dir(output,private=True)):
                raise Refused("output root changed on open")
            for pin in pins:
                if pin.destination is not None:
                    write_exclusive(rootfd,output,pin.destination,data[(pin.root,pin.source)])
            manifest = {
                "schema_version": 1,
                "status": "verified-source-inputs-native-build-blocked" if production else "synthetic-fixture-only",
                "target": target,
                "version": VEC_VERSION,
                "upstream_commit": VEC_COMMIT,
                "bindings_commit": BINDINGS_COMMIT,
                "better_sqlite3_commit": BETTER_COMMIT,
                "audited_tori_tree": AUDITED_TORI_TREE,
                "source_verified": production,
                "native_compiled": False,
                "native_runtime_verified": False,
                "release_ready": False,
                "node_module_abi": 137,
                "sqlite_extension_host_version": "3.50.2",
                "inputs": rows,
                "planned_compile": plan,
            }
            write_exclusive(rootfd,output,"source-manifest.json",(json.dumps(manifest,sort_keys=True,indent=2)+"\n").encode("utf-8"))
            if not dir_identity(os.fstat(parentfd),owner_dir(output.parent,private=True)) or not dir_identity(os.fstat(rootfd),owner_dir(output,private=True)):
                raise Refused("output parent/root changed after receipt")
            return manifest
        finally:
            os.close(rootfd)
    finally:
        os.close(parentfd)


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--target", choices=sorted(TARGETS), required=True)
    parser.add_argument("--vec-root", required=True, help="preverified exact text source/notice directory")
    parser.add_argument("--sqlite-root", required=True, help="preverified exact better-sqlite3 source directory")
    parser.add_argument("--tori-root", required=True, help="exact audited Tori package/lock and notices")
    parser.add_argument("--output", required=True, help="new disjoint directory in private existing parent")
    try:
        a = parser.parse_args()
        roots = {k: canonical_absolute(v) for k, v in (("vec", a.vec_root), ("sqlite", a.sqlite_root), ("tori", a.tori_root))}
        stage(roots, canonical_absolute(a.output), a.target)
        return 0
    except (Refused, OSError, ValueError) as e:
        print("Tori vector source staging refused; any private partial output is quarantined:", type(e).__name__, file=sys.stderr)
        return 2


if __name__ == "__main__":
    raise SystemExit(main())
