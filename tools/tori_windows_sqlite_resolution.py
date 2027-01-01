"""Non-evaluating exact Windows SQLite selected-CJS path observation.

Uses only the current same-job source-built addon and exact reviewed package
text. No package install, scripts, normal bindings invocation, DB or app.
"""
from __future__ import annotations
import base64,contextlib,hashlib,json,os,posixpath,re,stat,sys,types
from pathlib import Path
import urllib.request

HERE=Path(__file__).resolve().parent
ROOT=HERE.parent
LOCK_SHA="b807ad943760472c8d367ceb24e13e9b565a2a57bc1f117cfaccbdc21d582c68"
PINS_SHA="7025c18124da213817a16d23fc336030d860521e87b8dbb05e2ce99664179645"
PROBE_SHA="05dd43ea95e18dddd28604d3acec414e57a9fb13211b6988d443357e34b07fbe"
READER_SHA="09c5a5b031ebf6e6e091277ef408c0cbd5b495b995e208766d55b2694488affe"
PINS_PATH=HERE/"tori_windows_sqlite_resolution_pins.json"
WRAPPERS=("database.js","index.js","methods/aggregate.js","methods/backup.js","methods/function.js","methods/inspect.js","methods/pragma.js","methods/serialize.js","methods/table.js","methods/transaction.js","methods/wrappers.js","sqlite-error.js","util.js")
DEP_SELECTION={"bindings":("LICENSE.md","bindings.js","package.json"),"file-uri-to-path":("LICENSE","index.js","package.json")}
NATIVE="node_modules/better-sqlite3/build/Release/better_sqlite3.node"
SELECTED=set([f"node_modules/better-sqlite3/lib/{x}" for x in WRAPPERS]+["node_modules/better-sqlite3/LICENSE","node_modules/better-sqlite3/package.json",NATIVE]+
    [f"node_modules/{name}/{leaf}" for name,names in DEP_SELECTION.items() for leaf in names])
DEP_PINS={
 "bindings": {"version":"1.5.0","archive_size":4174,"archive_sha256":"d77781178c5bd89a91b1f6c5556acd511b1b5927eb13e2ad8189cac29eeb0907","archive_integrity":"sha512-p2q/t/mhvuOj/UeLlV6566GD/guowlr0hHxClI0W9m7MWYkL1F0hLo+0Aexs9HSPCtR1SXQ0TD3MMKrXZajbiQ==","source_commit":"bcdc7cadf839ef84c9bd9e21c697f2a727b2b1d3","source_file_match_count":4,"unpacked_size":11230},
 "file-uri-to-path":{"version":"1.0.0","archive_size":3549,"archive_sha256":"5440cdf67e75ab96f36a6be63c1d4c3d54255b1d0970273710fecfebfab06fb3","archive_integrity":"sha512-0Zt+s3L7Vf1biwWZ29aARiVYLx7iMGnEUl9x33fbB/j3jR81u/O2LbqK+Bm1CDSNDKVtJ/YjwY7TUd5SkeLQLw==","source_commit":"db012b4db2c9da9f6eeb5202b4a493450482e0e4","source_file_match_count":10,"unpacked_size":8068},
}
class Blocked(ValueError): pass
def need(ok,message):
    if not ok:raise Blocked(message)
def sha(raw): return hashlib.sha256(raw).hexdigest()

def snapshot(st):return st.st_dev,st.st_ino,st.st_mode,st.st_nlink,st.st_size,st.st_mtime_ns,st.st_ctime_ns

def read_exact(path,digest,maximum):
    before=path.lstat()
    need(path.is_absolute() and path.resolve(strict=True)==path and stat.S_ISREG(before.st_mode)
         and before.st_nlink==1 and 0<before.st_size<=maximum and not getattr(before,"st_file_attributes",0)&0x400,"invalid reviewed input")
    flags=os.O_RDONLY|getattr(os,"O_NOFOLLOW",0)|getattr(os,"O_NONBLOCK",0)|getattr(os,"O_BINARY",0)
    with os.fdopen(os.open(path,flags),"rb") as stream:
        need(snapshot(before)==snapshot(os.fstat(stream.fileno())),"input changed before read")
        raw=stream.read(maximum+1)
        need(len(raw)==before.st_size and sha(raw)==digest and snapshot(before)==snapshot(os.fstat(stream.fileno()))==snapshot(path.lstat()),"input bytes changed")
    return raw

