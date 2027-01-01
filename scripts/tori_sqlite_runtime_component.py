"""Inert Linux x64 SQLite-only component from externally reviewed receipts.

No package manager, extraction-to-disk of archive trees, compiler, subprocess,
dynamic loader, network, environment discovery or application execution.
Caller must supply independently reviewed SHA256s of receipts and lockfile.
The stage preserves package license files and an exact SQLite source notice.
This checks static ELF metadata, not ABI usability, provenance authentication,
dependency closure, runtime behavior or distribution compatibility.
Stable owner-controlled Linux filesystem inputs only (not a hostile mount/race).
"""
import argparse
import base64
import gzip
import hashlib
import io
import json
import os
from pathlib import Path, PurePosixPath
import re
import stat
import struct
import sys
import tarfile
import zlib

from tori_stage_v2 import (StageError, canonical_path, duplicate_safe, inventory,
                           matching, new_root, open_input, read_json, require,
                           snapshot, stage_path)

HEX40 = re.compile(r"[0-9a-f]{40}\Z")
HEX64 = re.compile(r"[0-9a-f]{64}\Z")
SRI = re.compile(r"sha512-[A-Za-z0-9+/]{86}==\Z")
SAFE_REL = re.compile(r"[A-Za-z0-9_.-]+(?:/[A-Za-z0-9_.-]+)*\Z")
MAX_ARCHIVE = 8 * 1024 * 1024
MAX_TAR = 16 * 1024 * 1024
MAX_MEMBER = 12 * 1024 * 1024
MAX_ADDON = 16 * 1024 * 1024
PACKAGES = {
    "better-sqlite3@12.2.0": ("better-sqlite3", "better-sqlite3-12.2.0.tgz", "LICENSE"),
    "bindings@1.5.0": ("bindings", "bindings-1.5.0.tgz", "LICENSE.md"),
    "file-uri-to-path@1.0.0": ("file-uri-to-path", "file-uri-to-path-1.0.0.tgz", "LICENSE"),
}
SELECTED = {
    "better-sqlite3": {"LICENSE", "package.json", "lib/database.js", "lib/index.js",
        "lib/methods/aggregate.js", "lib/methods/backup.js", "lib/methods/function.js",
        "lib/methods/inspect.js", "lib/methods/pragma.js", "lib/methods/serialize.js",
        "lib/methods/table.js", "lib/methods/transaction.js", "lib/methods/wrappers.js",
        "lib/sqlite-error.js", "lib/util.js"},
    "bindings": {"LICENSE.md", "bindings.js", "package.json"},
    "file-uri-to-path": {"LICENSE", "index.js", "package.json"},
}
ADDON_DEST = "node_modules/better-sqlite3/build/Release/better_sqlite3.node"
NOTICE_DEST = "notices/sqlite-public-domain.txt"
MANIFEST = "sqlite-component-manifest.json"
ABI = 137
NEEDED = {"libstdc++.so.6", "libm.so.6", "libgcc_s.so.1", "libc.so.6"}
MISSING = ["tori-full-dependency-closure", "native-addon-load-test", "glibc-and-libstdcxx-portability",
           "same-instance-go-node-runtime", "native-install-signing", "redistribution-review",
           "release-approval"]


def sha(data):
    return hashlib.sha256(data).hexdigest()


def git_blob(data):
    return hashlib.sha1(f"blob {len(data)}\0".encode() + data).hexdigest()


def digest512(data):
    return "sha512-" + base64.b64encode(hashlib.sha512(data).digest()).decode("ascii")


def bounded_bytes(path, limit, expected=None):
    with open_input(path) as f:
        before = snapshot(f)
        require(0 < before[2] <= limit, "input size outside bound")
        data = f.read(limit + 1)
        require(len(data) == before[2] and snapshot(f) == before, "input changed during read")
    if expected is not None:
        matching(expected, HEX64, "expected independent SHA256 required")
        require(sha(data) == expected, "input SHA256 mismatch")
    return data


