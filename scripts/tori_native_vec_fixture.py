#!/usr/bin/env python3
"""Hosted disposable target fixture, not a Tori native runtime/release builder.

Exact text-only source retrieval, standalone SQLite C host, in-memory tests.
No Node/addon, app, user DB, signing, package manager or artifact publishing.
"""
from __future__ import annotations

import argparse
from dataclasses import dataclass
import hashlib
import json
import os
from pathlib import Path
import platform
import re
import ssl
import stat
import struct
import subprocess
import sys
import tempfile
import time
import urllib.error
import urllib.request
from types import ModuleType


RAW = "https://raw.githubusercontent.com/"
HOST_SOURCE_BYTES = 9282307
HOST_SOURCE_SHA256 = "a913223215ca54cd5957c46bbc2d1b3d480e1d4e166553f65998df148c82cc55"
HOST_SOURCE_BLOB = "2ca832be073afd45958760cf9cc7d485ff90c050"
HARNESS_BYTES = 8452
HARNESS_SHA256 = "bdadb52855d3ac21e74b9189a9edb433ba31101b90df4dd6bcf5215383a750f5"
MARKER = "TORI_VEC_STANDALONE_SQLITE_3_50_2_FIXTURE_OK"
MAX_TOOL_OUTPUT = 256 << 10
MAX_BINARY = 64 << 20
TARGETS = {"macos-arm64", "windows-x64"}


class Refused(ValueError):
    pass


# This helper defines the source/rights inventory and must be bound before
# evaluation. A modified PR file or ambient import/cache must not broaden
# the set of remote bytes eligible for acquisition.
REVIEWED_HELPER_SIZE=18928
REVIEWED_HELPER_SHA256="ced287dfb91f9463e56f3bbae96d14f91db5f8726c752505057cc65e34295444"
HELPER_MODULE_NAME="_tori_exact_reviewed_vec_source_v1"


WINDOWS_HELPER_SIZE=9727
WINDOWS_HELPER_SHA256="09c5a5b031ebf6e6e091277ef408c0cbd5b495b995e208766d55b2694488affe"
WINDOWS_HELPER_MODULE_NAME="_tori_exact_hosted_windows_file_v1"


def load_bound_module(path:Path,size:int,digest:str,module_name:str,reader):
    if not path.is_absolute() or path.resolve(strict=True)!=path:
        raise Refused("noncanonical exact helper path")
    raw=reader(path,size)
    if (len(raw)!=size or hashlib.sha256(raw).hexdigest()!=digest or b"\0" in raw):
        raise Refused("exact helper SHA mismatch before evaluation")
    raw.decode("utf-8",errors="strict")
    if module_name in sys.modules:
        raise Refused("unexpected preloaded source helper")
    # Evaluate only the exact verified same bytes. No ambient import/cache.
    module=ModuleType(module_name)
    module.__file__=str(path)
    sys.modules[module_name]=module
    try:
        exec(compile(raw,str(path),"exec",dont_inherit=True),module.__dict__)
    finally:
        sys.modules.pop(module_name,None)
    return module


def load_reviewed_helper(path:Path):
    return load_bound_module(path,REVIEWED_HELPER_SIZE,REVIEWED_HELPER_SHA256,
                             HELPER_MODULE_NAME,read_bounded_file)


@dataclass(frozen=True)
class Source:
    root: str
    source: str
    destination: str
    url: str
    size: int
    sha256: str
    blob: str


def reviewed_sources() -> tuple[Source, ...]:
    out = []
    for p in reviewed.PINS:
        if p.root == "tori":
            continue
        if p.root == "vec":
            if p.source == "sqlite-vec.h":
                location = "asg017/sqlite-vec-go-bindings/" + reviewed.BINDINGS_COMMIT + "/cgo/"
            else:
                location = "asg017/sqlite-vec/" + reviewed.VEC_COMMIT + "/"
        elif p.root == "sqlite":
            location = "WiseLibs/better-sqlite3/" + reviewed.BETTER_COMMIT + "/"
        else:
            raise Refused("unexpected source root")
        if p.destination is None:
            raise Refused("unexpected source path")
        out.append(Source(p.root, p.source, p.destination, RAW+location+p.source,
                          p.size, p.sha256, p.git_blob))
    out.append(Source("sqlite", "deps/sqlite3/sqlite3.c", "host/sqlite3.c",
                      RAW+"WiseLibs/better-sqlite3/"+reviewed.BETTER_COMMIT+"/deps/sqlite3/sqlite3.c",
                      HOST_SOURCE_BYTES, HOST_SOURCE_SHA256, HOST_SOURCE_BLOB))
    return tuple(out)


class NoRedirect(urllib.request.HTTPRedirectHandler):
    def redirect_request(self, req, fp, code, msg, headers, newurl):
        return None


def verify_text(raw: bytes, size: int, digest: str, blob: str | None = None) -> None:
    if not 0 < size <= HOST_SOURCE_BYTES or len(raw) != size or reviewed.sha256(raw) != digest:
        raise Refused("source size/hash mismatch")
    if blob is not None and reviewed.blob_sha(raw) != blob:
        raise Refused("source Git blob mismatch")
    if b"\0" in raw:
        raise Refused("not text-only reviewed source")
    try:
        raw.decode("utf-8", errors="strict")
    except UnicodeError as e:
        raise Refused("not UTF-8 source") from e


