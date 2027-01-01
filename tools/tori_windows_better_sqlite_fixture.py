"""Windows x64 locked better-sqlite3 source-build component fixture only.

No app, installer, user database, provider, lifecycle script, package manager,
prebuilt addon or release authority. Only reviewed owned GitHub-hosted CI.
"""
import argparse
import base64
import hashlib
import io
import json
import os
from pathlib import Path
import platform
import re
import stat
import struct
import subprocess
import sys
import tarfile
import tempfile
import types
import urllib.error
import urllib.request

HERE = Path(__file__).resolve().parent
PINS_PATH = HERE / "tori_windows_better_sqlite_source_pins.json"
PINS_SHA256 = "d789422beaa20652b64579e3028058dd5c06b1c7ad1b29cd928f59e24615e2b3"
ABI_DRIVER = HERE / "tori_native_node_abi_fixture.py"
ABI_DRIVER_SHA256 = "3f5b2049958b83031430f22cf0ce44be2a4141b793d9fd99afefadb8a417d4e5"
ADDON_PINS_SHA256 = "d2ce3529d138f0cee631f08546261069ea3bb0956131fa010e26032fed0d75e9"
SMOKE_PATH = HERE / "native-better-sqlite-fixture" / "smoke.cjs"
SMOKE_SHA256 = "92061098bbdb45034b5953ce0fd8536948c1973664ace402a69c8ab8c4290ab2"
RESOLUTION_DRIVER = HERE / "tori_windows_sqlite_resolution.py"
RESOLUTION_DRIVER_SHA256 = "ca3ce71fb6fb33841a1381bab3edfe6f5e1f6fa9a11e4df5924d7f49bedd712e"
ARCHIVE_URL = "https://registry.npmjs.org/better-sqlite3/-/better-sqlite3-12.2.0.tgz"
ARCHIVE_SIZE = 2594859
ARCHIVE_SHA256 = "0d0a263ac2296abe3d85fbc56e7c22eb7aa2861c929d963f9227298064559044"
ARCHIVE_INTEGRITY = "sha512-eGbYq2CT+tos1fBwLQ/tkBt9J5M3JEHjku4hbvQUePCckkvVf14xWj+1m7dGoK81M/fOjFT7yM9UMeKT/+vFLQ=="
SOURCE_COMMIT = "0380025df4ba3547a24c3d340263131c07179cdf"
LOCK_SHA256 = "b807ad943760472c8d367ceb24e13e9b565a2a57bc1f117cfaccbdc21d582c68"
MAX_MEMBER = 10 * 1024**2
MAX_TOTAL = 12 * 1024**2
MAX_COUNT = 32

class Refused(ValueError):
    pass

def need(ok, reason):
    if not ok:
        raise Refused(reason)

def sha(data):
    return hashlib.sha256(data).hexdigest()

def snapshot(st):
    return st.st_dev, st.st_ino, st.st_mode, st.st_nlink, st.st_size, st.st_mtime_ns, st.st_ctime_ns

def read_exact(path, digest, maximum):
    """Hash source bytes before evaluation; owner-controlled checkout only."""
    before = path.lstat()
    need(path.is_absolute() and path.resolve(strict=True) == path and stat.S_ISREG(before.st_mode)
         and before.st_nlink == 1 and 0 < before.st_size <= maximum
         and not getattr(before, "st_file_attributes", 0) & getattr(stat, "FILE_ATTRIBUTE_REPARSE_POINT", 0x400),
         "unreviewed linked/invalid source input")
    flags = os.O_RDONLY | getattr(os, "O_NOFOLLOW", 0) | getattr(os, "O_BINARY", 0) | getattr(os, "O_NONBLOCK", 0)
    with os.fdopen(os.open(path, flags), "rb") as f:
        need(snapshot(before) == snapshot(os.fstat(f.fileno())), "reviewed source changed before read")
        raw = f.read(maximum + 1)
        need(len(raw) == before.st_size and sha(raw) == digest and
             snapshot(before) == snapshot(os.fstat(f.fileno())) == snapshot(path.lstat()),
             "reviewed source bytes changed")
    return raw

def safe_name(s):
    return type(s) is str and bool(re.fullmatch(r"[A-Za-z0-9_./-]{1,200}", s)) and all(
        x not in ("", ".", "..") and not x.endswith(".") and len(x) <= 100 for x in s.split("/"))

