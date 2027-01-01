#!/usr/bin/env python3
"""Compile-only Tori Node component from exact reviewed Git blobs.

Requires two previously obtained and independently approved official esbuild
archives + their registry metadata/provenance statements. No network, package
manager, lifecycle, inherited build script or application execution.
"""
from __future__ import annotations

import argparse
import base64
import hashlib
import json
import os
from pathlib import Path, PurePosixPath
import platform
import re
import stat
import subprocess
import sys
import tarfile
import io

HERE = Path(__file__).resolve().parent
ROOT = HERE.parent
MANIFEST = HERE / "tori_stage_node_compile_sources.json"
DRIVER = HERE / "tori_stage_node_compile.mjs"
ESBUILD_VERSION = "0.27.2"
REVIEWED_NODE_SHA256 = "33a44002e9325102d5c6b62ded489d780fa5de598991538bc3c83187718ce48f"
RAW_ALLOWLIST = (
    "electron/remote/alma-remote-daemon.mjs",
    "electron/screen-portal.py",
    "electron/support/pack.md",
)
WORKERS = (
    "messageScan", "embedding", "whisper", "jpegEncoder",
    "presentationCompiler", "presentationRenderer", "presentationMaterialExtractor",
)
NATIVE = sorted({
    "@fugood/whisper.node", "@huggingface/transformers", "@napi-rs/canvas",
    "better-sqlite3", "bufferutil", "jieba-wasm", "node-pty", "onnxruntime-node",
    "sharp", "sqlite-vec", "utf-8-validate",
})
MISSING = ["dependency-closure", "native-dependencies", "node-runtime", "runtime-validation"]

class StageError(Exception):
    pass

def fail(message: str):
    raise StageError(message)

def sha(data: bytes):
    return hashlib.sha256(data).hexdigest()

def digest_file(path: Path):
    return sha(path.read_bytes())

def exact_json(data: bytes):
    def pairs(rows):
        result = {}
        for key, val in rows:
            if key in result:
                fail(f"Duplicate JSON key: {key}")
            result[key] = val
        return result
    return json.loads(data, object_pairs_hook=pairs)

def git_env():
    # No inherited PATH, Git environment/config injection, prompts, replace
    # refs, or lazy remote object discovery. Read raw objects, never checkout
    # filters/hooks or inherited packaging scripts.
    return {"HOME":"/nonexistent","PATH":"","LANG":"C","LC_ALL":"C",
            "GIT_CONFIG_NOSYSTEM":"1","GIT_CONFIG_GLOBAL":"/dev/null",
            "GIT_TERMINAL_PROMPT":"0","GIT_NO_REPLACE_OBJECTS":"1",
            "GIT_OPTIONAL_LOCKS":"0","GIT_NO_LAZY_FETCH":"1",
            "GIT_ALLOW_PROTOCOL":"","GIT_PROTOCOL_FROM_USER":"0"}

def git_command():
    gitdir=ROOT/".git"
    if not gitdir.is_dir() or gitdir.resolve()!=gitdir or gitdir.is_symlink():
        fail("explicit local Git object directory required")
    objects=gitdir/"objects"
    if not objects.is_dir() or objects.resolve()!=objects or any(os.path.lexists(p) for p in (
        gitdir/"commondir",objects/"info"/"alternates",objects/"info"/"http-alternates")):
        fail("alternate Git object stores are not supported")
    executable=Path("/usr/bin/git")
    if not executable.is_file() or executable.is_symlink() or not os.access(executable,os.X_OK):
        fail("known absolute Git executable unavailable")
    return [str(executable),"--no-replace-objects",f"--git-dir={gitdir}",
            "-c","core.fsmonitor=false","-c","core.hooksPath=/dev/null",
            "-c","protocol.allow=never","-c","submodule.recurse=false"]

def git(*args):
    result=subprocess.run([*git_command(),*args],env=git_env(),cwd=ROOT,
                          stdin=subprocess.DEVNULL,stdout=subprocess.PIPE,
                          stderr=subprocess.DEVNULL,timeout=30)
    if result.returncode:
        fail(f"offline Git command failed (exit {result.returncode})")
    return result.stdout

