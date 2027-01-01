#!/usr/bin/env python3
"""Reviewed public-source JS packet transfer and Windows syntax-only observation.

No dependency installation/resolution, generated module execution, native app
launch, release authority or stage schema admission. A public-repo Actions
artifact is not confidential; only reviewed public source-derived text and
notices are in the packet. Linux compiler receipt retains its original target.
"""
from __future__ import annotations

import argparse
import base64
import hashlib
import json
import os
from pathlib import Path
import platform
import re
import stat
import subprocess
import sys
import tempfile
import types

ROOT = Path(__file__).resolve().parent.parent
REPO = "torisKR/tori"
REPO_ID = "1518362903"
LINUX_NODE_SHA = "33a44002e9325102d5c6b62ded489d780fa5de598991538bc3c83187718ce48f"
ABI_DRIVER = "tools/tori_native_node_abi_fixture.py"
ABI_SHA = "3f5b2049958b83031430f22cf0ce44be2a4141b793d9fd99afefadb8a417d4e5"
WIN_READER = "scripts/tori_hosted_windows_file.py"
WIN_SHA = "09c5a5b031ebf6e6e091277ef408c0cbd5b495b995e208766d55b2694488affe"
PARSER = "tools/native-js-readback-fixture/parse.mjs"
PARSER_SHA = "f2d3596e52a4021047fedec1e749426a89238a187b33b57462c20a5e9b7141f5"
FIXED = {"lib/server.mjs": "node-server", **{f"lib/{n}.worker.js": "node-worker" for n in (
    "messageScan", "embedding", "whisper", "jpegEncoder", "presentationCompiler", "presentationRenderer", "presentationMaterialExtractor")}}
CHUNK = re.compile(r"lib/chunk-[A-Z2-7]{8}\.mjs\Z")
HEX = re.compile(r"[0-9a-f]{64}\Z")
PACKAGE_SPEC = re.compile(r"(?:@[A-Za-z0-9_.-]+/)?[A-Za-z0-9_.-]+(?:/[A-Za-z0-9_.-]+)*\Z")
COMMIT = re.compile(r"[0-9a-f]{40}\Z")
DECIMAL = re.compile(r"[1-9][0-9]{0,18}\Z")
COMPILE_MISSING = ["dependency-closure", "native-dependencies", "node-runtime", "runtime-validation"]
MAX_FILE = 8 * 1024**2
MAX_TOTAL = 16 * 1024**2
MAX_PACKET = 32 * 1024**2
MAX_METADATA = 2 * 1024**2
NOTICES = (
    "LICENSE", "NOTICE", "docs/UPSTREAM-IMPORT.md",
    "docs/acp-licenses/MCPC-ACP-AI-PROVIDER-MIT.txt",
    "docs/lucide-licenses/FEATHER-MIT.txt", "docs/lucide-licenses/LUCIDE-0.539.0-ISC-FEATHER-MIT.txt",
    "docs/lucide-licenses/NOTICE.md",
    "docs/non-audio-licenses/GO-SQLITE3-WASM-MIT-0.txt", "docs/non-audio-licenses/JIEBA-ORIGINAL-MIT.txt",
    "docs/non-audio-licenses/JIEBA-RS-MIT.txt", "docs/non-audio-licenses/SQLITE-VEC-APACHE.txt",
    "docs/non-audio-licenses/SQLITE-VEC-MIT.txt", "docs/non-audio-licenses/WASM2GO-MIT.txt",
    "docs/theme-licenses/LICENSE", "docs/theme-licenses/NOTICE.md",
    "docs/theme-licenses/POI-LICENSE", "docs/theme-licenses/POI-NOTICE", "docs/theme-licenses/base16-LICENSE",
)


class Blocked(ValueError):
    pass


def need(ok, message):
    if not ok:
        raise Blocked(message)


def sha(raw):
    return hashlib.sha256(raw).hexdigest()


def stable_identity(st):
    return (st.st_dev, st.st_ino, st.st_mode, st.st_nlink, st.st_size, st.st_mtime_ns, st.st_ctime_ns)


