"""Assemble or verify an inert, private backend inventory; never launch/install.

Trust boundary: Linux-only, owner-controlled, stable input roots and externally
reviewed receipt SHA256s supplied by the caller. These are receipt bindings, not
signature verification, compiler attestation, ABI/linking or runtime validation.
Every staged file is data-only mode 0600, every directory 0700. No subprocess,
package-manager, network, provider, legacy packaging, or publication operation.
Failed assembly may leave a partial private directory; it cannot be verified.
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

TARGETS = {
    "linux-x64": ("linux", "amd64", "linux-x64", ".tar.xz", "ELF64", "x86_64", "EXEC"),
    "macos-arm64": ("darwin", "arm64", "darwin-arm64", ".tar.gz", "Mach-O64", "ARM64", "MH_EXECUTE"),
    "windows-x64": ("windows", "amd64", "win-x64", ".zip", "PE32+", "x86_64", "EXE"),
}
NODE_VERSION = "24.24.0"
NODE_ABI = 137
MAX_RECEIPT = 16 * 1024 * 1024
MAX_PAYLOAD = 256 * 1024 * 1024
MAX_STAGE_BYTES = 512 * 1024 * 1024
MAX_FILES = 512
HEX40 = re.compile(r"[a-f0-9]{40}\Z")
HEX64 = re.compile(r"[a-f0-9]{64}\Z")
VERSION = re.compile(r"(0|[1-9][0-9]{0,4})\.(0|[1-9][0-9]{0,4})\.(0|[1-9][0-9]{0,4})(?:-dev)?\Z")
CHUNK = re.compile(r"lib/chunk-[A-Z2-7]{8}\.mjs\Z")
WORKERS = {f"lib/{name}.worker.js" for name in (
    "messageScan", "embedding", "whisper", "jpegEncoder", "presentationCompiler",
    "presentationRenderer", "presentationMaterialExtractor")}
PACKAGE_SPECIFIER = re.compile(r"(?:@[A-Za-z0-9_.-]+/)?[A-Za-z0-9_.-]+(?:/[A-Za-z0-9_.-]+)*\Z")
GO_MISSING = ["node-runtime", "node-server", "node-workers", "native-dependencies"]
COMPILE_MISSING = ["dependency-closure", "native-dependencies", "node-runtime", "runtime-validation"]
COMMON_MISSING = ["dependency-closure", "native-dependencies", "runtime-validation",
                  "native-desktop-app", "installation-validation", "signing-notarization",
                  "redistribution-review", "release-approval"]
NATIVE_MINIMUM = {"better-sqlite3", "node-pty", "@fugood/whisper.node",
                  "@napi-rs/canvas", "onnxruntime-node", "sharp"}


class StageError(Exception):
    pass


def require(condition, detail):
    if not condition:
        raise StageError(detail)


def exact(obj, fields, detail):
    require(isinstance(obj, dict) and set(obj) == set(fields.split()), detail)


def matching(value, rx, detail):
    require(isinstance(value, str) and rx.fullmatch(value), detail)
    return value


def size_ok(n):
    return type(n) is int and 0 < n <= MAX_PAYLOAD


def version_ok(v):
    match = VERSION.fullmatch(v) if isinstance(v, str) else None
    return bool(match and any(int(p) for p in match.groups())
                and all(int(p) <= 65535 for p in match.groups()))


def canonical_path(value, kind):
    require(sys.platform.startswith("linux"), "private stage builder requires Linux")
    raw = os.fspath(value)
    require(isinstance(raw, str) and os.path.isabs(raw) and raw == os.path.normpath(raw)
            and not raw.startswith("//"), "absolute canonical path required")
    p = Path(raw)
    try:
        st = p.lstat()
        require(p.resolve(strict=True) == p, "path has symlink or alias ancestor")
    except (OSError, RuntimeError) as exc:
        raise StageError("missing or invalid explicit input path") from exc
    require(st.st_uid == os.geteuid() and not (st.st_mode & 0o022),
            "input must be owner-controlled")
    require((kind == "dir" and stat.S_ISDIR(st.st_mode)) or
            (kind == "file" and stat.S_ISREG(st.st_mode) and st.st_nlink == 1),
            "input must be a regular single-link file or directory")
    return p


def mode(path, expected):
    require(stat.S_IMODE(path.lstat().st_mode) == expected,
            "unexpected mode for " + path.name)


def inventory(root, expected, *, stage=False):
    """Exact files and implicit directories; no symlinks, extras or case aliases."""
    root = canonical_path(root, "dir")
    mode(root, 0o700)
    directories = {str(p) for f in expected for p in Path(f).parents if str(p) != "."}
    seen_files, seen_dirs = set(), set()
    # Do not follow directory links. Reject unexpected names before descending.
    todo = [root]
    while todo:
        parent = todo.pop()
        for p in parent.iterdir():
            rel = p.relative_to(root).as_posix()
            s = p.lstat()
            require(len(seen_files) + len(seen_dirs) <= MAX_FILES + 8,
                    "stage inventory exceeds bound")
            if rel in directories:
                require(stat.S_ISDIR(s.st_mode), "expected directory is not regular directory")
                canonical_path(p, "dir")
                mode(p, 0o700)
                seen_dirs.add(rel)
                todo.append(p)
            else:
                require(rel in expected and rel not in seen_files, "unexpected staged path: " + rel)
                canonical_path(p, "file")
                if stage:
                    mode(p, 0o600)
                seen_files.add(rel)
    require(seen_files == set(expected) and seen_dirs == directories, "missing stage payload or directory")
    return root


def open_input(path):
    p = canonical_path(path, "file")
    fd = os.open(p, os.O_RDONLY | os.O_NOFOLLOW | os.O_NONBLOCK)
    f = os.fdopen(fd, "rb")
    try:
        s = os.fstat(f.fileno())
        require(stat.S_ISREG(s.st_mode) and s.st_nlink == 1 and s.st_uid == os.geteuid()
                and not (s.st_mode & 0o022), "invalid opened file")
        require(os.path.samestat(s, p.lstat()), "input changed while opening")
        return f
    except Exception:
        f.close()
        raise


def snapshot(f):
    st = os.fstat(f.fileno())
    return (st.st_dev, st.st_ino, st.st_size, st.st_mtime_ns, st.st_ctime_ns, st.st_mode)


def duplicate_safe(pairs):
    d, folded = {}, set()
    for k, v in pairs:
        require(k.casefold() not in folded, "duplicate or case-aliased JSON property")
        d[k] = v
        folded.add(k.casefold())
    return d


def read_json(path, digest=None):
    with open_input(path) as f:
        before = snapshot(f)
        require(0 < before[2] <= MAX_RECEIPT, "receipt size outside bounds")
        data = f.read(MAX_RECEIPT + 1)
        require(len(data) == before[2] and before == snapshot(f), "receipt changed during read")
    if digest is not None:
        matching(digest, HEX64, "expected receipt SHA256 required")
        require(hashlib.sha256(data).hexdigest() == digest, "receipt SHA256 mismatch")
    try:
        return json.loads(data.decode("utf-8"), object_pairs_hook=duplicate_safe,
                          parse_constant=lambda _: (_ for _ in ()).throw(StageError("non-finite JSON")))
    except (UnicodeError, ValueError, RecursionError) as exc:
        raise StageError("invalid receipt JSON") from exc


def artifact(role, path, digest, size):
    matching(digest, HEX64, "invalid payload SHA256")
    require(size_ok(size), "payload size outside bounds")
    return {"role": role, "path": path, "sha256": digest, "size": size, "mode": "0600"}


def validate_file_row(row, role, path):
    exact(row, "role path sha256 size", "invalid payload row")
    require(row["role"] == role and row["path"] == path, "wrong payload role/path")
    return artifact(role, path, row["sha256"], row["size"])


def validate_header(f, target):
    goos = TARGETS[target][0]
    h = f.read(64)
    if goos == "linux":
        require(len(h) >= 64 and h[:6] == b"\x7fELF\x02\x01" and
                struct.unpack_from("<H", h, 16)[0] == 2 and
                struct.unpack_from("<H", h, 18)[0] == 62, "wrong ELF64 executable target")
    elif goos == "darwin":
        require(len(h) >= 32 and h[:4] == b"\xcf\xfa\xed\xfe" and
                struct.unpack_from("<I", h, 4)[0] == 0x0100000C and
                struct.unpack_from("<I", h, 12)[0] == 2, "wrong Mach-O ARM64 executable target")
    else:
        require(len(h) == 64 and h[:2] == b"MZ", "missing PE executable header")
        off = struct.unpack_from("<I", h, 60)[0]
        require(64 <= off <= min(1024 * 1024, os.fstat(f.fileno()).st_size - 26),
                "invalid PE header offset")
        f.seek(off)
        pe = f.read(26)
        require(pe[:4] == b"PE\0\0" and struct.unpack_from("<H", pe, 4)[0] == 0x8664
                and struct.unpack_from("<H", pe, 24)[0] == 0x20b
                and struct.unpack_from("<H", pe, 22)[0] & 0x2
                and not struct.unpack_from("<H", pe, 22)[0] & 0x2000,
                "wrong PE32+ x64 executable target")
    f.seek(0)


def copy_or_check(source, row, target, destination=None, required_mode=None):
    source = canonical_path(source, "file")
    with open_input(source) as f:
        before = snapshot(f)
        require(before[2] == row["size"], "payload size mismatch: " + row["path"])
        if required_mode is not None:
            require(stat.S_IMODE(before[-1]) == required_mode, "wrong input payload mode")
        if row["role"] in {"go-backend", "node-runtime"}:
            validate_header(f, target)
        out = None
        try:
            if destination is not None:
                fd = os.open(destination, os.O_WRONLY | os.O_CREAT | os.O_EXCL | os.O_NOFOLLOW, 0o600)
                out = os.fdopen(fd, "wb")
                os.fchmod(out.fileno(), 0o600)
            digest = hashlib.sha256()
            remaining = row["size"]
            while remaining:
                data = f.read(min(1024 * 1024, remaining))
                require(data, "payload truncated")
                digest.update(data)
                if out:
                    out.write(data)
                remaining -= len(data)
            require(not f.read(1) and snapshot(f) == before, "payload changed during read")
            require(digest.hexdigest() == row["sha256"], "payload SHA256 mismatch: " + row["path"])
        finally:
            if out:
                out.close()


def load_go(root, proof, target, version, commit):
    require(isinstance(proof, dict) and proof.get("source_commit") == commit
            and proof.get("build_version_input") == version and proof.get("backend_started") is False
            and proof.get("native_runtime_verified") is False and proof.get("release_ready") is False,
            "Go proof does not bind selected source/version or is not compile-only")
    goos, arch = TARGETS[target][:2]
    info = proof.get("buildinfo")
    require(isinstance(info, dict) and info.get("goos") == goos and info.get("goarch") == arch
            and info.get("module") == "github.com/yetone/alma/server-go"
            and info.get("package") == "github.com/yetone/alma/server-go/cmd/alma-server"
            and info.get("cgo_enabled") is False and info.get("trimpath") is True
            and info.get("embedded_version_verified") is False
            and isinstance(info.get("go_version"), str)
            and re.fullmatch(r"go1\.\d+\.\d+", info["go_version"]), "unexpected Go build proof")
    path = "bin/tori-server.exe" if goos == "windows" else "bin/tori-server"
    root = inventory(root, {path, "backend-manifest.json"})
    manifest = proof.get("manifest")
    exact(manifest, "schema_version status release_ready target version source_commit files missing",
          "invalid Go manifest schema")
    require(type(manifest["schema_version"]) is int and manifest["schema_version"] == 1
            and manifest["status"] == "incomplete" and manifest["release_ready"] is False
            and manifest["target"] == target and manifest["version"] == version
            and manifest["source_commit"] == commit and manifest["missing"] == GO_MISSING
            and isinstance(manifest["files"], list) and len(manifest["files"]) == 1,
            "invalid Go-only stage manifest")
    require(json.dumps(read_json(root / "backend-manifest.json"), sort_keys=True) ==
            json.dumps(manifest, sort_keys=True), "Go stage/receipt manifest mismatch")
    row = validate_file_row(manifest["files"][0], "go-backend", path)
    return [(row, root / path, 0o700)]


def load_node(root, proof, target):
    require(isinstance(proof, dict) and type(proof.get("schema_version")) is int
            and proof.get("schema_version") == 1 and proof.get("status") == "private-inputs-only"
            and proof.get("node_version") == NODE_VERSION
            and proof.get("node_module_abi_declared_by_exact_source") == NODE_ABI
            and all(proof.get(k) is False for k in
                    ("runtime_executed", "npm_executed", "npm_extracted", "release_ready")),
            "Node receipt is not the selected private input")
    matching(proof.get("source_commit"), HEX40, "missing Node source commit")
    # Bind the reviewed signed-input receipt shape; no signature check is performed here.
    for k in ("manifest_sha256", "keyring_sha256"):
        matching(proof.get(k), HEX64, "missing Node signed-input evidence")
    for k in ("signed_source_tag_sha1", "keyring_source_commit"):
        matching(proof.get(k), HEX40, "missing Node signed-input evidence")
    fingerprints = [proof.get(k) for k in ("clearsigned_fingerprint",
        "detached_signature_fingerprint", "source_tag_signature_fingerprint")]
    require(all(isinstance(f, str) and re.fullmatch(r"[A-F0-9]{40}", f)
                for f in fingerprints) and len(set(fingerprints)) == 1,
            "missing or conflicting reviewed Node signing fingerprints")
    matching(proof.get("source_license_sha256"), HEX64, "missing Node source license hash")
    require(size_ok(proof.get("source_license_bytes")), "invalid Node source license size")
    outputs = proof.get("outputs")
    require(isinstance(outputs, list) and 0 < len(outputs) <= len(TARGETS)
            and all(isinstance(x, dict) and isinstance(x.get("target"), str)
                    and x["target"] in TARGETS for x in outputs),
            "invalid Node target outputs")
    require(len({x["target"] for x in outputs}) == len(outputs), "duplicate Node target")
    selected = [x for x in outputs if x["target"] == target]
    require(len(selected) == 1, "selected Node target missing")
    selected = selected[0]
    goos, _, tag, ext, fmt, machine, kind = TARGETS[target]
    ar = f"node-v{NODE_VERSION}-{tag}"
    require(selected.get("archive") == ar + ext, "wrong Node archive name")
    matching(selected.get("archive_sha256"), HEX64, "invalid Node archive hash")
    header = selected.get("header")
    require(isinstance(header, dict) and header.get("format") == fmt
            and header.get("machine") == machine and header.get("type") == kind,
            "unexpected Node release architecture proof")
    require(selected.get("license_matches_after_crlf_normalization") is True,
            "Node license mismatch")
    filename = "node.exe" if goos == "windows" else "node"
    root = inventory(root, {filename, "LICENSE"})
    arc_path = filename if goos == "windows" else "bin/node"
    entries = selected.get("selected")
    require(isinstance(entries, dict) and set(entries) == {ar + "/" + arc_path, ar + "/LICENSE"},
            "unexpected selected Node archive files")
    result = []
    for arc, name, role, destination in (
        (arc_path, filename, "node-runtime", "bin/" + filename),
        ("LICENSE", "LICENSE", "node-license", "licenses/node/LICENSE"),
    ):
        row = entries[ar + "/" + arc]
        exact(row, "archive_executable_mode bytes file private_mode sha256", "invalid Node payload row")
        require(row["file"] == name and row["private_mode"] == "0600"
                and row["archive_executable_mode"] is (name == filename and goos != "windows"),
                "Node payload filename/mode mismatch")
        if name == "LICENSE" and goos != "windows":
            require(selected.get("license_exact_tagged_source") is True
                    and row["sha256"] == proof["source_license_sha256"]
                    and row["bytes"] == proof["source_license_bytes"], "Node license not bound to source")
        result.append((artifact(role, destination, row["sha256"], row["bytes"]), root / name, 0o600))
    return result, {"node_version": NODE_VERSION, "declared_node_module_abi": NODE_ABI,
                    "node_source_commit": proof["source_commit"],
                    "node_archive_sha256": selected["archive_sha256"]}


def role_for(path):
    if path == "lib/server.mjs":
        return "node-server"
    if isinstance(path, str) and CHUNK.fullmatch(path):
        return "node-chunk"
    if isinstance(path, str) and path in WORKERS:
        return "node-worker"
    raise StageError("unexpected compiled file path")


def canonical_list(values, label, validate):
    require(isinstance(values, list) and len(values) <= 4096
            and all(isinstance(x, str) and validate(x) for x in values), "invalid " + label)
    require(values == sorted(set(values)), "duplicate or unsorted " + label)
    return values


def specifier(s):
    return bool(len(s) <= 256 and PACKAGE_SPECIFIER.fullmatch(s)
                and all(x not in (".", "..") and not x.startswith(".") for x in s.split("/")))


def package_root(s):
    return "/".join(s.split("/")[:2]) if s.startswith("@") else s.split("/")[0]


def load_compile(root, proof, target, version, commit):
    exact(proof, "schema_version source_commit target version files missing dependency_closure runtime_executed release_ready",
          "invalid compile receipt schema")
    require(type(proof["schema_version"]) is int and proof["schema_version"] == 1
            and proof["source_commit"] == commit and proof["target"] == target == "linux-x64"
            and proof["version"] == version and proof["runtime_executed"] is False
            and proof["release_ready"] is False and proof["missing"] == COMPILE_MISSING,
            "compile receipt is not bound to selected Linux source/target/version")
    rows = proof["files"]
    require(isinstance(rows, list) and 9 <= len(rows) <= MAX_FILES - 4,
            "invalid compiled payload count")
    result = []
    for row in rows:
        require(isinstance(row, dict), "invalid compile row")
        path = row.get("path")
        role = role_for(path)
        result.append((validate_file_row(row, role, path), Path(root) / path, 0o600))
    paths = [row["path"] for row, _, _ in result]
    require(paths == sorted(set(paths)), "duplicate or unsorted compile payload")
    require({"lib/server.mjs"} | WORKERS <= set(paths)
            and any(CHUNK.fullmatch(p) for p in paths), "missing server/chunk/worker")
    inventory(root, set(paths))
    closure = proof["dependency_closure"]
    exact(closure, "resolution_complete external_specifiers unresolved_specifiers native_dependencies local_edges",
          "invalid dependency closure schema")
    require(closure["resolution_complete"] is False, "dependency closure must remain unresolved")
    external = canonical_list(closure["external_specifiers"], "external specifiers", specifier)
    unresolved = canonical_list(closure["unresolved_specifiers"], "unresolved specifiers", specifier)
    native = canonical_list(closure["native_dependencies"], "native dependencies", specifier)
    require(external and external == unresolved, "all declared external specifiers must remain unresolved")
    require(NATIVE_MINIMUM <= set(native) and all(package_root(x) == x for x in native),
            "native dependency roots missing or invalid")
    edges = closure["local_edges"]
    require(isinstance(edges, dict) and set(edges) == set(paths), "local edge sources differ from compiled files")
    for p in paths:
        canonical_list(edges[p], "local edges", lambda v: v in paths)
    reached = set()
    pending = ["lib/server.mjs", *sorted(WORKERS)]
    while pending:
        p = pending.pop()
        if p not in reached:
            reached.add(p)
            pending.extend(edges[p])
    require(reached == set(paths), "compiled chunk not reachable by declared local edges")
    # This verifies receipt consistency, never claims the compiler graph exhaustive.
    return result, closure


def plan(*, target, version, commit, go_root, go_receipt, go_sha,
         node_root, node_receipt, node_sha, compile_root=None, compile_receipt=None, compile_sha=None):
    require(isinstance(target, str) and target in TARGETS, "unsupported target")
    matching(commit, HEX40, "expected Tori commit required")
    require(version_ok(version), "invalid Tori version")
    matching(go_sha, HEX64, "expected Go receipt SHA256 required")
    matching(node_sha, HEX64, "expected Node receipt SHA256 required")
    rows = load_go(go_root, read_json(go_receipt, go_sha), target, version, commit)
    nr, node_meta = load_node(node_root, read_json(node_receipt, node_sha), target)
    rows.extend(nr)
    missing = list(COMMON_MISSING)
    receipts = {"go": go_sha, "node_input": node_sha}
    supplied = [x is not None for x in (compile_root, compile_receipt, compile_sha)]
    require(all(supplied) or not any(supplied), "complete compile root/receipt/hash required")
    if all(supplied):
        matching(compile_sha, HEX64, "expected compile receipt SHA256 required")
        cr, closure = load_compile(compile_root, read_json(compile_receipt, compile_sha),
                                   target, version, commit)
        rows.extend(cr)
        receipts["node_compile"] = compile_sha
    else:
        closure = None
        missing.extend(["node-server", "node-workers", "node-compile-inventory"])
    require(sum(row["size"] for row, _, _ in rows) <= MAX_STAGE_BYTES,
            "combined payload exceeds private stage size bound")
    rows.sort(key=lambda x: x[0]["path"])
    return {"schema_version": 2, "status": "incomplete", "release_ready": False,
            "runtime_verified": False, "embedded_version_verified": False,
            "target": target, "version": version, "source_commit": commit,
            "files": [r for r, _, _ in rows], "missing": sorted(missing),
            "receipts": receipts, "node_input": node_meta,
            "dependency_closure": closure}, rows


def stage_path(value, *, existing):
    raw = os.fspath(value)
    require(isinstance(raw, str) and os.path.isabs(raw) and raw == os.path.normpath(raw)
            and not raw.startswith("//"), "absolute canonical stage path required")
    p = Path(raw)
    if existing:
        return canonical_path(p, "dir")
    canonical_path(p.parent, "dir")
    require(not os.path.lexists(p), "stage already exists")
    return p


def disjoint_stage(value, inputs, *, existing):
    """Reject both containment directions before opening outputs.

    Receipts may share the stage's parent directory, but no receipt itself may
    be in/below the stage directory, and the stage cannot descend from a
    receipt path. Canonicalization rejects lexical and symlink aliases.
    """
    p = stage_path(value, existing=existing)
    for key, kind in (("go_root", "dir"), ("node_root", "dir"), ("compile_root", "dir"),
                      ("go_receipt", "file"), ("node_receipt", "file"),
                      ("compile_receipt", "file")):
        path = inputs.get(key)
        if path is not None:
            q = canonical_path(path, kind)
            require(not p.is_relative_to(q) and not q.is_relative_to(p),
                    "stage path overlaps explicit input " + key)
    return p


def new_root(value):
    p = stage_path(value, existing=False)
    p.mkdir(mode=0o700)
    mode(p, 0o700)
    return p


def assemble(*, stage_root, **kwargs):
    try:
        stage_root = disjoint_stage(stage_root, kwargs, existing=False)
        manifest, rows = plan(**kwargs)
        # First verify every input before creating an output directory.
        for row, source, input_mode in rows:
            copy_or_check(source, row, manifest["target"], required_mode=input_mode)
        p = new_root(stage_root)
        for row, source, input_mode in rows:
            dest = p / row["path"]
            for parent in reversed(dest.relative_to(p).parents):
                if parent != Path("."):
                    child = p / parent
                    child.mkdir(mode=0o700, exist_ok=True)
                    mode(child, 0o700)
            copy_or_check(source, row, manifest["target"], dest, input_mode)
        with os.fdopen(os.open(p / "backend-manifest.json", os.O_WRONLY | os.O_CREAT |
                               os.O_EXCL | os.O_NOFOLLOW, 0o600), "w", encoding="utf-8") as f:
            os.fchmod(f.fileno(), 0o600)
            json.dump(manifest, f, indent=2, sort_keys=True, allow_nan=False)
            f.write("\n")
        return verify(stage_root=p, **kwargs)
    except OSError as exc:
        raise StageError("private stage I/O failure") from exc


def verify(*, stage_root, **kwargs):
    try:
        stage_root = disjoint_stage(stage_root, kwargs, existing=True)
        manifest, rows = plan(**kwargs)
        p = inventory(stage_root, {"backend-manifest.json", *(r["path"] for r, _, _ in rows)}, stage=True)
        supplied = read_json(p / "backend-manifest.json")
        # Compare canonical serialized types, not Python bool/int equivalence.
        require(json.dumps(supplied, sort_keys=True) == json.dumps(manifest, sort_keys=True),
                "stage manifest differs from independently bound receipts")
        for row, _, _ in rows:
            copy_or_check(p / row["path"], row, manifest["target"], required_mode=0o600)
        return manifest
    except OSError as exc:
        raise StageError("private stage I/O failure") from exc


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("action", choices=("assemble", "verify"))
    for name in ("stage-root", "target", "version", "commit", "go-root", "go-receipt",
                 "go-sha", "node-root", "node-receipt", "node-sha"):
        p.add_argument("--" + name, required=True)
    for name in ("compile-root", "compile-receipt", "compile-sha"):
        p.add_argument("--" + name)
    args = vars(p.parse_args())
    action = args.pop("action")
    try:
        result = (assemble if action == "assemble" else verify)(**args)
        print(json.dumps(result, sort_keys=True, indent=2))
        return 0
    except (StageError, OSError) as exc:
        print("stage-v2 refused: " + str(exc), file=sys.stderr)
        return 2


if __name__ == "__main__":
    sys.exit(main())