def rows_by_name(rows):
    need(type(rows) is list and 0 < len(rows) <= MAX_COUNT, "unreviewed archive inventory")
    result = {}
    cases = set()
    total = 0
    for row in rows:
        need(type(row) is dict and set(row) == {"path", "size", "sha256", "source_blob_sha1"},
             "unreviewed member pin shape")
        name = row["path"]
        need(safe_name(name) and name.casefold() not in cases and type(row["size"]) is int
             and 0 < row["size"] <= MAX_MEMBER and type(row["sha256"]) is str
             and re.fullmatch(r"[0-9a-f]{64}", row["sha256"])
             and type(row["source_blob_sha1"]) is str and re.fullmatch(r"[0-9a-f]{40}", row["source_blob_sha1"]),
             "invalid or duplicate member pin")
        cases.add(name.casefold())
        result[name] = row
        total += row["size"]
        need(total <= MAX_TOTAL, "archive expanded size bound exceeded")
    return result

def pins():
    p = json.loads(read_exact(PINS_PATH, PINS_SHA256, 65536))
    old = json.loads(read_exact(HERE / "tori_native_addon_source_pins.json", ADDON_PINS_SHA256, 65536))
    need(p["schema_version"] == 1 and p["package"] == "better-sqlite3@12.2.0"
         and p["source_commit"] == SOURCE_COMMIT and p["source_proof_sha256"] == old["sqlite"]["source_proof_sha256"]
         and p["archive_url"] == ARCHIVE_URL and p["archive_size"] == ARCHIVE_SIZE
         and p["archive_sha256"] == ARCHIVE_SHA256 and p["archive_integrity"] == ARCHIVE_INTEGRITY
         and p["lock_sha256"] == LOCK_SHA256 and p["sqlite_version"] == "3.50.2"
         and p["prior_addon_pin_file_sha256"] == ADDON_PINS_SHA256
         and p["node_abi_driver_sha256"] == ABI_DRIVER_SHA256 and p["production_ready"] is False
         and p["release_ready"] is False, "native fixture pins differ from previous source admission")
    need(old["lock_sha256"] == LOCK_SHA256 and old["sqlite"]["integrity"] == ARCHIVE_INTEGRITY
         and old["sqlite"]["source_archive_exact"] is True and old["sqlite"]["source_archive_members"] == 29
         and old["sqlite"]["source_archive_sha256"] == ARCHIVE_SHA256
         and old["sqlite"]["source_commit"] == SOURCE_COMMIT and old["sqlite"]["sqlite_defines"] == p["sqlite_defines"],
         "locked source or SQLite defines changed")
    rows = rows_by_name(p["all_members"])
    need(len(rows) == 29 and sum(r["size"] for r in rows.values()) == 10202618, "source inventory size/count drift")
    need(p["source_members"] == [f["path"] for f in old["sqlite"]["selected_files"]]
         and len(p["source_members"]) == 10 and all(
             {k: rows[f["path"]][k] for k in ("path", "size", "sha256")} == f for f in old["sqlite"]["selected_files"]),
         "selected compiler source input drift")
    need(p["wrapper_members"] == sorted(name for name in rows if name.startswith("lib/"))
         and len(p["wrapper_members"]) == 13 and all(name.endswith(".js") for name in p["wrapper_members"])
         and not set(p["source_members"]) & set(p["wrapper_members"]), "wrapper input drift")
    return p

def load_driver():
    raw = read_exact(ABI_DRIVER, ABI_DRIVER_SHA256, 128 * 1024)
    module = types.ModuleType("_tori_reviewed_node_abi_driver_sqlite_fixture")
    module.__file__ = str(ABI_DRIVER)
    # The exact already-reviewed fixture helper, not an ambient import.
    exec(compile(raw, str(ABI_DRIVER), "exec", dont_inherit=True), module.__dict__)
    for name in ("trusted_context", "isolated_env", "download", "manifest_identity",
                 "extract_headers", "load_reviewed_link_verifier", "verify_windows_inputs",
                 "windows_tools", "run", "exact", "file_row", "blocked_diagnostic"):
        need(callable(getattr(module, name, None)), "reviewed ABI helper contract differs")
    return module

def load_resolution_driver():
    raw = read_exact(RESOLUTION_DRIVER, RESOLUTION_DRIVER_SHA256, 128 * 1024)
    name = "_tori_exact_sqlite_resolution_observer"
    need(name not in sys.modules, "unexpected prior resolution helper")
    module = types.ModuleType(name)
    module.__file__ = str(RESOLUTION_DRIVER)
    sys.modules[name] = module
    try:
        exec(compile(raw, str(RESOLUTION_DRIVER), "exec", dont_inherit=True), module.__dict__)
    finally:
        sys.modules.pop(name, None)
    need(callable(getattr(module, "observe", None)), "reviewed resolution helper contract differs")
    return module