def exact(path, limit, expected=None):
    """Regular, bounded trusted-source/producer path; Windows transferred
    payload files are additionally read via the pinned Win32 handle helper."""
    path = Path(path)
    before = path.lstat()
    need(path.is_absolute() and path.resolve(strict=True) == path and stat.S_ISREG(before.st_mode)
         and before.st_nlink == 1 and 0 < before.st_size <= limit
         and not getattr(before, "st_file_attributes", 0) & 0x400, "unsafe or oversized input")
    with os.fdopen(os.open(path, os.O_RDONLY | getattr(os, "O_NOFOLLOW", 0) |
                           getattr(os, "O_NONBLOCK", 0) | getattr(os, "O_BINARY", 0)), "rb") as file:
        need(stable_identity(before) == stable_identity(os.fstat(file.fileno())), "input identity changed")
        raw = file.read(limit + 1)
        need(len(raw) == before.st_size and stable_identity(before) == stable_identity(os.fstat(file.fileno()))
             == stable_identity(path.lstat()), "input changed")
    need(expected is None or sha(raw) == expected, "input digest differs")
    return raw


def obj(raw):
    def pairs(rows):
        out = {}
        for k, v in rows:
            need(k not in out, "duplicate JSON key")
            out[k] = v
        return out
    return json.loads(raw, object_pairs_hook=pairs)


def encoded(raw):
    return {"size": len(raw), "sha256": sha(raw), "base64": base64.b64encode(raw).decode("ascii")}


