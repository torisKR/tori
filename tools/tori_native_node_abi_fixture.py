"""Owned synthetic Node N-API10 and V8 ABI137 native-host fixture.

Only owned-repo, main-target GitHub-hosted CI context; no app,
provider, credentials, package lifecycle, signing, install or release.
"""
import argparse
import hashlib
import json
import os
from pathlib import Path
import platform
import re
import shutil
import stat
import struct
import subprocess
import sys
import tarfile
import tempfile
import types
import urllib.error
import urllib.request

# These exact official release checksums were independently verified against
# the Node release signature/key. No mutable package source is consulted.
BASE = "https://nodejs.org/dist/v24.24.0/"
MANIFEST = (3171, "b32739fdcdf461db1b6a446350f9fbc8fe147e65bc38976015c6553181de21cb")
HEADERS = (577896, "d1457d79ca67a0ecdeaf4b3b08bbdc4a077762a0bfc1aec92162bc131ac2804d")
WINDOWS_EXE = (91081032, "48d1892809ac34d21aed7b21b3fbf6d6a4273b34a6637215e02f2d8fcefcb38e")
WINDOWS_LIB = (2988566, "a0a84aa03917b578d286010b7521837e9ff1136ffb2e4a406c14316c33fd06f7")
MAC_ARCHIVE = (53188409, "a729e07b7a04780eaf657544ab0a6d6c25a64a06f835cbc4caf50d9fe4126e14")
MAC_NODE = (122846176, "83f766c7d54f39f0f8f99bf6ae4364c1db505399c2fb270155d3d975d2789c37")
MAC_LICENSE = (157609, "0d3371e921ea91519c5fb046f169eb2fb3ac3a9cee53d06a7e87604425dc491b")
HEADER_INVENTORY = "0f5daa6e5164833b458e117bc9e6856583de809af20d2710f89fd2debdfa04ec"
SOURCE_HASHES = {
    "napi.cc": "01f673075b09186a2602ee6706b26182147cd452da8c8ee3b8bb5482d7800987",
    "v8.cc": "72c6b5265c095d1a4190d1561252f8c42cb14e2cb054baccd77f7646aa793dfc",
    "smoke.cjs": "3469510beea40b85853a533b5f915f9c33e2e956c1849ad1ea79cc8529077ab8",
}
FIXTURES = Path(__file__).resolve().with_name("native-node-abi-fixture")
LINK_VERIFIER_PATH = Path(__file__).resolve().with_name("tori_windows_node_link_input.py")
LINK_VERIFIER_SHA256 = "629622a829b438b22f7abb41a21ae3ec6c704aad9355b5a0681eca5cd5d02d20"
TARGETS = ("macos-arm64", "windows-x64")


class Blocked(ValueError):
    pass


def need(ok, reason):
    if not ok:
        raise Blocked(reason)


def sha(raw):
    return hashlib.sha256(raw).hexdigest()


def file_row(path, limit=256*1024**2):
    st = path.lstat()
    need(stat.S_ISREG(st.st_mode) and st.st_nlink==1 and 0<st.st_size<=limit and
         not getattr(st,"st_file_attributes",0)&getattr(stat,"FILE_ATTRIBUTE_REPARSE_POINT",0x400),
         "unexpected linked/special/oversize input")
    h=hashlib.sha256()
    with path.open("rb") as f:
        before=os.fstat(f.fileno())
        need(os.path.samestat(st,before),"input identity changed")
        remaining=before.st_size
        while remaining:
            b=f.read(min(remaining,1024*1024));need(b,"input truncated")
            h.update(b);remaining-=len(b)
        after=os.fstat(f.fileno());current=path.lstat()
        need(not f.read(1) and os.path.samestat(before,after) and os.path.samestat(before,current) and
             before.st_size==after.st_size==current.st_size and
             before.st_mtime_ns==after.st_mtime_ns==current.st_mtime_ns,
             "input changed during read")
    return {"size":st.st_size,"sha256":h.hexdigest()}


def exact(path, pin):
    want={"size":pin[0],"sha256":pin[1]}
    need(file_row(path)==want,"exact reviewed input bytes differ")
    return want