class NoRedirect(urllib.request.HTTPRedirectHandler):
    def redirect_request(self, *args, **kwargs):
        raise Refused("unexpected exact source archive redirect")

def download_archive():
    request = urllib.request.Request(ARCHIVE_URL, headers={"User-Agent": "Tori-reviewed-sqlite-source-fixture/1"})
    with urllib.request.build_opener(urllib.request.ProxyHandler({}), NoRedirect).open(request, timeout=60) as r:
        need(r.geturl() == ARCHIVE_URL, "unexpected exact source archive origin")
        chunks = []
        left = ARCHIVE_SIZE
        while left:
            chunk = r.read(min(left, 1024 * 1024))
            need(chunk, "source archive truncated")
            chunks.append(chunk)
            left -= len(chunk)
        need(not r.read(1), "source archive oversized")
    raw = b"".join(chunks)
    verify_archive_identity(raw)
    return raw

def verify_archive_identity(raw):
    need(len(raw) == ARCHIVE_SIZE and sha(raw) == ARCHIVE_SHA256 and
         "sha512-" + base64.b64encode(hashlib.sha512(raw).digest()).decode("ascii") == ARCHIVE_INTEGRITY,
         "exact previously reviewed lock archive differs")

def verify_members(raw, rows):
    """All member bytes verified before any source file is materialized."""
    expected = rows_by_name(rows)
    seen = {}
    with tarfile.open(fileobj=io.BytesIO(raw), mode="r:gz") as tar:
        for member in tar:
            need(member.name.startswith("package/"), "unreviewed source archive prefix")
            name = member.name[len("package/"):]
            need(name in expected and name not in seen and member.type == tarfile.REGTYPE
                 and not member.pax_headers and not member.issparse() and not member.linkname
                 and member.size == expected[name]["size"], "unreviewed linked/extra/changed source archive member")
            f = tar.extractfile(member)
            need(f is not None, "missing source archive member")
            with f:
                content = f.read(member.size + 1)
            need(len(content) == member.size and sha(content) == expected[name]["sha256"]
                 and hashlib.sha1(b"blob " + str(len(content)).encode("ascii") + b"\x00" + content).hexdigest()
                     == expected[name]["source_blob_sha1"], "archive member differs from immutable upstream text")
            # Exact reviewed UTF-8 text only. No binary/prebuild/map payload.
            content.decode("utf-8", errors="strict")
            need(b"\x00" not in content, "source archive member is not plain reviewed text")
            seen[name] = content
    need(set(seen) == set(expected), "archive member inventory incomplete")
    return seen

def materialize(root, names, members):
    need(not root.exists() and len(names) == len(set(names)) and all(safe_name(x) and x in members for x in names),
         "unreviewed extraction plan")
    root.mkdir()
    for name in names:
        dest = root / name
        dest.parent.mkdir(parents=True, exist_ok=True)
        with dest.open("xb") as f:
            f.write(members[name])

def recheck(driver, root, names, rows):
    wanted = set(names)
    found = {p.relative_to(root).as_posix() for p in root.rglob("*") if p.is_file()}
    need(found == wanted, "materialized source inventory changed")
    for name in names:
        row = rows[name]
        driver.exact(root / name, (row["size"], row["sha256"]))

def compile_plan(tools, headers, source, out, node_lib, kernel32, defines):
    common = ["/nologo", "/O2", "/DNDEBUG", "/DWIN32", "/MD", "/guard:cf", "/sdl", "/ZH:SHA_256"]
    sqlite_obj = out / "sqlite3.obj"
    addon_obj = out / "better_sqlite3.obj"
    addon = out / "better_sqlite3.node"
    return [
        ("compile-sqlite-amalgamation", [tools["cl"], "/TC", "/std:c11", *common,
          *("/D" + define for define in defines), "/c", source / "deps/sqlite3/sqlite3.c", "/Fo" + str(sqlite_obj)]),
        ("compile-locked-better-sqlite3", [tools["cl"], "/TP", "/std:c++20", "/Zc:__cplusplus", "/EHsc", *common,
          "/DBUILDING_NODE_EXTENSION", "/DNODE_GYP_MODULE_NAME=better_sqlite3",
          "/I" + str(headers), "/I" + str(source / "deps/sqlite3"),
          "/c", source / "src/better_sqlite3.cpp", "/Fo" + str(addon_obj)]),
        ("link-locked-better-sqlite3", [tools["link"], "/NOLOGO", "/DLL", "/MACHINE:X64",
          "/DYNAMICBASE", "/guard:cf", "/OUT:" + str(addon), addon_obj, sqlite_obj, node_lib, kernel32]),
    ]