def batch_object(child, oid, kind, limit):
    if not re.fullmatch(r"[0-9a-f]{40}",oid):
        fail("invalid Git object ID")
    child.stdin.write((oid+"\n").encode())
    child.stdin.flush()
    header=child.stdout.readline(256).decode("ascii").strip().split()
    if len(header)!=3 or header[:2]!=[oid,kind] or not header[2].isdigit():
        fail("invalid Git object response")
    size=int(header[2])
    if not 0<=size<=limit:
        fail("Git object exceeds size limit")
    content=child.stdout.read(size)
    if len(content)!=size or child.stdout.read(1)!=b"\n" or hashlib.sha1(f"{kind} {size}\0".encode()+content).hexdigest()!=oid:
        fail("Git object hash mismatch")
    return content

def raw_tree_entries(raw):
    seen=set()
    pos=0
    while pos<len(raw):
        end=raw.find(b"\0",pos)
        if end<=pos or end+21>len(raw):
            fail("invalid raw Git tree framing")
        mode,name=raw[pos:end].split(b" ",1)
        if (mode not in (b"40000",b"100644",b"100755",b"120000",b"160000")
            or not name or b"/" in name or name in (b".",b"..") or name in seen or len(seen)>=10000):
            fail("ambiguous raw Git tree")
        seen.add(name)
        yield mode.decode("ascii"),name.decode("utf-8"),raw[end+1:end+21].hex()
        pos=end+21

def clean_rel(rel):
    if not isinstance(rel, str) or not re.fullmatch(r"[a-zA-Z0-9_/@. +,-]+", rel):
        fail("invalid reviewed source path")
    p = PurePosixPath(rel)
    if p.is_absolute() or str(p) != rel or any(x in (".", "..") for x in p.parts):
        fail("invalid reviewed source path")
    return p

def validate_ref(ref):
    if not re.fullmatch(r"[0-9a-f]{40}", ref):
        fail("source commit must be a full 40-character Git commit")
    if git("rev-parse", "--verify", "HEAD^{commit}").decode().strip() != ref or git("cat-file", "-t", ref).decode().strip() != "commit":
        fail("checkout HEAD does not match exact source commit")

def preflight_path(path):
    p = path.absolute()
    if p.resolve() != p:
        fail(f"stage path must not traverse a symlink: {p}")
    if p.exists() or p.is_symlink():
        fail(f"stage path already exists: {p}")
    if p == ROOT or ROOT in p.parents or p in ROOT.parents:
        fail("stage paths must be outside the repository")
    if not p.parent.is_dir():
        fail("stage parent must already exist")
    return p

def git_tree(ref):
    # Bind the approved commit's raw SHA1 to its root tree, rehash every
    # traversed tree object, then independently compare ls-tree's full map.
    # Only path/object metadata of unrelated files is visited, never contents.
    validate_ref(ref)
    tree=git("rev-parse","--verify",ref+"^{tree}").decode().strip()
    if not re.fullmatch(r"[0-9a-f]{40}",tree):
        fail("invalid approved source tree ID")
    files={}
    with subprocess.Popen([*git_command(),"cat-file","--batch"],env=git_env(),cwd=ROOT,
                          stdin=subprocess.PIPE,stdout=subprocess.PIPE,stderr=subprocess.DEVNULL) as child:
        try:
            commit=batch_object(child,ref,"commit",4*1024*1024)
            if not commit.startswith(("tree "+tree+"\n").encode()):
                fail("commit tree binding mismatch")
            pending=[("",tree,0)]
            count=0
            while pending:
                prefix,oid,depth=pending.pop()
                count+=1
                if count>20000 or depth>64:
                    fail("source tree traversal limit")
                for mode,raw_name,child_oid in raw_tree_entries(batch_object(child,oid,"tree",4*1024*1024)):
                    name=prefix+raw_name
                    if mode=="40000":
                        pending.append((name+"/",child_oid,depth+1))
                    else:
                        if name in files or len(files)>=100000:
                            fail("duplicate or excessive source tree paths")
                        files[name]=(mode,"commit" if mode=="160000" else "blob",child_oid)
            child.stdin.close()
            if child.wait(timeout=10)!=0:
                fail("offline Git raw object traversal failed")
        except BaseException:
            child.kill()
            child.wait()
            raise
    listed={}
    for line in git("ls-tree","-r","-z","--full-tree",ref).split(b"\0"):
        if not line:
            continue
        meta, name_raw=line.split(b"\t",1)
        mode,kind,oid=meta.decode("ascii").split()
        name=name_raw.decode("utf-8")
        if name in listed:
            fail("duplicate Git tree listing")
        listed[name]=(mode,kind,oid)
    if listed!=files:
        fail("source tree binding mismatch")
    return files