def load_reviewed_link_verifier():
    # Rebind the exact independently reviewed helper before evaluating any
    # helper byte. Read once, then compile that same verified buffer rather
    # than importing by name from sys.path or using cached bytecode.
    path=LINK_VERIFIER_PATH
    before=path.lstat()
    def identity(st):
        return st.st_dev,st.st_ino,st.st_mode,st.st_nlink,st.st_size,st.st_mtime_ns,st.st_ctime_ns
    need(path.is_absolute() and path.resolve(strict=True)==path and stat.S_ISREG(before.st_mode) and
         before.st_nlink==1 and 0<before.st_size<=128*1024 and
         not getattr(before,"st_file_attributes",0)&getattr(stat,"FILE_ATTRIBUTE_REPARSE_POINT",0x400),
         "reviewed Windows linker verifier source is linked/aliased or invalid")
    flags=os.O_RDONLY|getattr(os,"O_NOFOLLOW",0)|getattr(os,"O_NONBLOCK",0)|getattr(os,"O_BINARY",0)
    with os.fdopen(os.open(path,flags),"rb") as stream:
        need(identity(before)==identity(os.fstat(stream.fileno())),"link verifier source identity changed")
        raw=stream.read(128*1024+1)
        need(len(raw)==before.st_size and identity(before)==identity(os.fstat(stream.fileno()))==identity(path.lstat()) and
             sha(raw)==LINK_VERIFIER_SHA256,"independently reviewed Windows linker verifier source changed")
    module=types.ModuleType("_tori_reviewed_windows_node_link_input")
    module.__file__=str(path)
    exec(compile(raw,str(path),"exec",dont_inherit=True),module.__dict__)
    need(callable(getattr(module,"verify",None)),"reviewed linker verifier entrypoint absent")
    return module


class NoRedirect(urllib.request.HTTPRedirectHandler):
    def redirect_request(self,*args,**kwargs):
        raise Blocked("unexpected official input redirect")


def download(root, name, pin):
    need(name in ("SHASUMS256.txt","node-v24.24.0-headers.tar.xz","win-x64/node.exe",
                  "win-x64/node.lib","node-v24.24.0-darwin-arm64.tar.gz"),"unreviewed input name")
    dest=root/Path(name).name
    request=urllib.request.Request(BASE+name,headers={"User-Agent":"Tori-reviewed-native-ABI-fixture/1"})
    with urllib.request.build_opener(urllib.request.ProxyHandler({}),NoRedirect).open(request,timeout=60) as response,dest.open("xb") as out:
        need(response.geturl()==BASE+name,"unexpected input origin")
        remaining=pin[0];h=hashlib.sha256()
        while remaining:
            b=response.read(min(remaining,1024*1024));need(b,"official input truncated")
            out.write(b);h.update(b);remaining-=len(b)
        need(not response.read(1) and h.hexdigest()==pin[1],"official input size/hash mismatch")
    exact(dest,pin)
    return dest


def manifest_identity(raw):
    need(sha(raw)==MANIFEST[1],"reviewed signed manifest changed")
    rows={}
    for line in raw.decode("ascii").splitlines():
        m=re.fullmatch(r"([0-9a-f]{64})  ([A-Za-z0-9_./+-]+)",line)
        need(m and m[2] not in rows,"invalid manifest row")
        rows[m[2]]=m[1]
    for name,pin in (("node-v24.24.0-headers.tar.xz",HEADERS),("win-x64/node.exe",WINDOWS_EXE),
                     ("win-x64/node.lib",WINDOWS_LIB),("node-v24.24.0-darwin-arm64.tar.gz",MAC_ARCHIVE)):
        need(rows.get(name)==pin[1],"signed input checksum missing")


def relative_header(name):
    prefix="node-v24.24.0/include/node/"
    if not name.startswith(prefix):return None
    rel=name[len(prefix):]
    need(re.fullmatch(r"[A-Za-z0-9_./+-]{1,240}",rel) and all(x not in ("",".","..") for x in rel.split("/")),
         "unsafe header path")
    need(Path(rel).suffix in (".h",".inc",".gypi",".def",".gyp",".txt",".md",".S"),"unreviewed header type")
    return rel


def header_inventory(rows):
    return sha(json.dumps(sorted(rows,key=lambda x:x["path"]),sort_keys=True,separators=(",",":")).encode())