def fetch_exact(spec: Source, opener=None) -> bytes:
    # CLI never accepts arbitrary source URLs or pins. The optional opener
    # exists only for synthetic fixtures; the production caller uses the
    # fixed source inventory and no-proxy, no-redirect HTTPS opener.
    if spec not in reviewed_sources():
        raise Refused("source not in exact pinned reviewed inventory")
    if opener is None:
        opener = urllib.request.build_opener(
            urllib.request.ProxyHandler({}), NoRedirect(),
            urllib.request.HTTPSHandler(context=ssl.create_default_context()),
        )
    request = urllib.request.Request(spec.url, method="GET", headers={
        "Accept": "text/plain", "Accept-Encoding": "identity",
        "User-Agent": "Tori-Standalone-Vector-Fixture/1",
    })
    with opener.open(request, timeout=45) as response:
        if response.getcode() != 200 or response.geturl() != spec.url:
            raise Refused("source response redirected or not successful")
        if response.headers.get("Content-Encoding", "") not in ("", "identity"):
            raise Refused("unexpected source encoding")
        length = response.headers.get("Content-Length")
        if length is not None and length != str(spec.size):
            raise Refused("source response length mismatch")
        raw = response.read(spec.size+1)
    verify_text(raw, spec.size, spec.sha256, spec.blob)
    return raw


def real_regular(path: Path, *, size: int | None = None) -> os.stat_result:
    s = path.lstat()
    reparse = getattr(stat, "FILE_ATTRIBUTE_REPARSE_POINT", 0)
    if (not stat.S_ISREG(s.st_mode) or s.st_nlink != 1
            or getattr(s, "st_file_attributes", 0) & reparse
            or path.is_symlink() or size is not None and s.st_size != size):
        raise Refused("unexpected linked/nonregular file")
    return s


def stable_stat(a: os.stat_result, b: os.stat_result) -> bool:
    return (a.st_dev,a.st_ino,a.st_mode,a.st_nlink,a.st_size,a.st_mtime_ns,a.st_ctime_ns)==(b.st_dev,b.st_ino,b.st_mode,b.st_nlink,b.st_size,b.st_mtime_ns,b.st_ctime_ns)


def read_plain_bounded_file(path: Path, size: int) -> bytes:
    before = real_regular(path,size=size)
    flags=os.O_RDONLY|getattr(os,"O_BINARY",0)|getattr(os,"O_NOFOLLOW",0)|getattr(os,"O_NONBLOCK",0)
    fd=os.open(path,flags)
    with os.fdopen(fd,"rb") as stream:
        if not stable_stat(before,os.fstat(stream.fileno())):
            raise Refused("local input changed on open")
        raw=stream.read(size+1)
        if not stable_stat(before,os.fstat(stream.fileno())):
            raise Refused("local input changed while reading")
    if len(raw)!=size or not stable_stat(before,real_regular(path,size=size)):
        raise Refused("local input bytes/identity changed")
    return raw


# Bootstrap only this exact small non-executable helper with the existing
# strict portable text reader; it never classifies generated .exe/.dll
# filenames. Actual Windows fixture data and binary reads use the separately
# reviewed native handle identity. A bootstrap mismatch is refusal, not a
# fallback to unrestricted reads.
windows_file=load_bound_module(Path(__file__).resolve().with_name("tori_hosted_windows_file.py"),
                               WINDOWS_HELPER_SIZE,WINDOWS_HELPER_SHA256,
                               WINDOWS_HELPER_MODULE_NAME,read_plain_bounded_file)


def read_bounded_file(path:Path,size:int)->bytes:
    leaf=path.name if re.fullmatch(r"[A-Za-z0-9._-]{1,100}",path.name) else "fixture leaf"
    try:
        if sys.platform=="win32":
            return windows_file.read_file(path,size)
        return read_plain_bounded_file(path,size)
    except (Refused,windows_file.Refused) as e:
        raise Refused(f"{leaf}: {e}") from e
    except OSError as e:
        raise Refused(f"{leaf}: fixture file observation failed ({e.errno})") from e


reviewed=load_reviewed_helper(Path(__file__).resolve().with_name("tori_stage_sqlite_vec_source.py"))


def read_exact_local(path: Path, size: int, digest: str, blob: str | None = None) -> bytes:
    raw=read_bounded_file(path,size)
    verify_text(raw,size,digest,blob)
    return raw


def write_new(root: Path, relative: str, raw: bytes) -> Path:
    parts = reviewed.relative(relative)
    parent = root
    for component in parts[:-1]:
        parent = parent / component
        try:
            parent.mkdir(mode=0o700)
        except FileExistsError:
            pass
        s = parent.lstat()
        if not stat.S_ISDIR(s.st_mode) or parent.is_symlink() or getattr(s, "st_file_attributes", 0) & getattr(stat, "FILE_ATTRIBUTE_REPARSE_POINT", 0):
            raise Refused("output directory alias")
    p = parent / parts[-1]
    with p.open("xb") as f:
        f.write(raw)
        f.flush()
        os.fsync(f.fileno())
    if read_bounded_file(p,len(raw)) != raw:
        raise Refused("exact source write readback failed")
    return p