def blob(files, path):
    if path not in files:
        fail(f"reviewed source absent from exact Git commit: {path}")
    mode, kind, oid = files[path]
    if kind != "blob" or mode not in ("100644", "100755"):
        fail(f"nonregular source Git blob: {path}")
    data = git("cat-file", "blob", oid)
    if hashlib.sha1(f"blob {len(data)}\0".encode()+data).hexdigest() != oid:
        fail(f"Git blob hash mismatch: {path}")
    return data

def bind_tooling(files, path, expected):
    """Tracked tooling must equal exact source commit; untracked needs caller pin."""
    rel=str(path.relative_to(ROOT))
    if not path.is_file() or path.is_symlink():
        fail(f"tooling missing or nonregular: {rel}")
    data=path.read_bytes()
    actual=sha(data)
    tracked=rel in files
    if tracked and data!=blob(files,rel):
        fail(f"tooling differs from committed Git blob: {rel}")
    if expected is not None and (not re.fullmatch(r"[0-9a-f]{64}",expected) or actual!=expected):
        fail(f"tooling digest mismatch: {rel}")
    if not tracked and expected is None:
        fail(f"uncommitted tooling requires caller-reviewed SHA256: {rel}")
    return data,{"path":rel,"sha256":actual,"bound_to_exact_source_commit":tracked,
                 "caller_reviewed_sha256":expected}

def read_reviewed_node(path, expected):
    if expected!=REVIEWED_NODE_SHA256:
        fail("Node host digest not approved for Linux x64 compiler")
    resolved=path.absolute().resolve()
    if not resolved.is_file() or not os.access(resolved,os.X_OK):
        fail("explicit Node compiler host unavailable")
    if resolved.stat().st_size>150_000_000:
        fail("Node host digest mismatch: size")
    content=resolved.read_bytes()
    if sha(content)!=expected:
        fail("Node host digest mismatch")
    return content

def compiler_file(directory, name, max_bytes):
    p = directory / name
    if not p.is_file() or p.is_symlink():
        fail(f"compiler artifact missing or nonregular: {name}")
    size = p.stat().st_size
    if size <= 0 or size > max_bytes:
        fail(f"compiler artifact exceeds size limit: {name}")
    return p.read_bytes()