def smoke_expected():
    return {"nodeVersion": "v24.24.0", "moduleABI": 137, "napiVersion": 10,
            "sqliteVersion": "3.50.2", "inMemoryOnly": True, "explicitNativeBinding": True,
            "fts5RoundTrip": True, "transactionRollback": True, "foreignKeysEnabled": True,
            "actualAppRuntimeVerified": False, "normalBindingResolutionVerified": False, "releaseReady": False}

def run_fixture(state):
    state["phase"] = "verify-reviewed-helper-and-hosted-context"
    driver = load_driver()
    commit = driver.trusted_context("windows-x64")
    need(platform.system() == "Windows" and platform.machine().lower() in ("amd64", "x86_64"),
         "actual Windows x64 native runner required")
    state["phase"] = "verify-exact-lock-and-source-pins"
    p = pins()
    read_exact(HERE.parent / "pnpm-lock.yaml", LOCK_SHA256, 2 * 1024**2)
    smoke = read_exact(SMOKE_PATH, SMOKE_SHA256, 32768)
    rows = rows_by_name(p["all_members"])
    # The reviewed Node import library verifier recursively hash-binds its
    # Windows held-handle reader before evaluating it.
    link_verifier = driver.load_reviewed_link_verifier()
    state["phase"] = "prepare-disposable-runner-temp"
    parent = Path(os.environ["RUNNER_TEMP"]).resolve(strict=True)
    records = []
    with tempfile.TemporaryDirectory(prefix="tori-locked-sqlite-fixture-", dir=parent) as tmp:
        root = Path(tmp)
        inputs = root / "inputs"
        inputs.mkdir()
        out = root / "out"
        out.mkdir()
        source = root / "source"
        wrapper = root / "wrapper"
        env = driver.isolated_env(root, "windows-x64")
        runtime_env = dict(env)  # no compiler PATH/INCLUDE/LIB or ambient NODE_PATH
        smoke_file = root / "smoke.cjs"
        with smoke_file.open("xb") as f:
            f.write(smoke)
        state["phase"] = "fetch-exact-locked-source"
        archive_raw = download_archive()
        state["phase"] = "verify-all-29-archive-members"
        data = verify_members(archive_raw, p["all_members"])
        materialize(source, p["source_members"], data)
        # Preserve the exact published manifest as inert package scope
        # (CommonJS). The smoke requires explicit lib/index.js and nativeBinding;
        # no npm script or ordinary package resolution is used.
        wrapper_files = [*p["wrapper_members"], "package.json"]
        materialize(wrapper, wrapper_files, data)
        recheck(driver, source, p["source_members"], rows)
        recheck(driver, wrapper, wrapper_files, rows)
        state["phase"] = "fetch-and-verify-signed-node-headers"
        manifest = driver.download(inputs, "SHASUMS256.txt", driver.MANIFEST)
        driver.manifest_identity(manifest.read_bytes())
        headers_archive = driver.download(inputs, "node-v24.24.0-headers.tar.xz", driver.HEADERS)
        headers = root / "headers"
        headers_proof = driver.extract_headers(headers_archive, headers)
        state["phase"] = "fetch-and-verify-signed-windows-node-link-inputs"
        node = driver.download(inputs, "win-x64/node.exe", driver.WINDOWS_EXE)
        node_lib = driver.download(inputs, "win-x64/node.lib", driver.WINDOWS_LIB)
        linked = driver.verify_windows_inputs(link_verifier, manifest, node, node_lib)
        need(linked.get("all_short_import_targets_equal_pe_exports") is True
             and linked.get("release_ready") is False, "reviewed Windows link input verification unavailable")
        state["phase"] = "observe-target-native-toolchain"
        tools, toolchain = driver.windows_tools(env)
        kernel32 = Path("C:/Program Files (x86)/Windows Kits/10/Lib/10.0.26100.0/um/x64/kernel32.lib")
        kernel32_pin = toolchain["selected_crt_sdk_libs"]["kernel32.lib"]
        need(kernel32_pin["name"] == "kernel32.lib" and driver.file_row(kernel32) ==
             {k: kernel32_pin[k] for k in ("size", "sha256")}, "observed SDK kernel32 input differs")
        state["phase"] = "compile-and-link-locked-source"
        plan = compile_plan(tools, headers, source, out, node_lib, kernel32, p["sqlite_defines"])
        for label, argv in plan:
            state["phase"] = label
            driver.run(label, argv, env, root, records, timeout=600)
        addon = out / "better_sqlite3.node"
        state["phase"] = "inspect-actual-pe-abi"
        inspected = driver.run("inspect-actual-pe-abi", [tools["dumpbin"], "/HEADERS", "/EXPORTS", addon],
                               env, root, records)
        need(re.search(r"8664 machine \(x64\)", inspected, re.I) and re.search(r"\bDLL\b", inspected)
             and re.search(r"(?<![A-Za-z0-9_])node_register_module_v137(?![A-Za-z0-9_])", inspected),
             "source-built AMD64 PE DLL ABI137 export missing")
        driver.run("inspect-imported-runtime-libraries", [tools["dumpbin"], "/DEPENDENTS", addon],
                   env, root, records)
        addon_row = driver.file_row(addon)
        state["phase"] = "recheck-source-wrapper-and-node-before-in-memory-load"
        recheck(driver, source, p["source_members"], rows)
        recheck(driver, wrapper, wrapper_files, rows)
        driver.exact(node, driver.WINDOWS_EXE)
        need(sha(smoke_file.read_bytes()) == SMOKE_SHA256, "owned smoke bytes changed")
        state["phase"] = "load-actual-sqlite-addon-in-memory-only"
        smoke_result = json.loads(driver.run("load-actual-sqlite-addon-in-memory-only",
            [node, smoke_file, wrapper / "lib/index.js", addon], runtime_env, root, records, timeout=120))
        need(smoke_result == smoke_expected(), "unexpected locked addon in-memory runtime result")
        state["phase"] = "recheck-addon-and-wrapper-after-load"
        need(driver.file_row(addon) == addon_row, "source-built addon changed during in-memory load")
        recheck(driver, wrapper, wrapper_files, rows)
        # Extend the same source-built component, without invoking normal
        # bindings or loading any package in this separate resolver child.
        state["phase"] = "load-exact-non-evaluating-resolution-helper"
        resolver = load_resolution_driver()
        resolution = resolver.observe(state, driver, root, runtime_env, node, addon,
                                      addon_row, data, verify_members, records)
        state["phase"] = "close-disposable-scratch"
        return {"schema_version": 1, "status": "verified-windows-locked-sqlite-component-only",
                "target": "windows-x64", "source_commit": commit, "locked_source_commit": SOURCE_COMMIT,
                "package": p["package"], "source_archive_sha256": ARCHIVE_SHA256,
                "source_archive_integrity": ARCHIVE_INTEGRITY, "lock_sha256": LOCK_SHA256,
                "archive_members_verified": 29, "compile_source_members": 10, "wrapper_members": 13,
                "exact_package_manifest_materialized": True, "package_lifecycle_executed": False,
                "node_inputs": linked, "header_inventory": headers_proof, "observed_toolchain": toolchain,
                "commands": records, "addon": {**addon_row, "required_export": "node_register_module_v137"},
                "synthetic_in_memory_smoke": smoke_result,
                "normal_binding_non_evaluating_path_observation": resolution,
                "target_source_compile_link_load_verified": True, "upstream_binary_crt_equivalent": False,
                "normal_binding_resolution_verified": False, "full_native_dependency_closure_verified": False,
                "production_toolchain_verified": False, "actual_app_runtime_verified": False,
                "installer_verified": False, "release_ready": False}

def main(argv=None):
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--target", required=True, choices=("windows-x64",))
    parser.parse_args(argv)
    state = {"phase": "verify-reviewed-helper-and-hosted-context"}
    try:
        print(json.dumps(run_fixture(state), sort_keys=True))
        return 0
    except Exception as exc:
        # Bound the diagnostic to phase/type; an arbitrary exception may
        # contain source text, environment paths, or a network response.
        print(json.dumps({"status": "blocked", "phase": state["phase"],
                          "error_type": type(exc).__name__, "release_ready": False}, sort_keys=True))
        return 2

if __name__ == "__main__":
    sys.exit(main())