def stage_sources(repo: Path, root: Path) -> tuple[list[dict], dict[str, bytes]]:
    # No compiler invocation until *all* remote source, local harness and
    # repository dependency/notice pins are checked.
    bound: dict[tuple[str, str], bytes] = {}
    source_bytes: dict[str, bytes] = {}
    rows = []
    for p in reviewed.PINS:
        if p.root == "tori":
            r = read_exact_local(repo.joinpath(*reviewed.relative(p.source)), p.size, p.sha256, p.git_blob)
            bound[(p.root, p.source)] = r
    for spec in reviewed_sources():
        raw = fetch_exact(spec)
        bound[(spec.root, spec.source)] = raw
        if spec.destination in source_bytes:
            raise Refused("duplicate source destination")
        source_bytes[spec.destination] = raw
        rows.append({"url": spec.url, "path": spec.destination, "bytes": spec.size,
                     "sha256": spec.sha256, "git_blob": spec.blob})
    reviewed.check_bound_sources(bound)
    harness = read_exact_local(repo/"scripts/native-vec-fixture/vec_host.c", HARNESS_BYTES, HARNESS_SHA256)
    source_bytes["host/vec_host.c"] = harness
    rows.append({"path": "host/vec_host.c", "bytes": len(harness), "sha256": HARNESS_SHA256})
    for rel, raw in sorted(source_bytes.items()):
        write_new(root, rel, raw)
    return rows, source_bytes


def fixture_context(target: str, expected: str, env: dict[str, str], repo: Path) -> Path:
    # Not a local/native-device execution command. Only standard hosted
    # repository CI with an exact checkout identity may run this fixture.
    os_arch = {"macos-arm64": ("macOS", "ARM64", "Darwin", {"arm64", "aarch64"}),
               "windows-x64": ("Windows", "X64", "Windows", {"amd64", "x86_64"})}
    if target not in os_arch or re.fullmatch(r"[0-9a-f]{40}", expected) is None or expected == "0"*40:
        raise Refused("unsupported exact native fixture target/commit")
    runner_os, runner_arch, system, machines = os_arch[target]
    if (env.get("GITHUB_ACTIONS") != "true" or env.get("RUNNER_ENVIRONMENT") != "github-hosted"
            or env.get("GITHUB_REPOSITORY") != "torisKR/tori" or env.get("GITHUB_REPOSITORY_ID") != "1518362903"
            or env.get("GITHUB_EVENT_NAME") not in {"pull_request", "push", "workflow_dispatch"}
            or env.get("RUNNER_OS") != runner_os or env.get("RUNNER_ARCH") != runner_arch
            or platform.system() != system or platform.machine().lower() not in machines):
        raise Refused("requires the exact disposable hosted target runner")
    if (env.get("GITHUB_EVENT_NAME") == "pull_request" and env.get("GITHUB_BASE_REF") != "main") or (env.get("GITHUB_EVENT_NAME") in {"push","workflow_dispatch"} and env.get("GITHUB_REF") != "refs/heads/main"):
        raise Refused("requires an owned main-bound fixture workflow")
    for key in ("GITHUB_RUN_ID", "GITHUB_RUN_ATTEMPT"):
        if re.fullmatch(r"[1-9][0-9]{0,15}", env.get(key, "")) is None:
            raise Refused("missing canonical hosted run identity")
    temp_value = env.get("RUNNER_TEMP", "")
    temp = Path(temp_value)
    if (not temp_value or not temp.is_absolute() or not temp.is_dir() or temp.is_symlink()
            or getattr(temp.lstat(),"st_file_attributes",0)&getattr(stat,"FILE_ATTRIBUTE_REPARSE_POINT",0)):
        raise Refused("missing disposable runner temp root")
    temp = temp.resolve(strict=True)
    if temp == repo or repo in temp.parents or temp in repo.parents:
        raise Refused("runner temp and checkout overlap")
    return Path(tempfile.mkdtemp(prefix="tori-vec0-fixture-", dir=temp)).resolve(strict=True)


def isolated_environment(root: Path, target: str) -> dict[str, str]:
    for d in ("home", "tmp", "appdata", "localappdata", "out"):
        (root/d).mkdir(mode=0o700)
    env = {"HOME": str(root/"home"), "TMPDIR": str(root/"tmp"), "TMP": str(root/"tmp"),
           "TEMP": str(root/"tmp"), "LC_ALL": "C", "LANG": "C"}
    if target == "macos-arm64":
        env["PATH"] = "/usr/bin:/bin:/usr/sbin:/sbin"
        env["DEVELOPER_DIR"] = "/Applications/Xcode_16.4.app/Contents/Developer"
    elif target == "windows-x64":
        env.update({
            "PATH": r"C:\mingw64\bin;C:\Windows\System32;C:\Windows",
            "SystemRoot": r"C:\Windows", "WINDIR": r"C:\Windows",
            "USERPROFILE": str(root/"home"), "APPDATA": str(root/"appdata"),
            "LOCALAPPDATA": str(root/"localappdata"),
        })
    else:
        raise Refused("unknown target")
    return env