def pinned_compiler(lock, directory):
    """Verify committed SHA512 pins and official registry provenance subjects.

    Registry-published provenance statement's digest and claimed repo/commit
    are verified against downloaded bytes. Sigstore signature verification
    is NOT performed here; this is not independent signature authentication.
    """
    packages = (
        ("esbuild", "esbuild", "esbuild/-/esbuild-0.27.2.tgz", 1_000_000,
         {"package/bin/esbuild", "package/install.js", "package/lib/main.js",
          "package/package.json", "package/LICENSE.md", "package/README.md", "package/lib/main.d.ts"},
         {"package/lib/main.js": "compiler/api/lib/main.js", "package/LICENSE.md": "compiler/api/LICENSE.md",
          "package/package.json": "compiler/api/package.json"}),
        ("esbuild-linux-x64", "@esbuild/linux-x64", "@esbuild/linux-x64/-/linux-x64-0.27.2.tgz", 15_000_000,
         {"package/bin/esbuild", "package/package.json", "package/README.md"},
         {"package/bin/esbuild": "compiler/native/esbuild", "package/package.json": "compiler/native/package.json"}),
    )
    receipt = []
    approved_outputs = {}
    for prefix, package, suffix, limit, expected_members, selected in packages:
        match = re.search(r"^  '?" + re.escape(package) + r"@0\.27\.2'?:\n    resolution: \{integrity: (sha512-[A-Za-z0-9+/=]+)\}", lock, re.M)
        if not match:
            fail(f"compiler missing exact lock integrity: {package}")
        data = compiler_file(directory, prefix+".tgz", limit)
        h = hashlib.sha512(data)
        integrity = "sha512-"+base64.b64encode(h.digest()).decode()
        if integrity != match.group(1):
            fail(f"compiler lock integrity mismatch: {package}")
        m_bytes = compiler_file(directory, prefix+".metadata.json", 1_000_000)
        meta = exact_json(m_bytes)
        url = "https://registry.npmjs.org/"+suffix
        if (meta["name"], meta["version"], meta["license"], meta["repository"]["url"],
            meta["dist"]["integrity"], meta["dist"]["tarball"], meta["dist"]["shasum"]) != (
                package, ESBUILD_VERSION, "MIT", "git+https://github.com/evanw/esbuild.git",
                integrity, url, hashlib.sha1(data).hexdigest()):
            fail("compiler registry metadata mismatch")
        a_bytes = compiler_file(directory, prefix+".attestations.json", 1_000_000)
        att = exact_json(a_bytes)
        prov = [a for a in att["attestations"] if a["predicateType"] == "https://slsa.dev/provenance/v1"]
        if len(prov) != 1:
            fail("compiler provenance statement missing")
        statement = exact_json(base64.b64decode(prov[0]["bundle"]["dsseEnvelope"]["payload"], validate=True))
        subject = [{"name": "pkg:npm/"+package.replace("@","%40")+"@"+ESBUILD_VERSION, "digest":{"sha512":h.hexdigest()}}]
        if statement["predicateType"] != "https://slsa.dev/provenance/v1" or statement["subject"] != subject:
            fail("compiler provenance subject mismatch")
        build = statement["predicate"]["buildDefinition"]
        resolved = build["resolvedDependencies"]
        if (build["externalParameters"]["workflow"]["repository"] != "https://github.com/evanw/esbuild"
            or len(resolved) != 1 or resolved[0]["uri"] != "git+https://github.com/evanw/esbuild@refs/heads/main"
            or not re.fullmatch(r"[0-9a-f]{40}", resolved[0]["digest"]["gitCommit"])):
            fail("compiler provenance source mismatch")
        extracted = []
        with tarfile.open(fileobj=io.BytesIO(data), mode="r:gz") as tar:
            members = tar.getmembers()
            if len(members) != len(expected_members) or {m.name for m in members} != expected_members:
                fail("unexpected compiler archive members")
            if any(not m.isfile() or m.size < 0 or m.size > 12_000_000 for m in members):
                fail("unsafe compiler archive member")
            for name, out in selected.items():
                content = tar.extractfile(name).read()
                if name.endswith("package.json"):
                    j = exact_json(content)
                    if (j["name"], j["version"], j["license"]) != (package, ESBUILD_VERSION, "MIT"):
                        fail("compiler archive package metadata mismatch")
                if name.endswith("LICENSE.md") and not all(text in content for text in (b"MIT License", b"Copyright", b"Evan Wallace")):
                    fail("compiler license notice mismatch")
                if out == "compiler/native/esbuild":
                    if content[:6] != b"\x7fELF\x02\x01" or int.from_bytes(content[18:20], "little") != 62:
                        fail("compiler native artifact is not Linux x64 ELF")
                approved_outputs[out] = content
                extracted.append({"path": out, "sha256": sha(content), "size":len(content)})
        receipt.append({"name":package,"version":ESBUILD_VERSION,"license":"MIT","lock_integrity":integrity,
                        "tar_sha256":sha(data),"registry_url":url,"metadata_sha256":sha(m_bytes),
                        "provenance_sha256":sha(a_bytes),"provenance_source_commit":resolved[0]["digest"]["gitCommit"],
                        "provenance_subject_match":True,"provenance_signature_independently_verified":False,
                        "files":extracted})
    if len({r["provenance_source_commit"] for r in receipt}) != 1:
        fail("compiler API/native provenance source mismatch")
    return receipt, approved_outputs