def validate_pins(raw):
    need(sha(raw)==PINS_SHA,"exact reviewed dependency pins changed")
    p=json.loads(raw)
    need(p["schema_version"]==1 and p["lock_sha256"]==LOCK_SHA and
         p["scope"]=="exact selected normal CJS resolution only, no package evaluation or release","wrong source pin scope")
    packages=p["packages"]
    need([x["package"] for x in packages]==list(DEP_PINS),"extra or missing dependency")
    for row in packages:
        name=row["package"];want=DEP_PINS[name]
        need(all(row[k]==v for k,v in want.items()) and row["license"]=="MIT" and
             row["archive_url"]==f"https://registry.npmjs.org/{name}/-/{name}-{want['version']}.tgz" and
             row["selected_members"]==list(DEP_SELECTION[name]),"dependency version/source/archive identity differs")
        all_members=row["all_members"]
        need(len(all_members)==want["source_file_match_count"] and sum(x["size"] for x in all_members)==want["unpacked_size"]
             and len({x["path"] for x in all_members})==len(all_members)
             and set(row["selected_members"])<={x["path"] for x in all_members},"dependency member inventory differs")
    return packages

def load_pins():return validate_pins(read_exact(PINS_PATH,PINS_SHA,65536))

def archive_identity(raw,pin):
    need(len(raw)==pin["archive_size"] and sha(raw)==pin["archive_sha256"] and
         "sha512-"+base64.b64encode(hashlib.sha512(raw).digest()).decode("ascii")==pin["archive_integrity"],
         "reviewed exact lock archive differs")

class NoRedirect(urllib.request.HTTPRedirectHandler):
    def redirect_request(self,*args,**kwargs):raise Blocked("unexpected registry redirect")

def acquire_pinned(row,verify_members):
    url=row["archive_url"]
    req=urllib.request.Request(url,headers={"User-Agent":"Tori-reviewed-sqlite-normal-resolution-fixture/1"})
    with urllib.request.build_opener(urllib.request.ProxyHandler({}),NoRedirect).open(req,timeout=30) as response:
        need(response.geturl()==url,"unexpected exact registry origin")
        raw=response.read(row["archive_size"]+1)
    archive_identity(raw,row)
    return verify_members(raw,row["all_members"])

def selected_layout(data,deps,addon):
    names=["package.json","LICENSE",*["lib/"+name for name in WRAPPERS]]
    need(all(name in data for name in names) and set(deps)==set(DEP_SELECTION) and type(addon) is bytes and 0<len(addon)<=16*1024**2,
         "incomplete same-job selected SQLite source component")
    out={f"node_modules/better-sqlite3/{name}":data[name] for name in names}
    for pkg,paths in DEP_SELECTION.items():
        need(all(name in deps[pkg] for name in paths),"missing selected dependency member")
        out.update({f"node_modules/{pkg}/{name}":deps[pkg][name] for name in paths})
    out[NATIVE]=addon
    need(set(out)==SELECTED and all(type(v) is bytes and len(v)>0 for v in out.values()),"unexpected selected layout")
    return out

def materialize(root,wanted):
    need(set(wanted)==SELECTED and not root.exists() and not root.is_symlink(),"preexisting or unexpected resolver layout")
    root.mkdir()
    for name,raw in sorted(wanted.items()):
        dest=root/name;dest.parent.mkdir(parents=True,exist_ok=True)
        with dest.open("xb") as out:out.write(raw)

def directory_inventory(root,wanted):
    # Don't recursively discover arbitrary paths. Observe only the exact newly
    # created directories, refusing any extra/reparse/aliased child first.
    expected={}
    for leaf in wanted:
        parts=leaf.split("/")
        for i,child in enumerate(parts):
            parent="/".join(parts[:i]);expected.setdefault(parent,set()).add(child)
    for rel,names in sorted(expected.items(),key=lambda x:len(x[0].split("/")) if x[0] else 0):
        path=root/rel
        st=path.lstat()
        need(path.resolve(strict=True)==path and stat.S_ISDIR(st.st_mode) and not getattr(st,"st_file_attributes",0)&0x400
             and {p.name for p in path.iterdir()}==names,"extra, missing or linked resolver stage directory")
    return expected