def parse_json(data):
    try:
        return json.loads(data.decode("utf-8"), object_pairs_hook=duplicate_safe,
                          parse_constant=lambda _: (_ for _ in ()).throw(StageError("invalid JSON constant")))
    except (UnicodeError, ValueError, RecursionError) as exc:
        raise StageError("invalid JSON input") from exc


def valid_path(value):
    return (isinstance(value, str) and len(value) <= 240 and SAFE_REL.fullmatch(value)
            and all(x not in (".", "..") for x in value.split("/"))
            and PurePosixPath(value).as_posix() == value)


def archive_members(raw, records):
    """Read bounded bytes with exact inventory; never extract/archive-walk disk."""
    require(isinstance(raw, bytes) and 0 < len(raw) <= MAX_ARCHIVE, "archive size outside bound")
    require(isinstance(records, list) and 0 < len(records) <= 64, "archive inventory outside bound")
    expected, folded = {}, set()
    for r in records:
        require(isinstance(r, dict) and set(r) == {"name", "size", "sha256", "blob"},
                "invalid archive member receipt")
        name = r["name"]
        require(valid_path(name) and name.casefold() not in folded, "unsafe/duplicate member path")
        folded.add(name.casefold())
        require(type(r["size"]) is int and 0 <= r["size"] <= MAX_MEMBER, "invalid member size")
        matching(r["sha256"], HEX64, "invalid member SHA256")
        matching(r["blob"], HEX40, "invalid member Git blob SHA1")
        expected[name] = r
    require(sum(r["size"] for r in records) <= MAX_TAR, "archive inventory too large")
    try:
        with gzip.GzipFile(fileobj=io.BytesIO(raw)) as zipped:
            uncompressed = zipped.read(MAX_TAR + 1)
        require(0 < len(uncompressed) <= MAX_TAR, "decompressed archive exceeds bound")
        contents = {}
        with tarfile.open(fileobj=io.BytesIO(uncompressed), mode="r:") as t:
            for m in t:
                require(m.name.startswith("package/"), "archive path lacks package prefix")
                name = m.name.removeprefix("package/")
                require(valid_path(name) and name in expected and name not in contents,
                        "unsafe, duplicate or unexpected archive file")
                r = expected[name]
                expected_mode = 0o755 if name in ("deps/sqlite3.gyp", "deps/download.sh") else 0o644
                require(m.type == tarfile.REGTYPE and not m.linkname and not m.issparse()
                        and not m.pax_headers and m.mode == expected_mode and m.size == r["size"],
                        "unexpected archive file type, permissions or size")
                stream = t.extractfile(m)
                require(stream is not None, "archive regular member unavailable")
                with stream:
                    data = stream.read(m.size + 1)
                require(len(data) == r["size"] and sha(data) == r["sha256"]
                        and git_blob(data) == r["blob"], "archive member/source hash mismatch")
                contents[name] = data
        require(set(contents) == set(expected), "archive inventory incomplete")
        return contents
    except (OSError, EOFError, tarfile.TarError, zlib.error) as exc:
        raise StageError("invalid bounded tar stream") from exc


