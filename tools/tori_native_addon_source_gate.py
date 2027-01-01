"""Read-only exact native addon source gate. Never compiles, loads or installs.

Source provenance is distinct from an npm lock artifact, compiler/SDK pin,
target ABI validation and runtime/install proof. Native CD remains blocked.
"""
import argparse
import hashlib
import json
import os
from pathlib import Path
import re
import stat
import struct
import sys

PINS_SHA256 = "d2ce3529d138f0cee631f08546261069ea3bb0956131fa010e26032fed0d75e9"
PINS_PATH = Path(__file__).resolve().with_name("tori_native_addon_source_pins.json")
TARGETS = ("macos-arm64", "windows-x64")
COMPONENTS = ("sqlite", "pty")
MAX_LEAF = 32 * 1024**2
MAX_TOTAL = 128 * 1024**2
MAX_COUNT = 3000
BLOCKED = ("native addon release blocked: PTY locked archive identity and curated-wrapper materializer admission, "
           "target-native compiler/SDK/import library pins and independent runtime proof are not verified")


class Blocked(ValueError):
    pass


def need(ok, message):
    if not ok:
        raise Blocked(message)


def canonical_hash(value):
    return hashlib.sha256(json.dumps(value, sort_keys=True, separators=(",", ":")).encode()).hexdigest()


def snapshot(info):
    return info.st_dev, info.st_ino, info.st_mode, info.st_nlink, info.st_size, info.st_mtime_ns, info.st_ctime_ns


def plain(info, *, directory=False):
    return ((stat.S_ISDIR(info.st_mode) if directory else stat.S_ISREG(info.st_mode) and info.st_nlink == 1)
            and not getattr(info, "st_file_attributes", 0) & getattr(stat, "FILE_ATTRIBUTE_REPARSE_POINT", 0x400))


def canonical_root(path):
    need(path.is_absolute() and path.resolve(strict=True) == path and plain(path.lstat(), directory=True),
         "source root must be canonical non-linked directory")
    return path


def file_record(path, *, prefix_bytes=0):
    before = path.lstat()
    need(path.is_absolute() and path.resolve(strict=True) == path and plain(before) and 0 < before.st_size <= MAX_LEAF,
         "invalid, linked, aliased or oversized source leaf")
    flags = os.O_RDONLY | getattr(os, "O_NOFOLLOW", 0) | getattr(os, "O_NONBLOCK", 0) | getattr(os, "O_BINARY", 0)
    with os.fdopen(os.open(path, flags), "rb") as handle:
        opened = os.fstat(handle.fileno())
        need(snapshot(before) == snapshot(opened), "source changed before read")
        h = hashlib.sha256()
        remain = before.st_size
        head = b""
        while remain:
            part = handle.read(min(remain, 1024 * 1024))
            need(part, "source truncated")
            if len(head) < prefix_bytes:
                head += part[:prefix_bytes-len(head)]
            h.update(part)
            remain -= len(part)
        need(not handle.read(1) and snapshot(before) == snapshot(os.fstat(handle.fileno())) == snapshot(path.lstat()),
             "source changed while reading")
    return {"size": before.st_size, "sha256": h.hexdigest()}, head


def pins():
    row, raw = file_record(PINS_PATH, prefix_bytes=1024*1024)
    need(row["size"] == len(raw) and row["sha256"] == PINS_SHA256, "source evidence pins changed: independent review required")
    p = json.loads(raw)
    need(p.get("schema_version") == 1 and p.get("approved_native_toolchains") == {} and
         p.get("production_native_candidate_approved") is False, "unreviewed production admission")
    curated = p["pty"]["curated_published_js"]
    files = curated["files"]
    need(curated["member_count"] == len(files) == 13 and
         len({x["path"] for x in files}) == 13 and sum(x["size"] for x in files) == curated["total_js_bytes"] == 54873 and
         all(re.fullmatch(r"lib/(?:[A-Za-z]+/)?[A-Za-z][A-Za-z0-9_]*\.js", x["path"]) and
             type(x["size"]) is int and 0 < x["size"] < 20000 and re.fullmatch(r"[0-9a-f]{64}", x["sha256"]) for x in files) and
         curated["exact_published_text_match"] is True and
         all(curated[key] is False for key in ("source_transpile_exact_match", "npm_archive_equivalent",
             "materializer_approved", "runtime_verified", "release_ready")),
         "unreviewed curated PTY wrapper metadata")
    return p