def extract_headers(archive, root):
    exact(archive,HEADERS)
    root.mkdir()
    rows=[];seen=set();total=0
    with tarfile.open(archive,"r:xz") as tar:
        for member in tar:
            need(member.name not in seen and (member.name=="node-v24.24.0" or member.name.startswith("node-v24.24.0/")) and
                 all(x not in ("",".","..") for x in member.name.split("/")) and len(seen)<5000,
                 "unexpected archive member/duplicate")
            seen.add(member.name)
            if member.isdir():continue
            need(member.isreg() and not member.issparse() and not member.linkname and 0<member.size<=2*1024**2,
                 "unexpected or linked header member")
            rel=relative_header(member.name)
            need(rel is not None,"unreviewed non-header archive member")
            total+=member.size;need(total<=128*1024**2,"header inventory too large")
            dest=root/rel;dest.parent.mkdir(parents=True,exist_ok=True)
            handle=tar.extractfile(member);need(handle is not None,"missing selected header")
            with handle:
                data=handle.read(member.size+1)
            need(len(data)==member.size,"truncated header")
            with dest.open("xb") as out:out.write(data)
            rows.append({"path":rel,**file_row(dest)})
    need(len(rows)==2810 and len({r["path"].casefold() for r in rows})==2810 and
         header_inventory(rows)==HEADER_INVENTORY,"reviewed exact header inventory mismatch")
    version=(root/"node_version.h").read_text()
    need(re.search(r"(?m)^#define NODE_MODULE_VERSION 137$",version) and
         re.search(r"(?m)^#define NODE_API_SUPPORTED_VERSION_MAX 10$",version),"wrong Node header ABI")
    return {"members":2810,"inventory_sha256":HEADER_INVENTORY,"module_abi":137,"napi_max":10}


def extract_mac(archive, root):
    exact(archive,MAC_ARCHIVE)
    want={"node-v24.24.0-darwin-arm64/bin/node":("node",MAC_NODE),
          "node-v24.24.0-darwin-arm64/LICENSE":("LICENSE",MAC_LICENSE)}
    seen=set();count=0
    with tarfile.open(archive,"r:gz") as tar:
        for member in tar:
            count+=1;need(count<=7000,"unexpected archive size")
            if member.name not in want:continue
            name,pin=want[member.name]
            need(name not in seen and member.isreg() and not member.issparse() and not member.linkname and
                 member.size==pin[0],"unexpected selected Mac Node archive member")
            seen.add(name)
            handle=tar.extractfile(member);need(handle is not None,"missing Mac selected bytes")
            dest=root/name
            with handle,dest.open("xb") as out:
                remaining=pin[0];h=hashlib.sha256()
                while remaining:
                    b=handle.read(min(remaining,1024*1024));need(b,"Mac input truncated")
                    out.write(b);h.update(b);remaining-=len(b)
                need(not handle.read(1) and h.hexdigest()==pin[1],"Mac selected hash differs")
            exact(dest,pin)
    need(count==5889 and seen=={"node","LICENSE"},"reviewed Mac inventory differs")
    node=root/"node"
    with node.open("rb") as f: head=f.read(32)
    need(len(head)==32 and struct.unpack_from("<IIII",head)[:2]==(0xfeedfacf,0x0100000c) and
         struct.unpack_from("<I",head,12)[0]==2,"not exact Mach-O ARM64 executable")
    os.chmod(node,0o700)
    return node