def readback(reader,root,wanted):
    directory_inventory(root,wanted)
    for name,raw in wanted.items():
        need(reader.read_file(root/name,len(raw))==raw,"resolver exact member changed")

def literal_plan():
    result={}
    for name in WRAPPERS:result["node_modules/better-sqlite3/lib/"+name]=[]
    base="node_modules/better-sqlite3/lib/"
    result[base+"database.js"]=["./methods/"+n for n in ("aggregate","backup","function","inspect","pragma","serialize","table","transaction","wrappers")]+["./sqlite-error","./util","bindings","fs","path"]
    result[base+"index.js"]=["./database","./sqlite-error"]
    for name in ("aggregate","backup","function","pragma","serialize","table","transaction","wrappers"):
        result[base+"methods/"+name+".js"]=["../util"]
    result[base+"methods/backup.js"]+=["fs","path","util"]
    result["node_modules/bindings/bindings.js"]=["file-uri-to-path","fs","path"]
    result["node_modules/file-uri-to-path/index.js"]=["path"]
    edges=[]
    for caller,specs in sorted(result.items()):
        for spec in sorted(specs):
            dest=("builtin:"+spec if spec in ("fs","path","util") else
                  "node_modules/bindings/bindings.js" if spec=="bindings" else
                  "node_modules/file-uri-to-path/index.js" if spec=="file-uri-to-path" else
                  posixpath.normpath(posixpath.join(posixpath.dirname(caller),spec))+".js")
            edges.append([caller,spec,dest])
    return edges

def expected_observation():
    parent="node_modules/better-sqlite3/"
    candidates=[parent+prefix+"better_sqlite3.node" for prefix in (
        "build/","build/Debug/","build/Release/","out/Debug/","Debug/","out/Release/","Release/","build/default/",
        "compiled/24.24.0/win32/x64/","addon-build/release/install-root/","addon-build/debug/install-root/",
        "addon-build/default/install-root/","lib/binding/node-v137-win32-x64/")]
    return {"target":"windows-x64","nodeVersion":"v24.24.0","moduleABI":137,
        "entry":"node_modules/better-sqlite3/lib/index.js","edges":literal_plan(),"sourceFilesObserved":15,"literalEdgesResolved":31,
        "nativeCandidates":[[path,path if i==2 else None] for i,path in enumerate(candidates)],"nativeCandidateCount":13,
        "packageEvaluated":False,"nativeAddonLoadedByResolver":False,"normalBindingInvoked":False,"runtimeVerified":False,"releaseReady":False}

def load_reader():
    path=ROOT/"scripts/tori_hosted_windows_file.py"
    raw=read_exact(path,READER_SHA,128*1024)
    name="_tori_sqlite_resolution_win32_reader"
    need(name not in sys.modules,"unexpected prior helper module")
    mod=types.ModuleType(name);mod.__file__=str(path);sys.modules[name]=mod
    try:exec(compile(raw,str(path),"exec",dont_inherit=True),mod.__dict__)
    finally:sys.modules.pop(name,None)
    return mod