def lock_entries(data):
    """Narrow parser for the exact lockfile v9 blocks, not a generic YAML parser."""
    try:
        t = data.decode("utf-8")
    except UnicodeError as exc:
        raise StageError("lockfile UTF-8 required") from exc
    require(t.startswith("lockfileVersion: '9.0'\n") and t.count("\npackages:\n") == 1
            and t.count("\nsnapshots:\n") == 1 and "\r" not in t, "unexpected lockfile structure")
    pkg, snapshots = t.split("\npackages:\n", 1)[1].split("\nsnapshots:\n", 1)
    result = {}
    def block(section, name):
        matches = list(re.finditer(r"^  " + re.escape(name) + r":([^\n]*)\n", section, re.M))
        require(len(matches) == 1, "missing or duplicate exact locked package")
        m = matches[0]
        body = section[m.end():]
        end = re.search(r"^  \S", body, re.M)
        return m.group(1), (body[:end.start()] if end else body).strip("\n")
    for name in PACKAGES:
        header, body = block(pkg, name)
        require(header == "", "unexpected package lock entry")
        sri = re.findall(r"^    resolution: \{integrity: (sha512-[A-Za-z0-9+/]{86}==)\}$", body, re.M)
        require(len(sri) == 1, "missing/ambiguous package lock integrity")
        result[name] = sri[0]
    expected = {
        "better-sqlite3@12.2.0": ("", "    dependencies:\n      bindings: 1.5.0\n      prebuild-install: 7.1.3"),
        "bindings@1.5.0": ("", "    dependencies:\n      file-uri-to-path: 1.0.0"),
        "file-uri-to-path@1.0.0": (" {}", ""),
    }
    for name, value in expected.items():
        require(block(snapshots, name) == value, "unexpected locked SQLite dependency graph")
    return result


def inspect_elf(data):
    """Parse bounded ELF64 section metadata; never load or execute the addon."""
    require(isinstance(data, bytes) and 64 <= len(data) <= MAX_ADDON, "ELF size outside bound")
    try:
        (ident, typ, machine, version, entry, phoff, shoff, flags, ehsize, phsize,
         phnum, shsize, shnum, shstridx) = struct.unpack_from("<16sHHIQQQIHHHHHH", data)
        require(ident[:7] == b"\x7fELF\x02\x01\x01" and typ == 3 and machine == 62
                and version == 1 and ehsize == 64 and entry == 0 and shsize == 64
                and 1 < shnum <= 256 and 0 < shstridx < shnum
                and shoff >= 64 and shoff + shsize * shnum <= len(data), "not selected ELF64 x64 shared object")
        if phnum:
            require(phsize == 56 and phnum <= 128 and phoff >= 64 and phoff + phsize*phnum <= len(data),
                    "invalid ELF program table")
            require(all(struct.unpack_from("<I", data, phoff+i*phsize)[0] != 3 for i in range(phnum)),
                    "unexpected ELF program interpreter")
        secs = [struct.unpack_from("<IIQQQQIIQQ", data, shoff+i*64) for i in range(shnum)]
        def section(i):
            require(0 < i < shnum, "invalid ELF section index")
            s = secs[i]
            require(s[1] != 8 and s[4] <= len(data) and s[5] <= len(data)-s[4],
                    "invalid ELF section bounds")
            return s, data[s[4]:s[4]+s[5]]
        def string(table, off):
            require(0 <= off < len(table), "invalid ELF string offset")
            end = table.find(b"\0", off, min(len(table), off+512))
            require(end >= off, "ELF string lacks bounded terminator")
            return table[off:end].decode("ascii")
        shhead, names = section(shstridx)
        require(shhead[1] == 3, "invalid ELF section name table")
        byname = {}
        for i, s in enumerate(secs[1:], 1):
            name = string(names, s[0])
            require(name not in byname, "duplicate ELF section name")
            byname[name] = i
        def named(name, stype):
            require(name in byname, "missing required ELF section " + name)
            s, contents = section(byname[name])
            require(s[1] == stype, "wrong ELF section type")
            linked, strings = section(s[6])
            require(linked[1] == 3, "invalid linked ELF string table")
            return s, contents, strings
        sym, symbols, strs = named(".dynsym", 11)
        require(sym[9] == 24 and len(symbols) % 24 == 0 and len(symbols)//24 <= 100000,
                "invalid ELF dynamic symbol table")
        regs = []
        for off in range(0, len(symbols), 24):
            idx, info, other, shndx, val, sz = struct.unpack_from("<IBBHQQ", symbols, off)
            name = string(strs, idx)
            if name.startswith("node_register_module_v"):
                require(info == 0x12 and 0 < shndx < shnum and val and sz
                        and other & 3 == 0, "invalid dynamic registration symbol")
                sym_section, _ = section(shndx)
                require(sym_section[1] == 1 and sym_section[2] & 0x4
                        and sym_section[3] <= val < sym_section[3] + sym_section[5]
                        and sz <= sym_section[3] + sym_section[5] - val,
                        "registration symbol not defined in executable section")
                regs.append(name)
        require(regs == ["node_register_module_v137"], "wrong native Node ABI registration")
        dy, dyn, strings = named(".dynamic", 6)
        require(dy[9] == 16 and len(dyn) % 16 == 0 and len(dyn)//16 <= 4096,
                "invalid ELF dynamic metadata")
        libs = []
        terminated = False
        for off in range(0, len(dyn), 16):
            tag, val = struct.unpack_from("<qQ", dyn, off)
            if tag == 0:
                terminated = True
                break
            require(tag not in (15, 29), "ELF contains RPATH/RUNPATH")
            if tag == 1:
                lib = string(strings, val)
                require(lib in NEEDED and lib not in libs, "unapproved ELF needed library")
                libs.append(lib)
        require(terminated and libs, "missing ELF dynamic terminator or dependencies")
        ver, contents, vs = named(".gnu.version_r", 0x6ffffffe)
        require(0 < ver[7] <= 64, "invalid version need count")
        versions, off, visited = set(), 0, set()
        for n in range(ver[7]):
            require(off not in visited and off + 16 <= len(contents), "invalid ELF version need offset")
            visited.add(off)
            vn, cnt, file, aux, nxt = struct.unpack_from("<HHIII", contents, off)
            require(vn == 1 and 0 < cnt <= 128 and string(vs, file) in libs and aux >= 16,
                    "invalid ELF version need record")
            at = off + aux
            for a in range(cnt):
                require(at + 16 <= len(contents), "invalid ELF auxiliary version record")
                _, _, _, name, anext = struct.unpack_from("<IHHII", contents, at)
                value = string(vs, name)
                require(re.fullmatch(r"(?:GLIBC|GLIBCXX|CXXABI|GCC)_[0-9]+(?:\.[0-9]+)*", value),
                        "unexpected ELF dependency version")
                versions.add(value)
                require((anext >= 16) if a+1 < cnt else anext == 0, "invalid auxiliary chaining")
                at += anext
            require((nxt >= 16) if n+1 < ver[7] else nxt == 0, "invalid version need chaining")
            off += nxt
        return {"registration_symbol": regs[0], "needed": libs,
                "version_requirements": sorted(versions)}
    except (struct.error, UnicodeError) as exc:
        raise StageError("malformed bounded ELF metadata") from exc