def trusted_context(target, env=None, event=None):
    e=os.environ if env is None else env
    want_os,want_arch=("macOS","ARM64") if target=="macos-arm64" else ("Windows","X64")
    repo="torisKR/tori"
    repo_id=1518362903
    def exact_sha(value):
        return type(value) is str and re.fullmatch(r"[0-9a-f]{40}",value) and value!="0"*40
    def exact_repo(value):
        return type(value) is dict and value.get("full_name")==repo and type(value.get("id")) is int and value["id"]==repo_id
    name=e.get("GITHUB_EVENT_NAME")
    need(target in TARGETS and e.get("GITHUB_ACTIONS")=="true" and e.get("GITHUB_REPOSITORY")==repo and
         e.get("GITHUB_REPOSITORY_ID")==str(repo_id) and name in ("workflow_dispatch","push","pull_request") and
         exact_sha(e.get("GITHUB_SHA")) and e.get("RUNNER_OS")==want_os and e.get("RUNNER_ARCH")==want_arch,
         "fixture requires exact owned main-target hosted runner")
    commit=e["GITHUB_SHA"]
    if name=="workflow_dispatch":
        need(e.get("GITHUB_REF")=="refs/heads/main","fixture dispatch must use exact main branch")
    else:
        if event is None:
            path=Path(e.get("GITHUB_EVENT_PATH",""))
            need(path.is_absolute() and path.is_file(),"GitHub event receipt unavailable")
            with path.open("rb") as stream: raw=stream.read(1024*1024+1)
            need(len(raw)<=1024*1024,"GitHub event receipt too large")
            event=json.loads(raw)
        need(type(event) is dict and exact_repo(event.get("repository")),"fixture event repository differs")
        if name=="push":
            need(e.get("GITHUB_REF")=="refs/heads/main" and event.get("ref")=="refs/heads/main" and
                 event.get("after")==commit,"fixture push must use exact main head")
        else:
            pr=event.get("pull_request")
            need(type(pr) is dict and event.get("action") in ("opened","synchronize","reopened") and
                 re.fullmatch(r"refs/pull/[1-9][0-9]*/merge",e.get("GITHUB_REF","")),"unreviewed pull-request event")
            head,base=pr.get("head"),pr.get("base")
            need(type(head) is dict and type(base) is dict and exact_repo(head.get("repo")) and exact_repo(base.get("repo")) and
                 base.get("ref")=="main" and exact_sha(head.get("sha")),"fixture requires owned pull request to main")
            commit=head["sha"]
    need(e.get("FIXTURE_SOURCE_COMMIT")==commit,"fixture checkout source SHA differs from trusted event")
    return commit


def isolated_env(root, target):
    home=root/"home";tmp=root/"tmp";home.mkdir();tmp.mkdir()
    e={k:str(home) for k in ("HOME","USERPROFILE","APPDATA","LOCALAPPDATA")}
    e.update({k:str(tmp) for k in ("TMPDIR","TMP","TEMP")})
    e.update(LANG="C",LC_ALL="C",TZ="UTC")
    if target=="windows-x64":
        e.update(SystemRoot=r"C:\Windows",WINDIR=r"C:\Windows",ComSpec=r"C:\Windows\System32\cmd.exe",
                 PATH=r"C:\Windows\System32;C:\Windows")
    else:e["PATH"]="/usr/bin:/bin:/usr/sbin:/sbin"
    return e


def run(label, argv, env, root, records, timeout=120):
    result=subprocess.run([str(x) for x in argv],cwd=root,env=env,stdin=subprocess.DEVNULL,
                          capture_output=True,timeout=timeout,check=False)
    need(len(result.stdout)+len(result.stderr)<=4*1024**2,"native fixture tool output too large")
    records.append({"step":label,"exit_code":result.returncode,"stdout_sha256":sha(result.stdout),"stderr_sha256":sha(result.stderr)})
    if result.returncode:
        # Only synthetic compile diagnostics; strip private temporary root.
        log=result.stderr.decode("utf-8",errors="replace")[-1600:].replace(str(root),"<fixture>")
        raise Blocked(label+" failed: "+log)
    return result.stdout.decode("utf-8",errors="replace")


def tool_row(path):
    # SDK/compiler binaries are read-only observed host inputs, not a
    # production toolchain authorization. Resolve only specified system paths.
    real=path.resolve(strict=True)
    return {"name":path.name,**file_row(real)}