def verify_lock(path, p):
    row, _ = file_record(path)
    need(row["sha256"] == p["lock_sha256"], "committed dependency lock changed: independent source review required")


def safe_relative(name):
    return bool(re.fullmatch(r"[A-Za-z0-9_@.+/-]{1,240}", name)) and all(
        part not in ("", ".", "..") and not part.endswith(".") and len(part) <= 120 for part in name.split("/"))


def inventory(root):
    root = canonical_root(root)
    original = root.lstat()
    rows, dirs, case = [], set(), set()
    pending, total = [root], 0
    while pending:
        path = pending.pop()
        before = path.lstat()
        need(plain(before, directory=True) and path.resolve(strict=True) == path, "linked source parent")
        for entry in sorted(path.iterdir()):
            name = entry.relative_to(root).as_posix()
            need(safe_relative(name) and name.casefold() not in case, "unsafe or case-aliased source member")
            case.add(name.casefold())
            need(len(case) <= 10000, "source directory inventory exceeds bound")
            info = entry.lstat()
            if plain(info, directory=True):
                dirs.add(name)
                pending.append(entry)
            else:
                need(plain(info) and len(rows) < MAX_COUNT, "source member is linked, special or excessive")
                row, _ = file_record(entry)
                total += row["size"]
                need(total <= MAX_TOTAL, "source inventory exceeds size bound")
                rows.append({"path": name, **row})
        need(snapshot(before) == snapshot(path.lstat()), "changed source directory")
    need(snapshot(original) == snapshot(root.lstat()), "changed source root")
    rows.sort(key=lambda row: row["path"])
    expected_dirs = {str(parent) for row in rows for parent in Path(row["path"]).parents if str(parent) != "."}
    # Use POSIX names even on Windows, where Path uses native separator.
    expected_dirs = {x.replace("\\", "/") for x in expected_dirs}
    need(dirs == expected_dirs, "unexpected empty or missing source directory")
    return rows


def verify_inputs(component, source_root, header_root, lock, p):
    need(component in COMPONENTS, "unreviewed native component")
    verify_lock(lock, p)
    entry = p[component]
    checked = inventory(source_root)
    need(checked == entry["selected_files"] and canonical_hash(checked) == entry["inventory_sha256"],
         "exact selected source inputs differ or contain extra files")
    headers = inventory(header_root)
    need(len(headers) == p["node"]["header_count"] and canonical_hash(headers) == p["node"]["header_inventory_sha256"],
         "exact signed Node header inventory differs")
    # A static input fact, not a claim that an addon was built or loaded.
    header_pin = next(row for row in headers if row["path"] == "node_version.h")
    header_record, header_raw = file_record(header_root / "node_version.h", prefix_bytes=MAX_LEAF)
    need(header_record == {k: header_pin[k] for k in ("size", "sha256")}, "Node ABI header changed")
    header = header_raw.decode("utf-8")
    need(re.search(r"(?m)^#define NODE_MODULE_VERSION 137$", header) and
         re.search(r"(?m)^#define NODE_API_SUPPORTED_VERSION_MAX 10$", header), "unexpected Node ABI header")
    return {"status": "verified-selected-source-inputs", "component": component,
            "source_commit": entry["source_commit"], "source_inventory_sha256": entry["inventory_sha256"],
            "source_members": len(checked), "headers_inventory_sha256": p["node"]["header_inventory_sha256"],
            "headers_members": len(headers), "node_module_abi": 137, "max_napi": 10,
            "source_archive_exact": entry["source_archive_exact"], "runtime_verified": False,
            "native_build_verified": False, "production_ready": False, "release_ready": False}