def command(argv: list[str], root: Path, env: dict[str, str], timeout: int = 180) -> str:
    # Fixed source/target/tool arguments only, no shell, no inherited env.
    if not argv or not Path(argv[0]).is_absolute() or not 1 <= timeout <= 240:
        raise Refused("invalid native command")
    # The known target tools write to one disposable temp log. Monitor the
    # output bound/deadline while the process runs rather than buffering
    # unbounded PIPE output until exit.
    with tempfile.TemporaryFile(dir=root/"tmp") as log:
        proc=subprocess.Popen(argv,cwd=root,env=env,stdin=subprocess.DEVNULL,
                              stdout=log,stderr=subprocess.STDOUT,shell=False)
        deadline=time.monotonic()+timeout
        try:
            while proc.poll() is None:
                if os.fstat(log.fileno()).st_size>MAX_TOOL_OUTPUT or time.monotonic()>deadline:
                    proc.kill()
                    proc.wait(timeout=5)
                    raise Refused("native fixture command exceeded output/time bound")
                time.sleep(0.05)
            if os.fstat(log.fileno()).st_size>MAX_TOOL_OUTPUT:
                raise Refused("native tool output exceeds fixture bound")
            log.seek(0)
            text=log.read(MAX_TOOL_OUTPUT+1).decode("utf-8",errors="replace")
            if proc.returncode:
                raise Refused(f"native fixture command failed ({proc.returncode}): {text[:4096]}")
            return text
        finally:
            if proc.poll() is None:
                proc.kill()
                proc.wait(timeout=5)


def tool_digest(path: Path) -> str:
    actual = path.resolve(strict=True)
    if not actual.is_file():
        raise Refused("missing runner-owned compiler/tool")
    h = hashlib.sha256()
    with actual.open("rb") as f:
        while block := f.read(1 << 20):
            h.update(block)
    return h.hexdigest()


def within(p: Path, root: Path) -> bool:
    return p == root or root in p.parents


def identify_tools(target: str, root: Path, env: dict[str, str]) -> tuple[Path, list[str], dict]:
    if target == "macos-arm64":
        dev = Path(env["DEVELOPER_DIR"]).resolve(strict=True)
        if not within(dev, Path("/Applications").resolve(strict=True)):
            raise Refused("unexpected Xcode developer root")
        xcrun = Path("/usr/bin/xcrun")
        found = {}
        for name in ("clang", "nm", "otool", "ld"):
            p = Path(command([str(xcrun), "--sdk", "macosx", "--find", name], root, env, 30).strip()).resolve(strict=True)
            if not within(p, dev) or not p.is_file():
                raise Refused("unexpected Xcode tool path")
            found[name] = p
        sdk = Path(command([str(xcrun), "--sdk", "macosx", "--show-sdk-path"], root, env, 30).strip()).resolve(strict=True)
        if not within(sdk, dev) or not sdk.is_dir():
            raise Refused("unexpected macOS SDK")
        version = command([str(found["clang"]), "--version"], root, env, 30).strip()
        sdk_version = command([str(xcrun), "--sdk", "macosx", "--show-sdk-version"], root, env, 30).strip()
        if "Apple clang version" not in version or "arm64-apple" not in version or not re.fullmatch(r"[0-9]+(?:\.[0-9]+){1,2}", sdk_version):
            raise Refused("unexpected target compiler/SDK")
        evidence = {"compiler_version": version, "sdk_version": sdk_version, "sdk_path": str(sdk),
                    "tools": {name: {"path": str(p), "sha256": tool_digest(p)} for name,p in found.items()},
                    "xcrun_sha256": tool_digest(xcrun)}
        # SDK metadata is evidence of this runner selection, not a complete
        # SDK content pin or minimum-OS release attestation.
        settings=sdk/"SDKSettings.json"
        if settings.is_file():
            evidence["sdk_settings_sha256"]=tool_digest(settings)
        return found["clang"], ["-arch", "arm64", "-isysroot", str(sdk)], evidence
    tool_root = Path(r"C:\mingw64").resolve(strict=True)
    compiler = (tool_root/"bin/gcc.exe").resolve(strict=True)
    objdump = (tool_root/"bin/objdump.exe").resolve(strict=True)
    if not within(compiler, tool_root) or not within(objdump, tool_root):
        raise Refused("unexpected MinGW tool path")
    triple = command([str(compiler), "-dumpmachine"], root, env, 30).strip()
    version = command([str(compiler), "--version"], root, env, 30).strip()
    if triple != "x86_64-w64-mingw32" or not version:
        raise Refused("unexpected Windows compiler target")
    helpers = {"gcc": compiler, "objdump": objdump}
    for name in ("cc1", "as", "ld"):
        raw = command([str(compiler), "-print-prog-name="+name], root, env, 30).strip()
        candidate = Path(raw)
        if not candidate.is_absolute():
            # GCC may return a simple runner-toolchain basename, never PATH search.
            if re.fullmatch(r"[A-Za-z0-9_.+-]+", raw) is None:
                raise Refused("unexpected GCC helper path")
            candidate = tool_root/"bin"/raw
            if candidate.suffix.lower() != ".exe":
                candidate = candidate.with_suffix(".exe")
        candidate = candidate.resolve(strict=True)
        if not within(candidate, tool_root) or not candidate.is_file():
            raise Refused("unexpected GCC helper outside reviewed runner toolchain")
        helpers[name] = candidate
    evidence = {"compiler_version": version, "target_triple": triple,
                "tools": {name: {"path": str(p), "sha256": tool_digest(p)} for name,p in helpers.items()}}
    return compiler, [], evidence