def windows_tools(env):
    vs=Path("C:/Program Files/Microsoft Visual Studio/2022/Enterprise")
    version_file=vs/"VC/Auxiliary/Build/Microsoft.VCToolsVersion.default.txt"
    version=version_file.read_text(encoding="utf-8-sig").strip()
    need(re.fullmatch(r"14\.\d{2}\.\d{4,6}",version),"unreviewed Visual Studio 2022 toolset version")
    vc=vs/"VC/Tools/MSVC"/version
    bindir=vc/"bin/Hostx64/x64"
    sdk=Path("C:/Program Files (x86)/Windows Kits/10")
    sdkversion="10.0.26100.0"
    incs=[vc/"include",*(sdk/"Include"/sdkversion/x for x in ("ucrt","shared","um","winrt"))]
    libs=[vc/"lib/x64",*(sdk/"Lib"/sdkversion/x/"x64" for x in ("ucrt","um"))]
    need(all(x.is_dir() for x in incs+libs),"required exact Windows SDK/toolset directories unavailable")
    env["INCLUDE"]=os.pathsep.join(str(x) for x in incs)
    env["LIB"]=os.pathsep.join(str(x) for x in libs)
    env["PATH"]=str(bindir)+os.pathsep+env["PATH"]
    tools={x:bindir/(x+".exe") for x in ("cl","link","dumpbin")}
    for x in ("c1xx.dll","c2.dll"):tools[x]=bindir/x
    # Observed key CRT/SDK link inputs; this is not exhaustive dependency proof.
    proof={"toolset_version":version,"toolset_version_file_sha256":file_row(version_file)["sha256"],
           "sdk_version":sdkversion,"tools":{k:tool_row(v) for k,v in tools.items()},
           "selected_crt_sdk_libs":{name:tool_row(root/name) for root,names in
            ((libs[0],("msvcrt.lib","vcruntime.lib","msvcprt.lib","oldnames.lib")),
             (libs[1],("ucrt.lib",)),(libs[2],("kernel32.lib",))) for name in names}}
    return tools,proof


def mac_tools(env, root, records):
    developer=Path("/Applications/Xcode_16.4.app/Contents/Developer")
    need(developer.is_dir(),"review Xcode 16.4 native runner input unavailable")
    env["DEVELOPER_DIR"]=str(developer)
    version=run("xcode-version",["/usr/bin/xcodebuild","-version"],env,root,records)
    need(version.strip()=="Xcode 16.4\nBuild version 16F6","unreviewed Xcode build")
    sdkversion=run("sdk-version",["/usr/bin/xcrun","--sdk","macosx","--show-sdk-version"],env,root,records).strip()
    need(sdkversion=="15.5","unreviewed Mac SDK version")
    sdk=Path(run("sdk-path",["/usr/bin/xcrun","--sdk","macosx","--show-sdk-path"],env,root,records).strip()).resolve(strict=True)
    need(sdk.is_relative_to(developer.resolve(strict=True)),"Mac SDK outside exact developer directory")
    tools={}
    for x in ("clang++","ld","nm","otool"):
        p=Path(run("resolve-"+x,["/usr/bin/xcrun","--sdk","macosx","--find",x],env,root,records).strip())
        need(p.is_absolute() and p.resolve(strict=True).is_relative_to(developer.resolve(strict=True)),"Mac tool outside exact developer directory")
        tools[x]=p
    settings=sdk/"SDKSettings.json"
    proof={"xcode":"16.4 (16F6)","sdk_version":sdkversion,"sdk_settings_sha256":file_row(settings)["sha256"],
           "tools":{k:tool_row(v) for k,v in tools.items()}}
    return tools,sdk,proof