def command(tool, *argv):
    return {"reviewed_tool_id": tool, "argv": list(argv)}


def build_plan(target, component, p):
    need(target in TARGETS and component in COMPONENTS, "unreviewed target/component")
    # Relative paths denote a future CI-owned workspace whose exact contents
    # have passed verify_inputs. @ tokens require independent tool/SDK pins;
    # no ambient PATH, shell evaluation, invocation or mutable env is allowed.
    headers = "node-headers"
    source = "source"
    out = "out"
    compile_steps = []
    artifacts = []
    if target == "macos-arm64":
        common = ["-arch", "arm64", "-mmacosx-version-min=13.5", "-isysroot", "@verified-macos-sdk",
                  "-O3", "-DNDEBUG", "-fPIC"]
        if component == "sqlite":
            compile_steps = [
                command("apple-clang", "-std=c99", "-w", *common, *("-D"+x for x in p["sqlite"]["sqlite_defines"]),
                        "-c", source+"/deps/sqlite3/sqlite3.c", "-o", out+"/sqlite3.o"),
                command("apple-clang++", "-std=c++20", "-stdlib=libc++", *common, "-DBUILDING_NODE_EXTENSION",
                        "-DNODE_GYP_MODULE_NAME=better_sqlite3", "-I"+headers, "-I"+source+"/deps/sqlite3",
                        "-c", source+"/src/better_sqlite3.cpp", "-o", out+"/better_sqlite3.o"),
                command("apple-clang++", *common, "-bundle", "-undefined", "dynamic_lookup", "-stdlib=libc++",
                        "-o", out+"/better_sqlite3.node", out+"/better_sqlite3.o", out+"/sqlite3.o"),
            ]
            artifacts = [{"path": "better_sqlite3.node", "format": "Mach-O ARM64 bundle", "required_export": "_node_register_module_v137"}]
        else:
            compile_steps = [
                command("apple-clang++", "-std=c++20", "-stdlib=libc++", *common, "-O2", "-Wall", "-D_FORTIFY_SOURCE=2",
                        "-DNAPI_CPP_EXCEPTIONS", "-DNAPI_VERSION=10", "-DNODE_GYP_MODULE_NAME=pty", "-DBUILDING_NODE_EXTENSION",
                        "-I"+headers, "-I"+source+"/node-addon-api", "-c", source+"/node-pty/src/unix/pty.cc", "-o", out+"/pty.o"),
                command("apple-clang++", *common, "-bundle", "-undefined", "dynamic_lookup", "-stdlib=libc++",
                        "-o", out+"/pty.node", out+"/pty.o"),
                command("apple-clang++", "-std=c++20", "-arch", "arm64", "-mmacosx-version-min=13.5",
                        "-isysroot", "@verified-macos-sdk", "-O2", source+"/node-pty/src/unix/spawn-helper.cc", "-o", out+"/spawn-helper"),
            ]
            artifacts = [{"path": "pty.node", "format": "Mach-O ARM64 bundle", "required_exports": ["_napi_register_module_v1", "_node_api_module_get_api_version_v1"], "required_napi": 10},
                         {"path": "spawn-helper", "format": "Mach-O ARM64 executable", "installed_executable_mode_required": True}]
        platform_policy = "macOS 13.5+, reviewed Apple Xcode >=16.1/.SDK/compiler/linker bytes and independent native Mach-O ABI inspection"
    else:
        # Source-only candidate recipe: explicit /MD consistency, not a claim
        # of upstream artifact/CRT reproducibility. Exact SDK/CRT/Node import
        # library and native compiler version must be independently approved.
        common = ["/nologo", "/O2", "/DNDEBUG", "/MD", "/guard:cf", "/sdl", "/ZH:SHA_256"]
        if component == "sqlite":
            compile_steps = [
                command("msvc-cl-x64", "/TC", "/std:c11", *common, *("/D"+x for x in p["sqlite"]["sqlite_defines"]),
                        "/c", source+"/deps/sqlite3/sqlite3.c", "/Fo"+out+"/sqlite3.obj"),
                command("msvc-cl-x64", "/TP", "/std:c++20", "/EHsc", *common, "/DBUILDING_NODE_EXTENSION",
                        "/DNODE_GYP_MODULE_NAME=better_sqlite3", "/I"+headers, "/I"+source+"/deps/sqlite3",
                        "/c", source+"/src/better_sqlite3.cpp", "/Fo"+out+"/better_sqlite3.obj"),
                command("msvc-link-x64", "/NOLOGO", "/DLL", "/MACHINE:X64", "/DYNAMICBASE", "/guard:cf",
                        "/OUT:"+out+"/better_sqlite3.node", out+"/better_sqlite3.obj", out+"/sqlite3.obj", "@verified-node-import-lib"),
            ]
            artifacts = [{"path": "better_sqlite3.node", "format": "PE64 AMD64 DLL", "required_export": "node_register_module_v137"}]
        else:
            # Only the two verified modern ConPTY source targets; legacy
            # winpty implementation and vendor conpty DLL remain held.
            for target_name, files, libraries in (
                ("conpty", ("conpty.cc", "path_util.cc"), ("shlwapi.lib",)),
                ("conpty_console_list", ("conpty_console_list.cc",), ()),
            ):
                objs = []
                for file in files:
                    obj = out+"/"+target_name+"-"+file+".obj"
                    compile_steps.append(command("msvc-cl-x64", "/TP", "/std:c++20", "/EHsc", *common,
                                                 "/DNAPI_CPP_EXCEPTIONS", "/DNAPI_VERSION=10", "/DBUILDING_NODE_EXTENSION",
                                                 "/DNODE_GYP_MODULE_NAME="+target_name, "/I"+headers, "/I"+source+"/node-addon-api",
                                                 "/c", source+"/node-pty/src/win/"+file, "/Fo"+obj))
                    objs.append(obj)
                compile_steps.append(command("msvc-link-x64", "/NOLOGO", "/DLL", "/MACHINE:X64", "/DYNAMICBASE", "/guard:cf",
                                             "/OUT:"+out+"/"+target_name+".node", *objs, "@verified-node-import-lib", *libraries))
                artifacts.append({"path": target_name+".node", "format": "PE64 AMD64 DLL", "required_exports": ["napi_register_module_v1", "node_api_module_get_api_version_v1"], "required_napi": 10})
        platform_policy = "Windows x64, reviewed VS2022 native toolchain/SDK/CRT/Node import-library bytes; independent PE export/ABI and OS support review"
    holds = ["target-native compiler, linker and SDK digest pins unavailable", "no independently verified target-native output or ABI inspection",
             "no runtime/installation/redistribution proof"]
    if target == "windows-x64":
        holds += ["exact Node import library/CRT and Windows link inputs not independently approved"]
    if component == "pty":
        holds += ["npm lock archive equivalence unproven (selected dual-CDN source members are not archive inclusion proof)",
                  "prior source transpilation reproduced 0/13 published wrappers; 13 exact published text members separately verified but not admitted to a runtime materializer"]
        if target == "windows-x64":
            holds += ["complete legacy WinPTY source closure missing; optional bundled ConPTY DLL/OpenConsole and prebuild assets excluded",
                      "OS ConPTY-only policy requires independent actual route and runtime review"]
    result = {"status": "blocked-source-only-native-plan", "component": component, "target": target,
            "node_version": p["node"]["version"], "node_module_abi": p["node"]["module_abi"],
            "napi_max": p["node"]["napi_max"], "source_archive_exact": p[component]["source_archive_exact"],
            "source_inventory_sha256": p[component]["inventory_sha256"], "header_inventory_sha256": p["node"]["header_inventory_sha256"],
            "toolchain_policy": platform_policy, "approved_toolchain": False, "compiler_argv_plan": compile_steps,
            "expected_compile_outputs": artifacts, "holds": holds, "output_created": False,
            "build_authorized": False, "native_build_verified": False, "runtime_verified": False, "release_ready": False}
    if component == "pty":
        curated = p["pty"]["curated_published_js"]
        # Previously observed exact bytes, not a new acquisition/recheck by
        # plan and not an npm archive, installed closure or release proof.
        result["published_wrapper_text_evidence"] = {
            "proof_sha256": curated["proof_sha256"], "member_count": curated["member_count"],
            "total_js_bytes": curated["total_js_bytes"], "exact_published_text_match": True,
            "source_transpile_exact_match": False, "npm_archive_equivalent": False,
            "materializer_approved": False, "runtime_verified": False,
        }
    return result