def assert_toolchain(tools:dict)->None:
    for row in tools["tools"].values():
        if tool_digest(Path(row["path"]))!=row["sha256"]:
            raise Refused("observed runner tool changed")
    if "xcrun_sha256" in tools and tool_digest(Path("/usr/bin/xcrun"))!=tools["xcrun_sha256"]:
        raise Refused("observed Xcode selector changed")
    if "sdk_settings_sha256" in tools and tool_digest(Path(tools["sdk_path"])/"SDKSettings.json")!=tools["sdk_settings_sha256"]:
        raise Refused("observed SDK metadata changed")


def compile_commands(target: str, compiler: Path, target_flags: list[str]) -> tuple[list[str], list[str], str, str]:
    if target not in TARGETS or not compiler.is_absolute():
        raise Refused("unsupported compiler target")
    ext = "out/vec0.dylib" if target == "macos-arm64" else "out/vec0.dll"
    host = "out/vec_host" if target == "macos-arm64" else "out/vec_host.exe"
    extension = reviewed.compile_plan(target)["argv"]
    # Host is exact standalone SQLite source, not better-sqlite3's Node addon.
    host_args = ["-O2", "-Isqlite-headers", "-DSQLITE_THREADSAFE=1", "-DSQLITE_TEMP_STORE=3",
                 "host/sqlite3.c", "host/vec_host.c", "-o", host, "-lm"]
    return [str(compiler), *target_flags, *extension], [str(compiler), *target_flags, *host_args], ext, host


def binary_digest(path: Path, target: str, dll: bool) -> dict:
    info = real_regular(path)
    if not 0 < info.st_size <= MAX_BINARY:
        raise Refused("native fixture binary exceeds bound")
    raw = read_bounded_file(path,info.st_size)
    if target == "macos-arm64":
        if len(raw) < 32 or raw[:4] != b"\xcf\xfa\xed\xfe":
            raise Refused("not thin ARM64 Mach-O")
        cpu, _, filetype = struct.unpack_from("<III", raw, 4)
        if cpu != 0x0100000c or filetype != (6 if dll else 2):
            raise Refused("Mach-O target/type mismatch")
    else:
        if len(raw) < 64 or raw[:2] != b"MZ":
            raise Refused("not PE")
        off = struct.unpack_from("<I", raw, 60)[0]
        if off < 64 or off + 26 > len(raw) or raw[off:off+4] != b"PE\0\0":
            raise Refused("invalid PE header")
        machine = struct.unpack_from("<H", raw, off+4)[0]
        characteristics = struct.unpack_from("<H", raw, off+22)[0]
        opt = struct.unpack_from("<H", raw, off+24)[0]
        if machine != 0x8664 or opt != 0x20b or not characteristics & 2 or bool(characteristics & 0x2000) != dll:
            raise Refused("PE target/type mismatch")
    return {"path": path.name, "bytes": info.st_size, "sha256": reviewed.sha256(raw)}