def compile_fixture(target, kind, src, headers, out, root, env, records, tools, sdk=None, node_lib=None):
    addon=out/(kind+".node")
    macros=["NODE_GYP_MODULE_NAME=tori_"+kind+"_fixture","BUILDING_NODE_EXTENSION"]
    if kind=="napi":macros.append("NAPI_VERSION=10")
    if target=="windows-x64":
        obj=out/(kind+".obj")
        run("compile-"+kind,[tools["cl"],"/nologo","/c","/TP","/std:c++20","/Zc:__cplusplus","/EHsc","/MD","/O2","/DNDEBUG",
              *("/D"+x for x in macros),"/I"+str(headers),src,"/Fo"+str(obj)],env,root,records)
        run("link-"+kind,[tools["link"],"/NOLOGO","/DLL","/MACHINE:X64","/OUT:"+str(addon),obj,node_lib],env,root,records)
        text=run("inspect-"+kind,[tools["dumpbin"],"/HEADERS","/EXPORTS",addon],env,root,records)
        need(re.search(r"8664 machine \(x64\)",text,re.I) and re.search(r"\bDLL\b",text),"unexpected synthetic PE DLL architecture")
        prefix=""
    else:
        obj=out/(kind+".o")
        common=["-arch","arm64","-mmacosx-version-min=13.5","-isysroot",str(sdk)]
        run("compile-"+kind,[tools["clang++"],*common,"-std=c++20","-stdlib=libc++","-O2","-fPIC","-DNDEBUG",
              *("-D"+x for x in macros),"-I"+str(headers),"-c",src,"-o",obj],env,root,records)
        run("link-"+kind,[tools["clang++"],*common,"-bundle","-undefined","dynamic_lookup","-stdlib=libc++",
              "-o",addon,obj],env,root,records)
        header=run("inspect-header-"+kind,[tools["otool"],"-hv",addon],env,root,records)
        need(re.search(r"\bARM64\b",header) and re.search(r"\bBUNDLE\b",header),"unexpected synthetic Mach-O bundle architecture")
        text=run("inspect-export-"+kind,[tools["nm"],"-gU",addon],env,root,records);prefix="_"
    symbols=("napi_register_module_v1","node_api_module_get_api_version_v1") if kind=="napi" else ("node_register_module_v137",)
    need(all(re.search(r"(?<![A-Za-z0-9_])"+re.escape(prefix+s)+r"(?![A-Za-z0-9_])",text) for s in symbols),
         "synthetic native registration symbols missing")
    return addon,{"sha256":file_row(addon)["sha256"],"size":addon.stat().st_size,"registration_symbols":list(symbols)}


def verify_windows_inputs(link_input, manifest, node, node_lib):
    try:
        return link_input.verify(manifest,node,node_lib)
    except link_input.Blocked as exc:
        # Exact reviewed helper emits only bounded static refusal messages.
        raise Blocked("reviewed Windows Node link input refused: "+str(exc)) from exc