def package_records(proof, sqlite):
    require(isinstance(proof, dict), "invalid source receipt")
    rows = proof.get("files")
    require(isinstance(rows, list), "source receipt file rows missing")
    result = []
    for r in rows:
        require(isinstance(r, dict), "invalid source receipt row")
        if sqlite:
            require(set(r) == {"bytes", "name", "sha256", "source_blob_match", "source_git_blob_sha1"}
                    and r["source_blob_match"] is True, "unverified SQLite source archive member")
            result.append({"name": r["name"], "size": r["bytes"], "sha256": r["sha256"],
                           "blob": r["source_git_blob_sha1"]})
        else:
            require(set(r) == {"name", "sha256", "size", "source_blob_sha1", "source_path"}
                    and (r["source_path"] == r["name"] or
                         (proof.get("package") == "file-uri-to-path@1.0.0"
                          and r["name"] == ".npmignore" and r["source_path"] == ".gitignore")),
                    "unverified JS source archive member")
            result.append({"name": r["name"], "size": r["size"], "sha256": r["sha256"],
                           "blob": r["source_blob_sha1"]})
    return result


def checked_packages(sqlite, js, archive_root, locked):
    require(isinstance(sqlite, dict) and sqlite.get("schema_version") == 1
            and sqlite.get("package") == "better-sqlite3@12.2.0"
            and sqlite.get("license") == "MIT plus embedded public-domain SQLite"
            and sqlite.get("sqlite_copyright_source") == "https://sqlite.org/copyright.html"
            and all(sqlite.get(k) is False for k in ("extracted", "lifecycle_executed", "native_compiled",
                                                   "runtime_verified", "release_ready")),
            "SQLite source receipt is not independently reviewed source-only evidence")
    require(isinstance(js, dict) and js.get("schema_version") == 1
            and js.get("runtime_verified") is False and js.get("release_ready") is False
            and isinstance(js.get("packages"), list) and len(js["packages"]) == 2,
            "invalid JS source-only receipt")
    proofs = [sqlite, *js["packages"]]
    require(all(isinstance(p, dict) and isinstance(p.get("package"), str) for p in proofs)
            and {p["package"] for p in proofs} == set(PACKAGES), "unexpected package receipt set")
    payload, packages, sqlite_members = {}, [], None
    for p in proofs:
        pkg = p["package"]
        name, archive_name, license_path = PACKAGES[pkg]
        is_sqlite = pkg == "better-sqlite3@12.2.0"
        if not is_sqlite:
            require(p.get("license") == "MIT" and p.get("executed") is False
                    and p.get("installed") is False, "JS dependency receipt not source-only MIT")
        matching(p.get("source_commit"), HEX40, "missing exact source commit")
        matching(p.get("sha256"), HEX64, "missing reviewed source archive SHA256")
        require(p.get("integrity") == locked[pkg], "source receipt differs from pinned lock integrity")
        require(isinstance(p.get("archive"), str) and Path(p["archive"]).name == archive_name,
                "wrong reviewed archive identity")
        raw = bounded_bytes(archive_root / archive_name, MAX_ARCHIVE, p["sha256"])
        require(digest512(raw) == locked[pkg] and len(raw) == p.get("archive_bytes" if is_sqlite else "size"),
                "archive differs from lock SHA512 or reviewed size")
        rows = package_records(p, is_sqlite)
        require(len(rows) == p.get("source_blob_match_count" if is_sqlite else "source_file_match_count"),
                "source file match count differs from reviewed evidence")
        if is_sqlite:
            require(len(rows) == p.get("file_count") and p.get("directory_entries") == [],
                    "invalid SQLite receipt inventory")
        members = archive_members(raw, rows)
        require(sum(len(b) for b in members.values()) == p.get("unpacked_bytes" if is_sqlite else "unpacked_size"),
                "source receipt aggregate size mismatch")
        require(SELECTED[name] <= set(members), "missing selected SQLite runtime files")
        package = parse_json(members["package.json"])
        package_name, version = pkg.rsplit("@", 1)
        require(isinstance(package, dict) and package.get("name") == package_name
                and package.get("version") == version and package.get("license") == "MIT",
                "archive package identity/license mismatch")
        expected_main = {"better-sqlite3": "lib/index.js", "bindings": "./bindings.js", "file-uri-to-path": "index.js"}
        expected_deps = {"better-sqlite3": {"bindings": "^1.5.0", "prebuild-install": "^7.1.1"},
                         "bindings": {"file-uri-to-path": "1.0.0"}, "file-uri-to-path": {}}
        require(package.get("main") == expected_main[name]
                and package.get("dependencies", {}) == expected_deps[name], "unexpected package runtime metadata")
        if is_sqlite:
            require(sha(members[license_path]) == p["license_hash"], "SQLite MIT license hash mismatch")
            sqlite_members = members
        for rel in SELECTED[name]:
            payload[f"node_modules/{name}/{rel}"] = members[rel]
        packages.append({"package": pkg, "source_commit": p["source_commit"],
                         "archive_sha256": p["sha256"], "lock_integrity": locked[pkg],
                         "license_sha256": sha(members[license_path])})
    # Preserve the exact public-domain dedication at start of sqlite3.h.
    header = sqlite_members["deps/sqlite3/sqlite3.h"]
    require(re.search(rb'^#define SQLITE_VERSION +"3\.50\.2"$', header, re.M),
            "unexpected verified SQLite source version")
    end = header.find(b"\n*************************************************************************", 0, 1024)
    require(header.startswith(b"/*\n") and end > 0
            and b"The author disclaims copyright to this source code." in header[:end],
            "SQLite public-domain notice missing")
    payload[NOTICE_DEST] = (b"SQLite 3.50.2: original public-domain notice from verified sqlite3.h.\n"
                           b"Source copyright information: https://sqlite.org/copyright.html\n\n"
                           + header[:end] + b"\n*/\n")
    return payload, sorted(packages,key=lambda r:r["package"])