class PELayout:
    """Bounded static x64 PE32+ raw-backed layout shared by both observations."""
    @staticmethod
    def need(ok,reason):
        if not ok:
            raise Refused("PE image: "+reason)

    def at(self,off,size):
        self.need(0<=off<=self.n and 0<=size<=self.n-off,"raw range exceeds file")
        return off

    def unpack(self,fmt,off):
        return struct.unpack_from(fmt,self.raw,self.at(off,struct.calcsize(fmt)))

    def __init__(self,raw:bytes,dll:bool):
        self.raw=raw;self.n=len(raw)
        need=self.need;unpack=self.unpack;at=self.at;n=self.n
        need(64<=n<=MAX_BINARY and raw[:2]==b"MZ","not bounded DOS/PE bytes")
        pe=unpack("<I",60)[0]
        need(pe>=64 and raw[at(pe,24):pe+4]==b"PE\0\0","invalid PE signature")
        machine,count,_,_,_,opt_size,flags=unpack("<HHIIIHH",pe+4)
        need(machine==0x8664 and 1<=count<=96 and flags&2 and bool(flags&0x2000)==dll,
             "not expected x64 DLL/EXE image")
        opt=pe+24;self.opt=opt
        need(120<=opt_size<=4096 and unpack("<H",opt)[0]==0x20b,"not PE32+ optional header")
        section_table=opt+opt_size
        end_headers=section_table+count*40
        at(opt,opt_size+count*40)
        image_size,headers_size=unpack("<II",opt+56)
        need(end_headers<=headers_size<=n and headers_size<=image_size,"incoherent image/header sizes")
        self.image_size=image_size;self.headers_size=headers_size
        directories=unpack("<I",opt+108)[0]
        need(1<=directories<=(opt_size-112)//8,"directory outside optional header")
        self.directories=directories
        self.sections=[]; raw_ranges=[]; virtual_ranges=[]
        for i in range(count):
            off=section_table+i*40
            vs,va,rs,fo=unpack("<IIII",off+8)
            characteristics=unpack("<I",off+36)[0]
            extent=max(vs,rs)
            if extent:
                need(headers_size<=va<=image_size-extent,"section outside virtual image")
                self.disjoint(virtual_ranges,va,va+extent)
            if rs:
                need(fo>=headers_size,"section aliases PE headers")
                at(fo,rs);self.disjoint(raw_ranges,fo,fo+rs)
                self.sections.append((va,min(vs or rs,rs),fo,characteristics))

    def disjoint(self,ranges,begin,end):
        self.need(not any(begin<b and a<end for a,b in ranges),"overlapping section/data ranges")
        ranges.append((begin,end))

    def directory(self,index):
        if index>=self.directories:
            return (0,0)
        rva,size=self.unpack("<II",self.opt+112+index*8)
        self.need(bool(rva)==bool(size),"incomplete data directory")
        if rva:
            self.need(self.headers_size<=rva<=self.image_size-size,"data directory outside image")
        return rva,size

    def map_span(self,rva,size):
        self.need(size>0,"zero-length RVA")
        hits=[(fo+rva-va,characteristics,extent-(rva-va))
              for va,extent,fo,characteristics in self.sections if va<=rva and size<=extent-(rva-va)]
        self.need(len(hits)==1,"RVA missing, truncated or ambiguous")
        off,characteristics,span=hits[0]
        return self.at(off,size),characteristics,span

    def map_rva(self,rva,size):
        off,characteristics,_=self.map_span(rva,size)
        return off,characteristics


def pe_vector_entrypoint(raw:bytes)->dict:
    """Strict named PE32+ export observation, no loader or display parsing."""
    layout=PELayout(raw,True)
    need=layout.need;unpack=layout.unpack;map_rva=layout.map_rva;disjoint=layout.disjoint
    export_rva,export_size=layout.directory(0)
    need(40<=export_size<=1<<20,"invalid export directory range")
    export_end=export_rva+export_size
    export_off,_=map_rva(export_rva,export_size)
    _,_,_,_,dll_name,base,nfunc,nnames,func_table,name_table,ordinal_table=unpack("<IIHHIIIIIII",export_off)
    need(1<=nnames<=nfunc<=4096 and 1<=base<=0xffffffff-nfunc+1,
         "invalid named export counts/ordinal base")
    claimed=[]
    def claim(rva,size):
        need(export_rva<=rva and 0<size<=export_end-rva,"export data outside declared directory")
        disjoint(claimed,rva,rva+size)
        return map_rva(rva,size)[0]
    claim(export_rva,40)
    functions=claim(func_table,nfunc*4)
    names=claim(name_table,nnames*4)
    ordinals=claim(ordinal_table,nnames*2)
    def ascii_string(rva):
        need(export_rva<=rva<export_end,"export string outside directory")
        off=map_rva(rva,1)[0]
        stop=raw.find(b"\0",off,off+min(1024,export_end-rva))
        need(stop>off,"unterminated/empty export string")
        data=raw[off:stop]
        need(all(0x21<=b<=0x7e for b in data),"non-ASCII export string")
        claim(rva,len(data)+1)
        return data.decode("ascii")
    ascii_string(dll_name)
    seen=set(); found=None
    for i in range(nnames):
        name=ascii_string(unpack("<I",names+i*4)[0])
        need(name not in seen,"duplicate named export")
        seen.add(name)
        ordinal=unpack("<H",ordinals+i*2)[0]
        need(ordinal<nfunc,"named export ordinal outside table")
        entry_rva=unpack("<I",functions+ordinal*4)[0]
        need(entry_rva and not export_rva<=entry_rva<export_end,
             "named export missing or forwarded")
        _,characteristics=map_rva(entry_rva,1)
        if name=="sqlite3_vec_init":
            need(characteristics&0x20000000,"sqlite3_vec_init not in executable raw section")
            found={"export":name,"export_rva":entry_rva,"export_ordinal":base+ordinal}
    need(found is not None,"exact sqlite3_vec_init named export absent")
    return found


def pe_import_dependencies(raw:bytes,dll:bool)->dict:
    """Observe every ordinary import DLL and its bounded 64-bit thunks.

    Refuse unobserved delay/bound imports, malformed descriptor/lookup/IAT
    tables, paths, aliases and reserved ordinal bits. This is static import
    evidence, not a Windows loader or complete transitive DLL audit.
    """
    layout=PELayout(raw,dll);need=layout.need;unpack=layout.unpack
    need(layout.directory(11)==(0,0) and layout.directory(13)==(0,0),
         "bound or delay import directory not supported")
    table,size=layout.directory(1)
    need(40<=size<=1<<20,"invalid import directory range")
    offset,_=layout.map_rva(table,size)
    descriptors=[];end=None
    for i in range(min(size//20,129)):
        fields=unpack("<IIIII",offset+i*20)
        if not any(fields):
            end=table+(i+1)*20;break
        original,stamp,chain,name,iat=fields
        need(name and iat and stamp==0 and chain in (0,0xffffffff),"malformed or bound import descriptor")
        descriptors.append((original,name,iat))
    need(end is not None and 1<=len(descriptors)<=128,"missing bounded null import descriptor")
    # The declared import directory can encompass descriptors alone or also
    # the name/thunk data. Only the exact descriptor array is claimed here.
    claimed=[(table,end,"descriptor")]
    def claim(rva,length,kind,share=False):
        layout.map_rva(rva,length)
        for a,b,k in claimed:
            if rva<b and a<rva+length:
                if share and (a,b,k)==(rva,rva+length,kind):
                    return
                raise Refused("PE import: overlapping descriptor/name/thunk ranges")
        claimed.append((rva,rva+length,kind))
    def ascii_name(rva,prefix,kind):
        off,_,span=layout.map_span(rva,prefix+1)
        begin=off+prefix
        stop=raw.find(b"\0",begin,begin+min(1024,span-prefix))
        need(stop>begin,"unterminated/empty import name")
        data=raw[begin:stop]
        need(all(0x21<=x<=0x7e for x in data),"non-ASCII import name")
        claim(rva,stop-off+1,kind,share=True)
        return data.decode("ascii")
    def thunk_table(rva,kind):
        need(rva and rva%8==0,"invalid 64-bit thunk alignment")
        off,_,span=layout.map_span(rva,8)
        result=[]
        for i in range(min(span//8,2049)):
            value=unpack("<Q",off+i*8)[0]
            if value==0:
                need(result,"empty import thunk table")
                claim(rva,(i+1)*8,kind)
                return tuple(result)
            result.append(value)
        raise Refused("PE import: missing bounded null thunk")
    dependencies=[];seen=set();symbols=0
    claimed_iat,iat_size=layout.directory(12)
    if claimed_iat:
        need(0<iat_size<=1<<20,"declared IAT exceeds fixture bound")
        layout.map_rva(claimed_iat,iat_size)
    for original,name,iat in descriptors:
        library=ascii_name(name,0,"dll-name")
        need(re.fullmatch(r"[A-Za-z0-9_.-]+\.dll",library,re.IGNORECASE) is not None,
             "import DLL is not a simple library basename")
        folded=library.lower()
        need(folded not in seen,"duplicate import DLL descriptor")
        seen.add(folded);dependencies.append(library)
        iat_values=thunk_table(iat,"iat")
        if claimed_iat:
            need(claimed_iat<=iat and (len(iat_values)+1)*8<=claimed_iat+iat_size-iat,
                 "IAT outside declared address table")
        lookup=thunk_table(original,"lookup") if original and original!=iat else iat_values
        need(lookup==iat_values,"lookup and initial IAT disagree")
        symbols+=len(lookup)
        need(symbols<=2048,"import symbol count exceeds fixture bound")
        for value in lookup:
            if value&(1<<63):
                need(value&~((1<<63)|0xffff)==0 and value&0xffff,"reserved ordinal import bits")
            else:
                need(0<value<=0xffffffff,"import-by-name RVA exceeds 32 bits")
                ascii_name(value,2,"hint-name")
    return {"dependencies":dependencies,"import_symbol_count":symbols,
            "import_observation":"pe32plus-import-descriptors"}


def exact_pe_readback(path:Path,info:dict|None)->bytes:
    if (not isinstance(info,dict) or set(info)!={"path","bytes","sha256"}
            or info["path"]!=path.name or type(info["bytes"]) is not int
            or not 0<info["bytes"]<=MAX_BINARY or not isinstance(info["sha256"],str)
            or re.fullmatch(r"[0-9a-f]{64}",info["sha256"]) is None):
        raise Refused("missing exact PE binary observation before parse")
    raw=read_bounded_file(path,info["bytes"])
    if reviewed.sha256(raw)!=info["sha256"]:
        raise Refused("PE fixture output changed before parse")
    return raw


def inspect_extension(root: Path, env: dict[str, str], target: str, tools: dict, ext: Path, ext_info:dict|None=None) -> dict:
    if target == "macos-arm64":
        nm = tools["tools"]["nm"]["path"]
        otool = tools["tools"]["otool"]["path"]
        exports = command([nm, "-gU", str(ext)],root,env,30)
        if not re.search(r"(?m)\b_sqlite3_vec_init$",exports):
            raise Refused("missing exact Mach-O sqlite3_vec_init export")
        deps = command([otool,"-L",str(ext)],root,env,30).splitlines()[1:]
        libraries = [line.strip().split(" (",1)[0] for line in deps if line.strip()]
        # The dylib's own install-name row may be reported by otool.
        allowed = {str(ext), f"out/{ext.name}", ext.name, "@rpath/"+ext.name, "/usr/lib/libSystem.B.dylib"}
        if not libraries or any(lib not in allowed for lib in libraries):
            raise Refused("unexpected Mach-O dynamic dependency")
        return {"export": "_sqlite3_vec_init", "dependencies": libraries}
    raw=exact_pe_readback(ext,ext_info)
    export=pe_vector_entrypoint(raw)
    imports=pe_import_dependencies(raw,True)
    libs=imports["dependencies"]
    # Standard hosted MinGW/Windows fixture DLLs only; no arbitrary PATH
    # dependency or separate SQLite library. Record any toolchain runtime hash.
    standard = {"kernel32.dll","msvcrt.dll","ucrtbase.dll","libgcc_s_seh-1.dll","libwinpthread-1.dll"}
    if not libs or any(lib.lower() not in standard and not re.fullmatch(r"api-ms-win-crt-[a-z0-9-]+\.dll",lib.lower()) for lib in libs):
        raise Refused("unexpected PE dynamic dependency")
    runtime = {}
    for lib in libs:
        if lib.lower() in {"libgcc_s_seh-1.dll","libwinpthread-1.dll"}:
            p=(Path(r"C:\mingw64\bin")/lib).resolve(strict=True)
            if not within(p,Path(r"C:\mingw64").resolve(strict=True)):
                raise Refused("runner MinGW runtime path escaped")
            runtime[lib]=tool_digest(p)
    return {**export,**imports,"runner_mingw_runtime_sha256":runtime}


def inspect_host(root: Path,env: dict[str,str],target: str,tools:dict,host:Path,host_info:dict|None=None)->dict:
    # Independently ensure the host's pinned sqlite3.c implementation is
    # not being replaced via dynamic system SQLite linkage.
    if target=="macos-arm64":
        otool=tools["tools"]["otool"]["path"]
        data=command([otool,"-L",str(host)],root,env,30).splitlines()[1:]
        libs=[line.strip().split(" (",1)[0] for line in data if line.strip()]
        if not libs or any(x!="/usr/lib/libSystem.B.dylib" for x in libs):
            raise Refused("unexpected standalone Mach-O host dependency")
        return {"dependencies":libs}
    imports=pe_import_dependencies(exact_pe_readback(host,host_info),False)
    libs=imports["dependencies"]
    standard={"kernel32.dll","advapi32.dll","bcrypt.dll","ws2_32.dll","msvcrt.dll","ucrtbase.dll","libgcc_s_seh-1.dll","libwinpthread-1.dll"}
    if not libs or any(lib.lower() not in standard and not re.fullmatch(r"api-ms-win-crt-[a-z0-9-]+\.dll",lib.lower()) for lib in libs):
        raise Refused("unexpected standalone PE host dependency")
    runtime={}
    for lib in libs:
        if lib.lower() in {"libgcc_s_seh-1.dll","libwinpthread-1.dll"}:
            p=(Path(r"C:\mingw64\bin")/lib).resolve(strict=True)
            if not within(p,Path(r"C:\mingw64").resolve(strict=True)):
                raise Refused("runner MinGW runtime path escaped")
            runtime[lib]=tool_digest(p)
    return {**imports,"runner_mingw_runtime_sha256":runtime}


def main() -> int:
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("--target", choices=sorted(TARGETS), required=True)
    p.add_argument("--source-commit", required=True, help="exact already-verified checkout commit")
    phase="arguments"
    try:
        a=p.parse_args()
        phase="runner-context"
        repo=Path(__file__).resolve().parent.parent
        root=fixture_context(a.target,a.source_commit,dict(os.environ),repo)
        phase="source-verification"
        source_rows, bytes_by_path=stage_sources(repo,root)
        env=isolated_environment(root,a.target)
        phase="toolchain-identification"
        compiler,flags,tools=identify_tools(a.target,root,env)
        phase="precompile-integrity"
        # Independently re-check every source byte immediately before compile.
        for rel,raw in bytes_by_path.items():
            local=root/rel
            if read_bounded_file(local,len(raw))!=raw:
                raise Refused("staged source changed before compiler")
        assert_toolchain(tools)
        ext_cmd,host_cmd,ext_name,host_name=compile_commands(a.target,compiler,flags)
        phase="compile-extension"
        command(ext_cmd,root,env,180)
        phase="compile-standalone-host"
        command(host_cmd,root,env,240)
        phase="compiled-artifact-integrity"
        assert_toolchain(tools)
        ext,host=root/ext_name,root/host_name
        ext_info=binary_digest(ext,a.target,True)
        host_info=binary_digest(host,a.target,False)
        phase="inspect-extension"
        imports=inspect_extension(root,env,a.target,tools,ext,ext_info)
        phase="inspect-standalone-host"
        host_imports=inspect_host(root,env,a.target,tools,host,host_info)
        phase="preload-integrity"
        if binary_digest(ext,a.target,True)!=ext_info or binary_digest(host,a.target,False)!=host_info:
            raise Refused("native fixture output changed before load")
        phase="standalone-load-and-operations"
        result=command([str(host),str(ext)],root,env,45)
        if result.strip()!=MARKER:
            raise Refused("standalone native SQLite fixture did not pass")
        phase="postload-integrity"
        if binary_digest(ext,a.target,True)!=ext_info or binary_digest(host,a.target,False)!=host_info:
            raise Refused("native fixture output changed during load")
        assert_toolchain(tools)
        receipt={
            "schema_version":1,"status":"standalone-native-sqlite-vector-fixture-verified",
            "target":a.target,"source_commit":a.source_commit,
            "run_id":os.environ["GITHUB_RUN_ID"],"run_attempt":os.environ["GITHUB_RUN_ATTEMPT"],
            "runner_image":{"os":os.environ.get("ImageOS","unknown"),"version":os.environ.get("ImageVersion","unknown")},
            "python_version":platform.python_version(),
            "inputs":source_rows,"tools":tools,"compile_argv":[ext_cmd,host_cmd],
            "extension":ext_info,"standalone_host":host_info,"native_extension_inspection":imports,"standalone_host_inspection":host_imports,
            "sqlite_host_version":"3.50.2","vector_version":reviewed.VEC_VERSION,
            "standalone_sqlite_load_passed":True,
            "better_sqlite3_addon_verified":False,"node_abi_verified":False,"go_node_interop_verified":False,
            "production_runtime_ready":False,"release_ready":False,"installer_ready":False,
            "platform_signature_verified":False,"native_packaging_authorized":False,
        }
        # Metadata only in CI logs. No binary, installer, source archive or
        # GitHub asset is uploaded by this fixture.
        print(json.dumps(receipt,indent=2,sort_keys=True))
        return 0
    except (Refused, reviewed.Refused, OSError, ValueError, subprocess.SubprocessError) as e:
        print(f"Tori standalone native vector fixture refused ({phase}):", str(e)[:4096],file=sys.stderr)
        return 2


if __name__=="__main__":
    raise SystemExit(main())