def observe(state,driver,root,runtime_env,node,addon,addon_row,data,verify_members,records):
    state["phase"]="normal-resolution-review-exact-locked-inputs"
    pins=load_pins()
    read_exact(ROOT/"pnpm-lock.yaml",LOCK_SHA,2*1024**2)
    probe_bytes=read_exact(HERE/"native-better-sqlite-fixture/resolve.cjs",PROBE_SHA,32768)
    reader=load_reader()
    need(not any(k in runtime_env for k in ("NODE_PATH","NODE_OPTIONS","NODE_BINDINGS_ARROW","NODE_BINDINGS_COMPILED_DIR")),"unreviewed resolver environment")
    state["phase"]="normal-resolution-acquire-two-exact-reviewed-text-archives"
    deps={p["package"]:acquire_pinned(p,verify_members) for p in pins}
    manifests={p["package"]:json.loads(deps[p["package"]]["package.json"]) for p in pins}
    need(manifests["bindings"]["name"]=="bindings" and manifests["bindings"]["version"]=="1.5.0" and manifests["bindings"]["license"]=="MIT"
         and manifests["bindings"]["dependencies"]=={"file-uri-to-path":"1.0.0"}
         and manifests["file-uri-to-path"]["name"]=="file-uri-to-path" and manifests["file-uri-to-path"]["version"]=="1.0.0" and manifests["file-uri-to-path"]["license"]=="MIT"
         and not manifests["file-uri-to-path"].get("dependencies"),"selected dependency manifest differs")
    sqlite=json.loads(data["package.json"])
    need(sqlite["name"]=="better-sqlite3" and sqlite["version"]=="12.2.0" and sqlite["license"]=="MIT"
         and sqlite["dependencies"]=={"bindings":"^1.5.0","prebuild-install":"^7.1.1"}
         and sqlite["scripts"]["install"]=="prebuild-install || node-gyp rebuild --release","SQLite runtime/lifecycle dependency distinction differs")
    state["phase"]="normal-resolution-materialize-only-current-same-job-component"
    size=addon_row["size"];need(type(size) is int and 0<size<=16*1024**2,"source-built addon bound")
    native=reader.read_file(addon,size)
    need(len(native)==size and sha(native)==addon_row["sha256"],"same-job source-built addon changed")
    wanted=selected_layout(data,deps,native)
    stage=root/"normal-resolution";materialize(stage,wanted);readback(reader,stage,wanted)
    probe=root/"resolve.cjs"
    with probe.open("xb") as stream:stream.write(probe_bytes)
    state["phase"]="normal-resolution-hold-exact-node-probe-and-22-stage-files"
    api=reader.WindowsFileAPI()
    files=[(node,*driver.WINDOWS_EXE),(probe,len(probe_bytes),PROBE_SHA),*[(stage/name,len(raw),sha(raw)) for name,raw in wanted.items()]]
    with contextlib.ExitStack() as stack:
        observations=[]
        for path,n,digest in files:
            h=stack.enter_context(api.open_read(path));identity=api.identity(h);reader.check_identity(identity,n)
            need(sha(api.read(h,n+1))==digest,"held native or resolver input changed")
            second=stack.enter_context(api.open_read(path));need(api.identity(second)==identity,"named input identity differs")
            observations.append((h,second,identity))
        state["phase"]="normal-resolution-observe-official-node-paths-without-evaluation"
        output=json.loads(driver.run("observe-selected-cjs-resolve-only",[node,probe,stage],runtime_env,root,records,timeout=120))
        need(output==expected_observation(),"actual target path resolution differs from reviewed graph")
        need(all(api.identity(a)==api.identity(b)==identity for a,b,identity in observations),"held resolver input changed")
    state["phase"]="normal-resolution-recheck-exact-member-inventory"
    readback(reader,stage,wanted)
    need(reader.read_file(probe,len(probe_bytes))==probe_bytes and reader.read_file(addon,size)==native,"same-job source/probe changed")
    return {"status":"verified-windows-selected-sqlite-cjs-paths-without-evaluation","lock_sha256":LOCK_SHA,
            "packages":["better-sqlite3@12.2.0","bindings@1.5.0","file-uri-to-path@1.0.0"],
            "dependencies":[{"package":p["package"]+"@"+p["version"],"archive_sha256":p["archive_sha256"],"archive_integrity":p["archive_integrity"],
                             "archive_members_verified":len(p["all_members"]),"source_commit":p["source_commit"],"license":p["license"]} for p in pins],
            "selected_files":[{"path":name,"size":len(raw),"sha256":sha(raw)} for name,raw in sorted(wanted.items())],
            "same_job_native_addon_sha256":addon_row["sha256"],"omitted_lifecycle_dependency":"prebuild-install@7.1.3",
            "observation":output,"normal_binding_invocation_verified":False,"full_native_dependency_closure_verified":False,
            "runtime_verified":False,"release_ready":False}