def checked_addon(proof, sqlite, addon):
    require(isinstance(proof, dict) and proof.get("schema_version") == 1
            and proof.get("package") == "better-sqlite3@12.2.0"
            and type(proof.get("node_module_abi")) is int and proof["node_module_abi"] == ABI
            and proof.get("registration_symbol") == "node_register_module_v137"
            and proof.get("source_archive_sha256") == sqlite["sha256"]
            and proof.get("native_elf_machine") == "EM_X86_64"
            and proof.get("native_elf_type") == "ET_DYN"
            and all(proof.get(k) is False for k in ("addon_loaded", "runtime_executed",
                         "lifecycle_executed", "distribution_compatible", "release_ready")),
            "native addon receipt does not bind selected SQLite compile-only source/ABI")
    matching(proof.get("native_sha256"), HEX64, "missing reviewed addon SHA256")
    matching(proof.get("node_headers_archive_sha256"), HEX64, "missing Node header source hash")
    data = bounded_bytes(addon, MAX_ADDON, proof["native_sha256"])
    require(len(data) == proof.get("native_size"), "addon size mismatch")
    details = inspect_elf(data)
    require(details["registration_symbol"] == proof["registration_symbol"]
            and details["needed"] == proof.get("needed")
            and set(details["needed"]) == NEEDED
            and sorted(x for x in details["version_requirements"] if not x.startswith("GCC_"))
                == sorted(proof.get("elf_version_requirements", []))
            and [x for x in details["version_requirements"] if x.startswith("GCC_")] == ["GCC_3.0"],
            "actual static ELF metadata differs from reviewed native receipt")
    for prefix, expected in (("GLIBC_", "2.38"), ("GLIBCXX_", "3.4.31")):
        v = [x.removeprefix(prefix) for x in details["version_requirements"] if x.startswith(prefix)]
        require(v and max(v,key=lambda x:tuple(map(int,x.split(".")))) == expected,
                "unexpected dependency portability ceiling")
    details.update({"node_abi": ABI, "target": "linux-x64", "native_sha256": proof["native_sha256"],
                    "node_headers_archive_sha256": proof["node_headers_archive_sha256"],
                    "max_glibc": "2.38", "max_glibcxx": "3.4.31"})
    return data, details