def decoded(row, limit):
    need(type(row) is dict and set(row) == {"size", "sha256", "base64"} and
         type(row["size"]) is int and 0 < row["size"] <= limit and
         isinstance(row["sha256"], str) and HEX.fullmatch(row["sha256"]) and
         isinstance(row["base64"], str) and len(row["base64"]) == 4*((row["size"]+2)//3), "invalid packet member bounds")
    raw = base64.b64decode(row["base64"], validate=True)
    need(len(raw) == row["size"] and sha(raw) == row["sha256"]
         and base64.b64encode(raw).decode("ascii") == row["base64"], "packet member differs")
    raw.decode("utf-8", errors="strict")
    need(b"\0" not in raw, "packet member is not plain UTF-8 text")
    return raw


def git(*args):
    host = (Path("C:/Program Files/Git/cmd/git.exe") if os.name == "nt" else Path("/usr/bin/git"))
    need(host.is_file(), "reviewed host Git path unavailable")
    env = {"GIT_CONFIG_NOSYSTEM": "1", "GIT_CONFIG_GLOBAL": os.devnull,
           "GIT_NO_REPLACE_OBJECTS": "1", "GIT_NO_LAZY_FETCH": "1", "GIT_ALLOW_PROTOCOL": "",
           "GIT_TERMINAL_PROMPT": "0", "GIT_OPTIONAL_LOCKS": "0", "LANG": "C", "LC_ALL": "C"}
    if os.name == "nt":
        env.update(SystemRoot=r"C:\Windows", WINDIR=r"C:\Windows",
                   PATH=r"C:\Windows\System32;C:\Windows;C:\Program Files\Git\cmd")
    parent=Path(os.environ["RUNNER_TEMP"]).resolve(strict=True)
    with tempfile.TemporaryDirectory(prefix="tori-js-source-git-",dir=parent) as home:
        env.update({k:home for k in ("HOME","USERPROFILE","APPDATA","LOCALAPPDATA","TMPDIR","TMP","TEMP")})
        p = subprocess.run([str(host), "-C", str(ROOT), *args], env=env, stdin=subprocess.DEVNULL,
                           capture_output=True, timeout=30, check=False)
        need(p.returncode == 0 and len(p.stdout) <= MAX_METADATA, "source Git object observation failed")
        return p.stdout


def source_binding(target):
    e = os.environ
    os_name = "Linux" if target == "linux-x64" else "Windows"
    need(e.get("GITHUB_ACTIONS") == "true" and e.get("GITHUB_REPOSITORY") == REPO
         and e.get("GITHUB_REPOSITORY_ID") == REPO_ID and e.get("RUNNER_OS") == os_name
         and e.get("RUNNER_ARCH") == "X64" and platform.system() == os_name and
         platform.machine().lower() in ("amd64", "x86_64"), "fixture needs exact owned x64 hosted runner")
    commit = e.get("FIXTURE_SOURCE_COMMIT", "")
    need(COMMIT.fullmatch(commit) and commit != "0"*40, "bad source commit")
    name = e.get("GITHUB_EVENT_NAME")
    def repo(value):
        return type(value) is dict and value.get("full_name") == REPO and type(value.get("id")) is int and str(value["id"]) == REPO_ID
    if name == "pull_request":
        payload = obj(exact(Path(e["GITHUB_EVENT_PATH"]), 1024**2))
        pr = payload.get("pull_request", {})
        need(repo(payload.get("repository")) and payload.get("action") in {"opened","synchronize","reopened"}
             and repo(pr.get("head", {}).get("repo")) and repo(pr.get("base", {}).get("repo"))
             and pr["base"]["ref"] == "main" and pr["head"]["sha"] == commit
             and re.fullmatch(r"refs/pull/[1-9][0-9]*/merge", e.get("GITHUB_REF","")), "unapproved pull request context")
    elif name == "push":
        payload = obj(exact(Path(e["GITHUB_EVENT_PATH"]), 1024**2))
        need(repo(payload.get("repository")) and payload.get("ref") == "refs/heads/main" and
             e.get("GITHUB_REF") == "refs/heads/main" and payload.get("after") == e.get("GITHUB_SHA") == commit, "unapproved main push")
    elif name == "workflow_dispatch":
        need(e.get("GITHUB_REF") == "refs/heads/main" and e.get("GITHUB_SHA") == commit, "unapproved dispatch")
    else:
        raise Blocked("unexpected fixture event")
    run, attempt = e.get("GITHUB_RUN_ID",""), e.get("GITHUB_RUN_ATTEMPT","")
    need(DECIMAL.fullmatch(run) and DECIMAL.fullmatch(attempt), "invalid workflow run binding")
    actual = git("rev-parse","--verify","HEAD^{commit}").decode("ascii").strip()
    tree = git("rev-parse","--verify","HEAD^{tree}").decode("ascii").strip()
    need(actual == commit and COMMIT.fullmatch(tree), "checkout differs from admitted exact source")
    package = obj(git("show","HEAD:package.json"))
    version = package["version"]
    need(isinstance(version,str) and re.fullmatch(r"[0-9]+\.[0-9]+\.[0-9]+(?:-dev)?",version), "unexpected source version")
    lock = sha(git("show","HEAD:pnpm-lock.yaml"))
    return {"repository_id": REPO_ID, "run_id": run, "run_attempt": attempt,
            "source_commit": commit, "source_tree": tree, "version": version, "lock_sha256": lock}


def rows(receipt, traversal, provenance, binding):
    need(set(receipt) == {"schema_version","source_commit","target","version","files","missing","dependency_closure","runtime_executed","release_ready"}
         and type(receipt["schema_version"]) is int and receipt["schema_version"] == 1, "wrong Linux receipt schema")
    need(receipt["source_commit"] == binding["source_commit"] and receipt["version"] == binding["version"]
         and receipt["target"] == "linux-x64" and receipt["runtime_executed"] is False and receipt["release_ready"] is False
         and receipt["missing"] == COMPILE_MISSING, "do not relabel Linux or partial evidence")
    need(provenance["source_commit"] == binding["source_commit"] and provenance["source_tree"] == binding["source_tree"]
         and provenance["lock_sha256"] == binding["lock_sha256"] and provenance["compiler_host_sha256"] == LINUX_NODE_SHA
         and provenance["compiler_host_version"] == "v24.24.0" and provenance["git_raw_commit_and_tree_rehashed"] is True
         and provenance["application_execution"] is False and provenance["dependency_acquisition"] is False, "producer provenance differs")
    files = receipt["files"]
    need(type(files) is list and 9 <= len(files) <= 512, "invalid file count")
    inventory = {}
    for f in files:
        need(type(f) is dict and set(f) == {"role","path","sha256","size"} and isinstance(f["path"],str)
             and isinstance(f["sha256"],str) and HEX.fullmatch(f["sha256"])
             and type(f["size"]) is int and 0 < f["size"] <= MAX_FILE, "bad receipt leaf")
        path = f["path"]
        role = FIXED.get(path, "node-chunk" if CHUNK.fullmatch(path) else None)
        need(role is not None and f["role"] == role and path not in inventory, "wrong role, duplicate or noncanonical path")
        inventory[path] = f
    need(list(inventory) == sorted(inventory) and set(FIXED) <= set(inventory)
         and len(inventory) == len({p.casefold() for p in inventory}) and sum(f["size"] for f in files) <= MAX_TOTAL, "missing entry or aliased inventory")
    closure = receipt["dependency_closure"]
    need(set(closure) == {"resolution_complete","external_specifiers","unresolved_specifiers","native_dependencies","local_edges"}
         and closure["resolution_complete"] is False and closure["external_specifiers"] == closure["unresolved_specifiers"], "false resolution claim")
    def valid_specifiers(items):
        return type(items) is list and len(items)<=512 and all(isinstance(q,str) and PACKAGE_SPEC.fullmatch(q) for q in items) and items==sorted(set(items))
    need(all(valid_specifiers(x) for x in (closure["external_specifiers"],closure["native_dependencies"],
             traversal["source_external_specifiers"],traversal["emitted_external_specifiers"]))
         and closure["external_specifiers"] == traversal["source_external_specifiers"] and
         set(traversal["emitted_external_specifiers"]) <= set(closure["external_specifiers"]), "source/emitted specifiers differ")
    graph = closure["local_edges"]
    need(type(graph) is dict and set(graph) == set(inventory) and graph == traversal["local_edges"]
         and traversal["worker_count"] == 7 and traversal["server_dynamic_chunk_eager"] is False
         and traversal["eager_third_party"] == [] and set(traversal["records"]) == set(inventory), "incomplete static graph")
    for name, record in traversal["records"].items():
        need(set(record) == {"static","dynamic","builtin","third_party"} and
             all(type(xs) is list and xs == sorted(set(xs)) and all(isinstance(x,str) for x in xs) for xs in record.values())
             and set(record["static"]+record["dynamic"]) == set(graph[name])
             and set(graph[name]) <= set(inventory), "unknown or inconsistent module edge")
    def reachable(roots, include_dynamic):
        seen=set();pending=list(roots)
        while pending:
            name=pending.pop()
            if name in seen:continue
            seen.add(name)
            record=traversal["records"][name]
            pending.extend(record["static"])
            if include_dynamic:pending.extend(record["dynamic"])
        return seen
    eager=reachable(["lib/server.mjs"],False)
    dynamic=traversal["server_dynamic_chunk"]
    need(reachable(FIXED,True)==set(inventory) and
         eager==set(traversal["eager_files"]) and
         dynamic in inventory and dynamic not in eager and
         any(dynamic in traversal["records"][n]["dynamic"] for n in eager) and
         not any(traversal["records"][n]["third_party"] for n in eager),
         "static guarded entry/reachability differs")
    return inventory


def build_packet(binding, compiled, provenance, traversal, files, notices):
    receipt, prov, graph = map(obj,(compiled,provenance,traversal))
    inventory = rows(receipt, graph, prov, binding)
    need(set(files)==set(inventory) and set(notices)==set(NOTICES),"missing/extra transfer member")
    result = {"schema_version":1,"status":"public-reviewed-source-transfer-linux-compile-only",
      "binding":binding,"producer_target":"linux-x64","deterministic_two_builds":True,
      "compile_receipt":encoded(compiled),"provenance":encoded(provenance),"static_traversal":encoded(traversal),
      "files":[{"path":p,"role":inventory[p]["role"],**encoded(raw)} for p,raw in sorted(files.items())],
      "notices":[{"path":p,**encoded(raw)} for p,raw in sorted(notices.items())],
      "runtime_verified":False,"release_ready":False}
    # Validate immediately with same strict reader: no network or execution.
    validate_packet(result,binding,notices)
    return result


def validate_packet(packet,binding,notices):
    need(set(packet)=={"schema_version","status","binding","producer_target","deterministic_two_builds","compile_receipt","provenance","static_traversal","files","notices","runtime_verified","release_ready"}
         and type(packet["schema_version"]) is int and packet["schema_version"]==1
         and packet["status"]=="public-reviewed-source-transfer-linux-compile-only"
         and packet["binding"]==binding and packet["producer_target"]=="linux-x64"
         and packet["deterministic_two_builds"] is True and packet["runtime_verified"] is False and packet["release_ready"] is False,
         "wrong packet source/run/version or authority")
    receipt, provenance, traversal = (obj(decoded(packet[x],MAX_METADATA)) for x in ("compile_receipt","provenance","static_traversal"))
    inventory = rows(receipt,traversal,provenance,binding)
    files={}
    for row in packet["files"]:
        need(set(row)=={"path","role","size","sha256","base64"} and row["path"] in inventory and row["path"] not in files,"extra/duplicate packet file")
        want=inventory[row["path"]]
        need({k:row[k] for k in ("path","role","size","sha256")}==want,"packet member not bound to compile receipt")
        files[row["path"]]=decoded({k:row[k] for k in ("size","sha256","base64")},MAX_FILE)
    need(set(files)==set(inventory) and sum(map(len,files.values()))<=MAX_TOTAL,"incomplete packet files")
    observed={}
    for row in packet["notices"]:
        need(set(row)=={"path","size","sha256","base64"} and row["path"] in notices and row["path"] not in observed,"invalid source notice path")
        raw=decoded({k:row[k] for k in ("size","sha256","base64")},MAX_METADATA)
        need(raw==notices[row["path"]],"source notice differs from exact current source")
        observed[row["path"]]=raw
    need(set(observed)==set(NOTICES),"omitted source notice")
    return receipt,traversal,files


def stage_files(stage, inventory):
    need(stage.is_absolute() and stage.resolve(strict=True)==stage and stage.is_dir()
         and {x.name for x in stage.iterdir()}=={"lib"} and (stage/"lib").is_dir()
         and not (stage/"lib").is_symlink(),"invalid compiler stage path")
    need({str(x.relative_to(stage)) for x in (stage/"lib").iterdir()}==set(inventory),"extra stage leaf")
    result={}
    for name,row in inventory.items():
        raw=exact(stage/name,MAX_FILE,row["sha256"])
        need(len(raw)==row["size"] and stat.S_IMODE((stage/name).lstat().st_mode)==0o600,"stage leaf size/mode differs")
        result[name]=raw
    return result


def checked_runner_path(path, exists=True):
    temp=Path(os.environ["RUNNER_TEMP"]).resolve(strict=True)
    path=Path(path).absolute()
    need(path!=temp and temp in path.parents and ROOT not in path.parents and path.resolve(strict=exists)==path,"fixture path outside disposable runner")
    return path


def produce(a):
    binding=source_binding("linux-x64")
    stages=[checked_runner_path(p) for p in (a.first_stage,a.second_stage)]
    evidence=[checked_runner_path(p) for p in (a.first_evidence,a.second_evidence)]
    out=checked_runner_path(a.packet,False)
    roots=stages+evidence+[out]
    held_path=checked_runner_path(a.held_report)
    need(len(set(roots+[held_path]))==6 and not any(x in y.parents for x in roots+[held_path] for y in roots+[held_path] if x!=y),"overlapping producer inputs")
    need([x.name for x in stages+evidence+[held_path,out]] ==
         ["first-stage","second-stage","first-evidence","second-evidence","held.json","source-js-input.packet.json"]
         and all(x.parent==out.parent for x in roots+[held_path]),"unexpected disposable producer layout")
    # The held report is freshly obtained from the exact source checkout by
    # the trusted workflow. Clean held paths is a necessary scoped input,
    # not a release/license claim by itself.
    held=obj(exact(held_path,MAX_METADATA))
    need(held["status"]=="clean" and held["counts"]["held_original_blob"]==0 and held["counts"]["held_path_unreviewed"]==0 and held["counts"]["exceptions_not_exactly_present"]==0,"held assets not cleared for source-only transfer")
    first=[exact(evidence[0]/n,MAX_METADATA) for n in ("compile-receipt.json","provenance.json","static-traversal.json")]
    second=[exact(evidence[1]/n,MAX_METADATA) for n in ("compile-receipt.json","provenance.json","static-traversal.json")]
    need(first==second,"compiler outputs/provenance/static graph not deterministic")
    inv=rows(obj(first[0]),obj(first[2]),obj(first[1]),binding)
    rows(obj(second[0]),obj(second[2]),obj(second[1]),binding)
    data=stage_files(stages[0],inv)
    need(data==stage_files(stages[1],inv),"compiler stage bytes not deterministic")
    notices={p:git("show",f"HEAD:{p}") for p in NOTICES}
    packet=build_packet(binding,*first,data,notices)
    raw=(json.dumps(packet,sort_keys=True,separators=(",",":"))+"\n").encode("utf-8")
    need(0<len(raw)<=MAX_PACKET and not out.exists(),"packet bound or preexisting output")
    with out.open("xb") as f:f.write(raw)
    os.chmod(out,0o600)
    print(json.dumps({"status":"source-only-packet-produced","packet_sha256":sha(raw),"bytes":len(raw),"source_commit":binding["source_commit"],"source_tree":binding["source_tree"],"version":binding["version"],"file_count":len(inv),"runtime_verified":False,"release_ready":False},sort_keys=True))


def trusted_module(rel,digest,name):
    file=ROOT/rel
    raw=exact(file,128*1024,digest)
    mod=types.ModuleType(name)
    mod.__file__=str(file)
    sys.modules[name]=mod
    try:exec(compile(raw,str(file),"exec",dont_inherit=True),mod.__dict__)
    finally:sys.modules.pop(name,None)
    return mod


def consume(a):
    binding=source_binding("windows-x64")
    packet_path=checked_runner_path(a.packet)
    need(packet_path.name=="source-js-input.packet.json" and {x.name for x in packet_path.parent.iterdir()}=={packet_path.name}
         and HEX.fullmatch(a.sha256),"unexpected artifact inventory or digest")
    reader=trusted_module(WIN_READER,WIN_SHA,"_tori_jsreadback_reader")
    driver=trusted_module(ABI_DRIVER,ABI_SHA,"_tori_jsreadback_abi_driver")
    need(driver.trusted_context("windows-x64")==binding["source_commit"],"existing ABI trust context differs")
    packet_size=packet_path.lstat().st_size
    need(type(packet_size) is int and 0<packet_size<=MAX_PACKET,"packet size exceeds bound")
    win_raw=reader.read_file(packet_path,packet_size)
    need(len(win_raw)<=MAX_PACKET and sha(win_raw)==a.sha256,"transferred packet digest differs")
    notices={p:git("show",f"HEAD:{p}") for p in NOTICES}
    receipt,graph,files=validate_packet(obj(win_raw),binding,notices)
    link=driver.load_reviewed_link_verifier()
    parent=Path(os.environ["RUNNER_TEMP"]).resolve(strict=True)
    with tempfile.TemporaryDirectory(prefix="tori-jsreadback-",dir=parent) as tmp:
        root=Path(tmp)
        env=driver.isolated_env(root,"windows-x64")
        inputs=root/"inputs";inputs.mkdir()
        manifest=driver.download(inputs,"SHASUMS256.txt",driver.MANIFEST)
        node=driver.download(inputs,"win-x64/node.exe",driver.WINDOWS_EXE)
        linked=link.verify(manifest,node,None)
        need(linked["status"]=="verified-official-windows-node-runtime-link-source" and linked["release_ready"] is False,"official Node readback failed")
        stage=root/"static-text";stage.mkdir();(stage/"lib").mkdir()
        study=[]
        for row in receipt["files"]:
            path=stage/row["path"]
            with path.open("xb") as f:f.write(files[row["path"]])
            raw=reader.read_file(path,row["size"])
            need(sha(raw)==row["sha256"],"Windows-held JS bytes differ")
            study.append({"path":row["path"],"sha256":row["sha256"],"text":raw.decode("utf-8",errors="strict")})
        need({p.relative_to(stage).as_posix() for p in (stage/"lib").iterdir()}==set(files),"extra Windows stage leaf")
        parser=root/"static-parse.mjs"
        parsebytes=exact(ROOT/PARSER,128*1024,PARSER_SHA)
        with parser.open("xb") as f:f.write(parsebytes)
        need(reader.read_file(parser,len(parsebytes))==parsebytes,"parser bytes changed")
        # Parse only the exact held and digest-checked text passed through stdin.
        # The Node executable and trusted parser are opened without write/delete
        # sharing for the duration of the controlled child on this hosted runner.
        payload=json.dumps({"files":study,"records":graph["records"]},separators=(",",":")).encode()
        need(len(payload)<=MAX_PACKET,"native parser input exceeds limit")
        api=reader.WindowsFileAPI()
        with api.open_read(node) as nh, api.open_read(parser) as ph:
            ni=api.identity(nh);pi=api.identity(ph)
            reader.check_identity(ni,driver.WINDOWS_EXE[0]);reader.check_identity(pi,len(parsebytes))
            need(sha(api.read(nh,driver.WINDOWS_EXE[0]+1))==driver.WINDOWS_EXE[1] and api.read(ph,len(parsebytes)+1)==parsebytes,"held executable/parser bytes differ")
            with api.open_read(node) as other_node, api.open_read(parser) as other_parser:
                need(api.identity(other_node)==ni and api.identity(other_parser)==pi,"held path identity differs")
                result=subprocess.run([str(node),"--experimental-vm-modules",str(parser)],input=payload,
                    cwd=root,env=env,capture_output=True,timeout=120,check=False)
                need(api.identity(nh)==ni==api.identity(other_node) and api.identity(ph)==pi==api.identity(other_parser),"parser inputs changed during syntax observation")
        need(result.returncode==0 and len(result.stdout)<=MAX_METADATA and len(result.stderr)<=16384,"Windows Node syntax observation failed")
        observed=obj(result.stdout)
        need(set(observed)=={"status","target","node","abi","files","records","runtime_evaluated","release_ready"}
             and observed["status"]=="windows-native-node-static-parse-only" and observed["target"]=="windows-x64"
             and observed["node"]=="v24.24.0" and observed["abi"]=="137" and observed["files"]==len(files)
             and observed["runtime_evaluated"] is False and observed["release_ready"] is False,"unexpected parser receipt")
        expected={k:{z:r[z] for z in ("static","builtin","third_party")} for k,r in graph["records"].items()}
        need(observed["records"]==expected,"actual Windows static graph differs")
        for row in receipt["files"]:
            need(sha(reader.read_file(stage/row["path"],row["size"]))==row["sha256"],"Windows stage changed after parse")
        need(reader.read_file(parser,len(parsebytes))==parsebytes,"Windows parser changed after parse")
        print(json.dumps({"status":"verified-windows-node-static-source-readback-only","schema_version":1,"binding":binding,"producer_target":"linux-x64","target_observation":"windows-x64",
           "packet_sha256":a.sha256,"verified_files":len(files),"verified_bytes":sum(map(len,files.values())),
           "official_node":linked,"native_static_graph_sha256":sha(result.stdout),"target_native_syntax_verified":True,
           "target_native_static_graph_verified":True,"dynamic_import_execution_verified":False,
           "normal_package_resolution_verified":False,"runtime_verified":False,"release_ready":False},sort_keys=True))


def main():
    p=argparse.ArgumentParser(description=__doc__); subs=p.add_subparsers(dest="action",required=True)
    x=subs.add_parser("produce")
    for n in ("first-stage","second-stage","first-evidence","second-evidence","held-report","packet"):
        x.add_argument("--"+n,required=True,type=Path)
    y=subs.add_parser("consume");y.add_argument("--packet",required=True,type=Path);y.add_argument("--sha256",required=True)
    a=p.parse_args()
    try:
        (produce if a.action=="produce" else consume)(a)
    except Exception as exc:
        print(json.dumps({"status":"blocked","error_type":type(exc).__name__,"release_ready":False}))
        return 2
    return 0

if __name__=="__main__":
    sys.exit(main())