def reviewed_sources(files, manifest):
    if set(manifest) != {"schema_version","reviewed_commit","entries","raw_allowlist","files","external_specifiers","edges"} or manifest["schema_version"] != 1:
        fail("invalid reviewed source manifest schema")
    if not re.fullmatch(r"[0-9a-f]{40}",manifest["reviewed_commit"]):
        fail("invalid original review commit identifier")
    if manifest["entries"] != ["electron/headless/server-entry.ts", *[f"electron/workers/{n}.worker.ts" for n in WORKERS]]:
        fail("invalid reviewed worker entries")
    if manifest["raw_allowlist"] != list(RAW_ALLOWLIST):
        fail("invalid reviewed raw allowlist")
    held_paths, held_blobs = set(), set()
    inventories = [p for p in files if re.fullmatch(r"docs/alma-import/held-\d+\.jsonl",p)]
    if not inventories:
        fail("missing held source inventories")
    for path in inventories:
        for ln in blob(files,path).splitlines():
            row = exact_json(ln)
            held_paths.add(row["path"])
            held_blobs.add(row["sha"])
    data = {}
    records = {}
    casefold = set()
    for row in manifest["files"]:
        if set(row) != {"path","kind","blob","sha256"}:
            fail("invalid reviewed source record")
        path = str(clean_rel(row["path"]))
        if path in records or path.casefold() in casefold:
            fail("duplicate reviewed source path")
        casefold.add(path.casefold())
        if path in held_paths or row["blob"] in held_blobs:
            fail(f"held source path/blob rejected: {path}")
        if row["kind"] == "raw":
            if path not in RAW_ALLOWLIST:
                fail(f"raw source not reviewed: {path}")
        elif row["kind"] == "json":
            if path != "shared/themes/base46/themes.json":
                fail(f"JSON source not reviewed: {path}")
        elif row["kind"] != "source" or not path.startswith(("electron/","shared/","bin/")) or not re.search(r"\.(?:ts|mts|cts|js|mjs|cjs|tsx|jsx)$", path):
            fail(f"source kind/path not reviewed: {path}")
        if path not in files or files[path][2] != row["blob"]:
            fail(f"reviewed Git source changed: {path}")
        content = blob(files,path)
        if sha(content) != row["sha256"]:
            fail(f"reviewed source digest mismatch: {path}")
        data[path] = content
        records[path] = row
    if set(RAW_ALLOWLIST) != {p for p,r in records.items() if r["kind"]=="raw"} or not set(manifest["entries"]) <= records.keys():
        fail("missing mandatory reviewed sources")
    unique = set()
    for edge in manifest["edges"]:
        if set(edge) != {"from","specifier","to"} or edge["from"] not in records or edge["to"] not in records:
            fail("invalid reviewed import edge")
        k = (edge["from"],edge["specifier"])
        if k in unique or not edge["specifier"].startswith(".") or edge["specifier"].endswith("?raw") != (records[edge["to"]]["kind"]=="raw"):
            fail("invalid reviewed local import edge")
        unique.add(k)
    return records, data

def write_new(path, content, mode=0o400):
    path.parent.mkdir(parents=True,exist_ok=True)
    with path.open("xb") as stream:
        stream.write(content)
    path.chmod(mode)

def json_bytes(value):
    return (json.dumps(value,indent=2,ensure_ascii=False)+"\n").encode()