def plan(*, commit, lock, lock_sha, archives_root, sqlite_proof, sqlite_proof_sha,
         js_proof, js_proof_sha, addon, addon_proof, addon_proof_sha):
    matching(commit, HEX40, "declared exact source commit required")
    require(commit != "0"*40, "invalid declared source commit")
    for d in (lock_sha, sqlite_proof_sha, js_proof_sha, addon_proof_sha):
        matching(d, HEX64, "independently reviewed input SHA256 required")
    locked = lock_entries(bounded_bytes(lock, 2*1024*1024, lock_sha))
    root = canonical_path(archives_root, "dir")
    sqlite = read_json(sqlite_proof, sqlite_proof_sha)
    js = read_json(js_proof, js_proof_sha)
    native = read_json(addon_proof, addon_proof_sha)
    payload, packages = checked_packages(sqlite, js, root, locked)
    payload[ADDON_DEST], details = checked_addon(native, sqlite, addon)
    require(len(payload) == 23, "unexpected selected runtime and notice inventory")
    files = [{"path": p, "sha256": sha(b), "size": len(b), "mode": "0600",
              "role": "native-addon" if p == ADDON_DEST else "sqlite-notice" if p == NOTICE_DEST
              else "package-license" if Path(p).name in ("LICENSE", "LICENSE.md") else "package-source"}
             for p,b in sorted(payload.items())]
    manifest = {"schema_version": 1, "status": "incomplete", "target": "linux-x64",
                "declared_source_commit": commit, "lock_sha256": lock_sha, "packages": packages,
                "receipt_sha256": {"sqlite_source":sqlite_proof_sha, "js_source":js_proof_sha,
                                   "native_compile":addon_proof_sha},
                "files":files, "native_elf":details,
                "missing":MISSING, "omitted_install_only_dependency":"prebuild-install@7.1.3",
                "package_manager_executed":False, "lifecycle_executed":False, "addon_loaded":False,
                "runtime_verified":False, "closure_complete":False, "distribution_compatible":False,
                "release_ready":False}
    return manifest, payload