def recheck_prior_linux(component, artifact, p):
    """Only rebind the exact prior pre-reviewed binary, not arbitrary ELF."""
    need(component in COMPONENTS, "unreviewed native component")
    pin = p[component]["linux_compile_only"]
    digest, head = file_record(artifact, prefix_bytes=64)
    need(digest == {k: pin[k] for k in ("size", "sha256")}, "prior exact compile-only artifact bytes differ")
    need(len(head) == 64 and head[:6] == b"\x7fELF\x02\x01" and struct.unpack_from("<HH", head, 16) == (3, 62),
         "prior artifact is not ELF64 x86-64 shared object")
    return {"status": "verified-prior-linux-compile-only-bytes", "component": component, "target": "linux-x64",
            **digest, "prior_proof_sha256": pin["proof_sha256"], "registration_symbol_from_prior_static_review": pin["registration_symbol"],
            "node_module_abi": pin["module_abi"], "minimum_elf_versions_from_prior_static_review": pin["elf_version_requirements"],
            "source_archive_exact": p[component]["source_archive_exact"], "distribution_compatible": False,
            "addon_loaded": False, "runtime_verified": False, "release_ready": False}


def main(argv=None):
    argv = list(sys.argv[1:] if argv is None else argv)
    # No flags, source, toolchain or artifact paths touched on these commands.
    if argv and argv[0] in ("readiness", "build", "verify-release-candidate"):
        print(json.dumps({"status": "blocked", "release_ready": False, "reason": BLOCKED}))
        return 2
    parser = argparse.ArgumentParser(description=__doc__)
    sub = parser.add_subparsers(dest="action", required=True)
    for cmd in ("plan", "verify-source", "recheck-linux"):
        x = sub.add_parser(cmd)
        x.add_argument("--component", choices=COMPONENTS, required=True)
        x.add_argument("--lock", type=Path, required=True)
        if cmd == "plan":
            x.add_argument("--target", choices=TARGETS, required=True)
        if cmd == "verify-source":
            x.add_argument("--source-root", type=Path, required=True)
            x.add_argument("--headers-root", type=Path, required=True)
        if cmd == "recheck-linux":
            x.add_argument("--artifact", type=Path, required=True)
    args = parser.parse_args(argv)
    try:
        p = pins()
        verify_lock(args.lock, p)
        if args.action == "plan":
            result = build_plan(args.target, args.component, p)
        elif args.action == "verify-source":
            result = verify_inputs(args.component, args.source_root, args.headers_root, args.lock, p)
        else:
            result = recheck_prior_linux(args.component, args.artifact, p)
        print(json.dumps(result, sort_keys=True))
        return 0
    except (Blocked, OSError, ValueError, TypeError, KeyError) as exc:
        print(json.dumps({"status": "blocked", "release_ready": False, "reason": str(exc) if isinstance(exc, Blocked) else "invalid or unavailable source evidence"}))
        return 2


if __name__ == "__main__":
    sys.exit(main())