def run_fixture(target, state):
    state["phase"]="verify-host-context"
    commit=trusted_context(target)
    need((platform.system(),platform.machine().lower()) in
         ({("Darwin","arm64")} if target=="macos-arm64" else {("Windows","amd64"),("Windows","x86_64")}),
         "actual native runner machine mismatch")
    # Reject helper provenance drift before allocating scratch or acquiring
    # any inputs on Windows. The Mac branch does not evaluate this helper.
    state["phase"]="review-link-verifier" if target=="windows-x64" else "prepare-runner-temp"
    link_input=load_reviewed_link_verifier() if target=="windows-x64" else None
    state["phase"]="prepare-runner-temp"
    parent=Path(os.environ["RUNNER_TEMP"]).resolve(strict=True)
    records=[]
    with tempfile.TemporaryDirectory(prefix="tori-node-abi-fixture-",dir=parent) as tmp:
        root=Path(tmp); inputs=root/"inputs";inputs.mkdir();out=root/"out";out.mkdir();sources=root/"source";sources.mkdir()
        env=isolated_env(root,target)
        runtime_env=dict(env)  # no compiler PATH/INCLUDE/LIB in Node smoke
        state["phase"]="verify-owned-fixture-sources"
        for name,digest in SOURCE_HASHES.items():
            raw=(FIXTURES/name).read_bytes();need(sha(raw)==digest,"reviewed owned fixture source changed")
            (sources/name).write_bytes(raw)
        state["phase"]="fetch-signed-manifest"
        manifest=download(inputs,"SHASUMS256.txt",MANIFEST)
        state["phase"]="verify-signed-manifest"
        manifest_identity(manifest.read_bytes())
        state["phase"]="fetch-signed-headers"
        headers_archive=download(inputs,"node-v24.24.0-headers.tar.xz",HEADERS)
        state["phase"]="extract-exact-headers"
        headers=root/"headers";headers_proof=extract_headers(headers_archive,headers)
        sdk=None;node_lib=None
        if target=="windows-x64":
            state["phase"]="fetch-signed-node-exe"
            node=download(inputs,"win-x64/node.exe",WINDOWS_EXE)
            state["phase"]="fetch-signed-node-lib"
            node_lib=download(inputs,"win-x64/node.lib",WINDOWS_LIB)
            state["phase"]="verify-windows-node-link-inputs"
            linked_inputs=verify_windows_inputs(link_input,manifest,node,node_lib)
            need(linked_inputs.get("all_short_import_targets_equal_pe_exports") is True and linked_inputs.get("release_ready") is False,
                 "exact Windows Node link input review unavailable")
            linked_inputs["reviewed_verifier_source_sha256"]=LINK_VERIFIER_SHA256
            state["phase"]="observe-windows-toolchain"
            tools,toolchain=windows_tools(env)
        else:
            state["phase"]="fetch-signed-macos-runtime"
            archive=download(inputs,"node-v24.24.0-darwin-arm64.tar.gz",MAC_ARCHIVE)
            state["phase"]="extract-exact-macos-runtime"
            node=extract_mac(archive,inputs)
            linked_inputs={"node_sha256":MAC_NODE[1],"license_sha256":MAC_LICENSE[1],"release_ready":False}
            state["phase"]="observe-macos-toolchain"
            tools,sdk,toolchain=mac_tools(env,root,records)
        addons={};paths=[]
        for kind in ("napi","v8"):
            state["phase"]="compile-link-inspect-"+kind
            path,evidence=compile_fixture(target,kind,sources/(kind+".cc"),headers,out,root,env,records,tools,sdk,node_lib)
            addons[kind]=evidence;paths.append(path)
        # Exact owned synthetic fixture + exact official Node runtime only.
        state["phase"]="verify-before-synthetic-load"
        exact(node,WINDOWS_EXE if target=="windows-x64" else MAC_NODE)
        need(sha((sources/"smoke.cjs").read_bytes())==SOURCE_HASHES["smoke.cjs"],"smoke source changed")
        state["phase"]="load-owned-synthetic-addons"
        smoke=json.loads(run("load-owned-synthetic-addons",[node,sources/"smoke.cjs",target,*paths],runtime_env,root,records))
        need(smoke=={"target":target,"nodeVersion":"v24.24.0","moduleABI":137,"napiVersion":10,
                     "syntheticNapiRoundTrip":42,"syntheticV8RoundTrip":42,"actualAppRuntimeVerified":False,"releaseReady":False},
             "unexpected synthetic runtime ABI proof")
        state["phase"]="verify-after-synthetic-load"
        for kind,path in zip(("napi","v8"),paths):
            need(file_row(path)["sha256"]==addons[kind]["sha256"],"synthetic output changed during load")
        state["phase"]="close-disposable-scratch"
        return {"schema_version":1,"status":"verified-native-owned-fixtures-only","target":target,"source_commit":commit,
                "runner_image_os":os.environ.get("ImageOS","unreported"),"runner_image_version":os.environ.get("ImageVersion","unreported"),
                "node_inputs":linked_inputs,"headers":headers_proof,"fixture_sources":SOURCE_HASHES,
                "observed_toolchain":toolchain,"commands":records,"add_on_outputs":addons,"synthetic_smoke":smoke,
                "synthetic_compile_link_load_verified":True,"full_native_toolchain_closure_verified":False,
                "actual_app_runtime_verified":False,"installer_verified":False,"release_ready":False}


def blocked_diagnostic(target,phase,exc):
    # Only fixed phase labels/types and numeric OS/network diagnostics.
    # Never print arbitrary paths, URLs, response bodies or exception repr.
    result={"status":"blocked","target":target,"release_ready":False,
            "phase":phase,"error_type":type(exc).__name__,
            "reason":str(exc) if isinstance(exc,Blocked) else "unavailable or invalid native fixture input"}
    if isinstance(exc,urllib.error.HTTPError) and type(exc.code) is int:
        result["http_status"]=exc.code
    cause=exc.reason if isinstance(exc,urllib.error.URLError) and isinstance(exc.reason,BaseException) else exc
    if cause is not exc:
        result["cause_type"]=type(cause).__name__
    for key in ("errno","winerror"):
        value=getattr(cause,key,None)
        if type(value) is int:result[key]=value
    return result


def main(argv=None):
    p=argparse.ArgumentParser(description=__doc__)
    p.add_argument("--target",choices=TARGETS,required=True);args=p.parse_args(argv)
    state={"phase":"verify-host-context"}
    try:
        print(json.dumps(run_fixture(args.target,state),sort_keys=True))
        return 0
    except (Blocked,OSError,ValueError,struct.error,subprocess.SubprocessError) as exc:
        print(json.dumps(blocked_diagnostic(args.target,state["phase"],exc),sort_keys=True))
        return 2


if __name__=="__main__":
    sys.exit(main())