def disjoint(value, inputs, existing):
    path = stage_path(value, existing=existing)
    repo = Path(__file__).resolve().parents[1]
    require(not path.is_relative_to(repo) and not repo.is_relative_to(path), "stage must be outside source checkout")
    for key, kind in (("lock","file"), ("archives_root","dir"), ("sqlite_proof","file"),
                      ("js_proof","file"), ("addon","file"), ("addon_proof","file")):
        other = canonical_path(inputs[key], kind)
        require(not path.is_relative_to(other) and not other.is_relative_to(path),
                "stage overlaps explicit input " + key)
    return path


def write_exclusive(root, rel, data):
    p = root / rel
    for d in reversed(p.relative_to(root).parents):
        if d != Path("."):
            q = root / d
            q.mkdir(mode=0o700, exist_ok=True)
            require(stat.S_IMODE(q.lstat().st_mode) == 0o700 and not q.is_symlink(),
                    "unexpected stage directory")
    with os.fdopen(os.open(p, os.O_WRONLY|os.O_CREAT|os.O_EXCL|os.O_NOFOLLOW, 0o600), "wb") as f:
        os.fchmod(f.fileno(), 0o600)
        f.write(data)


def assemble(*, stage_root, **kwargs):
    try:
        dest = disjoint(stage_root, kwargs, False)
        manifest, payload = plan(**kwargs)
        root = new_root(dest)
        for p, b in payload.items():
            write_exclusive(root, p, b)
        write_exclusive(root, MANIFEST, (json.dumps(manifest, indent=2, sort_keys=True)+"\n").encode())
        return verify(stage_root=root, **kwargs)
    except OSError as exc:
        raise StageError("private SQLite stage I/O failure") from exc


def verify(*, stage_root, **kwargs):
    try:
        dest = disjoint(stage_root, kwargs, True)
        manifest, payload = plan(**kwargs)
        root = inventory(dest, set(payload)|{MANIFEST}, stage=True)
        actual = read_json(root/MANIFEST)
        require(json.dumps(actual, sort_keys=True) == json.dumps(manifest, sort_keys=True),
                "stage manifest differs from reviewed receipt bindings")
        for p,b in payload.items():
            require(bounded_bytes(root/p, MAX_ADDON, sha(b)) == b, "stage payload differs")
        return manifest
    except OSError as exc:
        raise StageError("private SQLite stage I/O failure") from exc


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("action", choices=("assemble","verify"))
    for name in ("stage-root","commit","lock","lock-sha","archives-root","sqlite-proof",
                 "sqlite-proof-sha","js-proof","js-proof-sha","addon","addon-proof","addon-proof-sha"):
        p.add_argument("--"+name, required=True)
    kwargs = vars(p.parse_args())
    action = kwargs.pop("action")
    try:
        result = (assemble if action=="assemble" else verify)(**kwargs)
        print(json.dumps(result, indent=2, sort_keys=True))
        return 0
    except (StageError, OSError, KeyError, TypeError, ValueError) as exc:
        print("SQLite component refused: "+str(exc), file=sys.stderr)
        return 2


if __name__ == "__main__":
    sys.exit(main())