def main(args):
    # Reject overlaps before checking individual parent existence.
    output, evidence = args.output.absolute(), args.evidence.absolute()
    if output == evidence or output in evidence.parents or evidence in output.parents:
        fail("stage paths overlap")
    output=preflight_path(output)
    evidence=preflight_path(evidence)
    validate_ref(args.source_commit)
    if platform.system() != "Linux" or platform.machine() not in ("x86_64", "AMD64"):
        fail("compiler stage currently requires Linux x64")
    compiler=args.compiler_dir.absolute()
    if not compiler.is_dir() or compiler.is_symlink() or compiler.resolve()!=compiler:
        fail("compiler artifact missing: approved local directory")
    if any(p==compiler or p in compiler.parents or compiler in p.parents for p in (output,evidence)):
        fail("compiler directory overlaps stage")
    files = git_tree(args.source_commit)
    if args.node_sha256!=REVIEWED_NODE_SHA256:
        fail("Node host digest not approved for Linux x64 compiler")
    python_data,python_binding=bind_tooling(files,Path(__file__).resolve(),args.python_sha256)
    driver_data,driver_binding=bind_tooling(files,DRIVER,args.driver_sha256)
    source_manifest,manifest_binding=bind_tooling(files,MANIFEST,args.source_manifest_sha256)
    pkg_bytes=blob(files,"package.json")
    pkg=exact_json(pkg_bytes)
    if not re.fullmatch(r"[0-9A-Za-z.-]+",pkg["version"]):
        fail("invalid version in committed package manifest")
    lock_bytes=blob(files,"pnpm-lock.yaml")
    compiler_receipt, compiler_contents=pinned_compiler(lock_bytes.decode(),compiler)
    node_bytes=read_reviewed_node(args.node,args.node_sha256)
    manifest=exact_json(source_manifest)
    records, source_contents=reviewed_sources(files,manifest)
    worker_bytes=blob(files,"scripts/server-workers.ts")
    worker_names=re.findall(r"outfile:\s*'bin/(\w+)\.worker\.js'",worker_bytes.decode())
    if worker_names!=list(WORKERS):
        fail("committed worker inventory changed")
    cfg=blob(files,"tsconfig.json")
    # Create staging work area only after source/compiler/host/tooling verification.
    evidence.mkdir(mode=0o700)
    home=evidence/"empty-home"
    home.mkdir(mode=0o700)
    env={"HOME":str(home),"PATH":"/usr/bin:/bin","LANG":"C.UTF-8"}
    node=evidence/"toolchain"/"node"
    write_new(node,node_bytes,0o500)
    del node_bytes
    if digest_file(node)!=args.node_sha256:
        fail("staged Node compiler host digest mismatch")
    version=subprocess.check_output([str(node),"--version"],env=env,timeout=10,text=True).strip()
    if version!="v24.24.0":
        fail("compiler host must match reviewed Node 24.24.0")
    for path, bytes_ in compiler_contents.items():
        write_new(evidence/path,bytes_,0o500 if path=="compiler/native/esbuild" else 0o400)
    for path, data in source_contents.items():
        write_new(evidence/"source"/path,data)
    for path,data in (("package.json",pkg_bytes),("tsconfig.json",cfg)):
        write_new(evidence/"source"/path,data)
    write_new(evidence/"compiler-inputs.json",json_bytes({
        "source_commit":args.source_commit,"version":pkg["version"],"entries":manifest["entries"],
        "raw_allowlist":manifest["raw_allowlist"],"source_records":records,
        "external_specifiers":manifest["external_specifiers"],"edges":manifest["edges"],
        "compiler":compiler_receipt,
    }))
    write_new(evidence/"provenance.json",json_bytes({
        "source_commit":args.source_commit,"source_tree":git("rev-parse","--verify",args.source_commit+"^{tree}").decode().strip(),
        "git_host_path":"/usr/bin/git","git_host_sha256":digest_file(Path("/usr/bin/git")),
        "git_raw_commit_and_tree_rehashed":True,"reviewed_source_manifest_sha256":sha(source_manifest),
        "package_json_sha256":sha(pkg_bytes),"lock_sha256":sha(lock_bytes),
        "worker_source_sha256":sha(worker_bytes),"tsconfig_sha256":sha(cfg),
        "tooling_bindings":[python_binding,driver_binding,manifest_binding],
        "python_driver_sha256":sha(python_data),"js_driver_sha256":sha(driver_data),
        "compiler_host_version":version,"compiler_host_sha256":args.node_sha256,
        "compiler":compiler_receipt,
        "application_execution":False,"dependency_acquisition":False,
        "scope":"compile-only pinned local source; no independent runtime or installer proof",
    }))
    write_new(evidence/"driver.mjs",driver_data)
    if digest_file(node)!=args.node_sha256 or digest_file(evidence/"driver.mjs")!=driver_binding["sha256"]:
        fail("verified Node compiler host or driver changed before execution")
    # Driver executes verified esbuild tooling only; compiled outputs are
    # parsed with VM SourceTextModule but never linked/evaluated.
    completed=subprocess.run([str(node),"--experimental-vm-modules",str(evidence/"driver.mjs"),str(evidence)],
                             cwd=evidence,env=env,capture_output=True,timeout=120)
    write_new(evidence/"compiler.log",completed.stdout+b"\n"+completed.stderr)
    if completed.returncode:
        fail("compile-only driver rejected source/output; inspect compiler.log")
    compiled=exact_json((evidence/"compiler-outputs.json").read_bytes())
    stage_files=compiled["files"]
    expected_roles=["node-server",*["node-worker"]*len(WORKERS)]
    actual_roles=[f["role"] for f in stage_files if f["role"]!="node-chunk"]
    if sorted(actual_roles)!=sorted(expected_roles) or not any(f["role"]=="node-chunk" for f in stage_files):
        fail("incomplete split compiler file inventory")
    names=set()
    for row in stage_files:
        if set(row)!={"role","path","sha256","size"} or row["path"] in names:
            fail("invalid split output inventory")
        names.add(row["path"])
        path=str(clean_rel(row["path"]))
        if not re.fullmatch(r"lib/(server\.mjs|chunk-[A-Z2-7]{8}\.mjs|[A-Za-z]+\.worker\.js)",path):
            fail("unexpected split output path")
        p=evidence/"compiled"/path
        if not p.is_file() or p.is_symlink() or p.stat().st_size!=row["size"] or digest_file(p)!=row["sha256"]:
            fail("changed compiler output")
    if names!={str(p.relative_to(evidence/"compiled")) for p in (evidence/"compiled").rglob("*") if p.is_file()}:
        fail("unlisted compiler output")
    if compiled["eager_third_party"] or compiled["server_dynamic_chunk_eager"]:
        fail("eager third-party or guarded server chunk hoisted before entry")
    externals=compiled["external_specifiers"]
    edges=compiled["local_edges"]
    if set(edges)!=names or any(not set(targets)<=names for targets in edges.values()):
        fail("local compiler graph incomplete")
    receipt={
        "schema_version":1,"source_commit":args.source_commit,"target":"linux-x64","version":pkg["version"],
        "files":sorted(stage_files,key=lambda f:f["path"]),"missing":MISSING,
        "dependency_closure":{"resolution_complete":False,"external_specifiers":externals,
                              "unresolved_specifiers":externals,"native_dependencies":NATIVE,
                              "local_edges":edges},
        "runtime_executed":False,"release_ready":False,
    }
    # Exclusive output root create: no existing file/tree overwritten. Receipt
    # appears only after all stage bytes are written and hash-checked.
    output.mkdir(mode=0o700)
    (output/"lib").mkdir(mode=0o700)
    for row in receipt["files"]:
        data=(evidence/"compiled"/row["path"]).read_bytes()
        if sha(data)!=row["sha256"]:
            fail("changed compiler bytes before stage")
        write_new(output/row["path"],data,0o600)
    if any(digest_file(output/f["path"])!=f["sha256"] for f in receipt["files"]):
        fail("stage output digest mismatch")
    write_new(evidence/"compile-receipt.json",json_bytes(receipt))
    print(f"PRIVATE COMPILE-ONLY: {len(stage_files)} files; no Node runtime/package resolution or launch. Receipt: {evidence/'compile-receipt.json'}")

if __name__=="__main__":
    parser=argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--source-commit",required=True)
    parser.add_argument("--compiler-dir",required=True,type=Path)
    parser.add_argument("--node",required=True,type=Path)
    parser.add_argument("--node-sha256",required=True)
    parser.add_argument("--python-sha256",help="required if Python driver not tracked in exact source commit")
    parser.add_argument("--driver-sha256",help="required if JS driver not tracked in exact source commit")
    parser.add_argument("--source-manifest-sha256",help="required if reviewed source manifest not tracked in exact source commit")
    parser.add_argument("--output",required=True,type=Path)
    parser.add_argument("--evidence",required=True,type=Path)
    try:
        main(parser.parse_args())
    except (StageError, OSError, ValueError, KeyError, TypeError, tarfile.TarError, subprocess.SubprocessError) as exc:
        print(f"Tori compile stage blocked: {exc}",file=sys.stderr)
        sys.exit(2)
