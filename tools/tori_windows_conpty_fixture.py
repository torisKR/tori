"""Private-candidate Windows source-built ConPTY compile/export observation only.

Never start a terminal, invoke native methods, load published wrappers, kill
a process, run vendor scripts, use a prebuilt PTY, or authorize any release.
"""
from __future__ import annotations
import argparse
import contextlib
import hashlib
import json
import os
from pathlib import Path
import platform
import re
import stat
import struct
import sys
import tempfile
import types
import urllib.request

HERE = Path(__file__).resolve().parent
ROOT = HERE.parent
LOCK_SHA = "b807ad943760472c8d367ceb24e13e9b565a2a57bc1f117cfaccbdc21d582c68"
PINS_SHA = "d2ce3529d138f0cee631f08546261069ea3bb0956131fa010e26032fed0d75e9"
ABI_SHA = "3f5b2049958b83031430f22cf0ce44be2a4141b793d9fd99afefadb8a417d4e5"
READER_SHA = "09c5a5b031ebf6e6e091277ef408c0cbd5b495b995e208766d55b2694488affe"
PROBE_SHA = "0baa583aa513333366a3076ac7c646a90b492ba6123b37c871cf0fb7c7db010d"
SOURCE_REPOS = {
    "node-pty": ("microsoft/node-pty", "c1ee2b16225439e1a62851f23e3b19c1c13afedb"),
    "node-addon-api": ("nodejs/node-addon-api", "5e96a5460f2538a06f87e592d6aa349a7f08b04a"),
}
# Immutable official tree blobs; sizes and SHA256 independently bound to the
# previous exact selected-member/Copyright-MIT source receipt in this repository.
SOURCE_BLOBS = {
    "node-pty/LICENSE": "22f780daf969a6af3ad94bad02c57c5790e5c4f6",
    "node-pty/package.json": "5112562840b378ee07d8a81d779c6834af55bb8c",
    "node-pty/binding.gyp": "5f63978b07ab50aaf7523219a2170ec737a6b5db",
    "node-pty/src/win/conpty.cc": "7b286d3d644c26141df516929703aa6e129df4b2",
    "node-pty/src/win/conpty.h": "4cef31c4ada44c593049824df23e5281d2e56574",
    "node-pty/src/win/conpty_console_list.cc": "4c8ab3932954aa4ad0fe24f0907ab5db705c9296",
    "node-pty/src/win/path_util.cc": "764c0330cf3d4b2928c3ef35efa24fa2412d9848",
    "node-pty/src/win/path_util.h": "0be99b6d36374ad4081905fe48e253a5024a8015",
    "node-addon-api/LICENSE.md": "819d91a5bd799be3e9444acc9dd1ebe6ee5de529",
    "node-addon-api/package.json": "d772ddc955609ebf5bfd0206ea5b3bde5e264b75",
    "node-addon-api/napi.h": "9f20cb884ab2a163cc727f814445fc4c2859ab45",
    "node-addon-api/napi-inl.h": "a5ae7af72408c6f19de4b43c6b521e17d45cd52b",
    "node-addon-api/napi-inl.deprecated.h": "3ddbb2efa41ba40993bf7271b8b2361256eb986f",
}
MAX_BINARY = 16 * 1024**2
PE_EXPORTS = ["napi_register_module_v1", "node_api_module_get_api_version_v1"]
CRT_DLLS = {"kernel32.dll", "node.exe", "msvcp140.dll", "msvcp140_1.dll", "msvcp140_2.dll",
            "vcruntime140.dll", "vcruntime140_1.dll", "ucrtbase.dll"}
CRT_API = re.compile(r"api-ms-win-crt-(?:conio|convert|environment|filesystem|heap|locale|math|multibyte|process|runtime|stdio|string|time|utility)-l1-1-0\.dll\Z")

class Refused(ValueError):
    pass

def need(ok, message):
    if not ok:
        raise Refused(message)

def sha(raw):
    return hashlib.sha256(raw).hexdigest()

def snapshot(st):
    return st.st_dev, st.st_ino, st.st_mode, st.st_nlink, st.st_size, st.st_mtime_ns, st.st_ctime_ns

def read_exact(path, digest, limit):
    before = path.lstat()
    need(path.is_absolute() and path.resolve(strict=True) == path and stat.S_ISREG(before.st_mode)
         and before.st_nlink == 1 and 0 < before.st_size <= limit
         and not getattr(before, "st_file_attributes", 0) & 0x400, "unreviewed input")
    with os.fdopen(os.open(path, os.O_RDONLY | getattr(os, "O_NOFOLLOW", 0) |
                           getattr(os, "O_BINARY", 0) | getattr(os, "O_NONBLOCK", 0)), "rb") as stream:
        need(snapshot(before) == snapshot(os.fstat(stream.fileno())), "input changed before read")
        raw = stream.read(limit + 1)
        need(len(raw) == before.st_size and sha(raw) == digest and
             snapshot(before) == snapshot(os.fstat(stream.fileno())) == snapshot(path.lstat()), "input identity or digest differs")
    return raw

def load_reviewed(path, digest, name):
    raw = read_exact(path, digest, 128*1024)
    mod = types.ModuleType(name)
    mod.__file__ = str(path)
    sys.modules[name] = mod
    try:
        exec(compile(raw, str(path), "exec", dont_inherit=True), mod.__dict__)
    finally:
        sys.modules.pop(name, None)
    return mod

def source_url(name):
    need(name in SOURCE_BLOBS, "source path outside exact selected text scope")
    label, relative = name.split("/",1)
    repo, commit = SOURCE_REPOS[label]
    return f"https://raw.githubusercontent.com/{repo}/{commit}/{relative}"

def selected_pins(raw):
    need(sha(raw) == PINS_SHA, "prior reviewed pin receipt differs")
    p = json.loads(raw)
    need(p["lock_sha256"] == LOCK_SHA and p["production_native_candidate_approved"] is False, "reviewed lock scope differs")
    pty = p["pty"]
    need(pty["name"] == "node-pty" and pty["package"] == pty["published_version"] == "1.1.0-beta43"
         and pty["source_commit"] == SOURCE_REPOS["node-pty"][1]
         and pty["source_archive_exact"] is False and pty["source_member_cdn_matches"] == 29
         and pty["publisher_version_rewrite_exact"] is True
         and pty["source_proof_sha256"] == "d2bc54c4f507c72b69429bfd0518cf58d123979b7aa82d77e46d591907942054"
         and pty["node_addon_api"]["version"] == "7.1.1"
         and pty["node_addon_api"]["source_commit"] == SOURCE_REPOS["node-addon-api"][1], "reviewed PTY source identity differs")
    rows = [r for r in pty["selected_files"] if r["path"] in SOURCE_BLOBS]
    need(len(rows) == len(SOURCE_BLOBS) == len({r["path"] for r in rows}), "selected exact pin count differs")
    out = {}
    for row in rows:
        need(set(row) == {"path","size","sha256"} and type(row["size"]) is int and 0 < row["size"] <= 512*1024
             and re.fullmatch(r"[a-f0-9]{64}",row["sha256"]), "invalid selected source pin")
        out[row["path"]] = {**row,"git_blob_sha1":SOURCE_BLOBS[row["path"]]}
    need(set(out) == set(SOURCE_BLOBS) and sum(r["size"] for r in out.values()) <= 512*1024, "source scope changed")
    return out

def verify_member(raw, pin):
    need(len(raw) == pin["size"] and sha(raw) == pin["sha256"] and
         hashlib.sha1(b"blob " + str(len(raw)).encode("ascii") + b"\x00" + raw).hexdigest() == pin["git_blob_sha1"],
         "selected official immutable text differs")
    raw.decode("utf-8",errors="strict")
    need(b"\x00" not in raw, "not exact plain source text")
    return raw

class NoRedirect(urllib.request.HTTPRedirectHandler):
    def redirect_request(self,*args,**kwargs):
        raise Refused("unexpected source redirect")

def acquire(rows):
    source = {}
    opener = urllib.request.build_opener(urllib.request.ProxyHandler({}), NoRedirect)
    for name,pin in sorted(rows.items()):
        url = source_url(name)
        request = urllib.request.Request(url,headers={"User-Agent":"Tori-reviewed-conpty-source-fixture/1"})
        with opener.open(request,timeout=45) as response:
            need(response.geturl()==url,"unexpected official source origin")
            raw=response.read(pin["size"]+1)
        source[name]=verify_member(raw,pin)
    pty = json.loads(source["node-pty/package.json"])
    api = json.loads(source["node-addon-api/package.json"])
    need(pty["version"] == "1.0.0" and pty["license"] == "MIT" and pty["dependencies"]["node-addon-api"] == "^7.1.0"
         and api["version"] == "7.1.1" and api["license"] == "MIT", "source manifest version/license differs")
    return source

def stage_sources(root,source,rows):
    root.mkdir()
    need(set(source)==set(rows)==set(SOURCE_BLOBS),"source stage inventory differs")
    for name,raw in source.items():
        verify_member(raw,rows[name])
        dest=root/name
        dest.parent.mkdir(parents=True,exist_ok=True)
        with dest.open("xb") as stream:stream.write(raw)

def recheck_sources(reader,root,rows):
    leafs={x.relative_to(root).as_posix() for x in root.rglob("*") if x.is_file()}
    need(leafs==set(rows),"source stage has extra/missing files")
    for name,pin in rows.items():
        verify_member(reader.read_file(root/name,pin["size"]),pin)

def compile_plan(tools,headers,source,out,node_lib,kernel32,shlwapi):
    src=source/"node-pty/src/win"
    common=["/TP","/std:c++20","/Zc:__cplusplus","/EHsc","/nologo","/O2","/UNDEBUG","/MD","/guard:cf","/sdl","/ZH:SHA_256",
            "/DNAPI_CPP_EXCEPTIONS","/DNAPI_VERSION=10","/DBUILDING_NODE_EXTENSION","/I"+str(headers),"/I"+str(source/"node-addon-api")]
    def cc(module,file,obj):
        return [tools["cl"],*common,"/DNODE_GYP_MODULE_NAME="+module,"/c",src/file,"/Fo"+str(out/obj)]
    def link(module,objs,libs):
        return [tools["link"],"/NOLOGO","/DLL","/MACHINE:X64","/DYNAMICBASE","/guard:cf","/INCREMENTAL:NO",
                "/OUT:"+str(out/(module+".node")),*[out/o for o in objs],node_lib,kernel32,*libs]
    return [
        ("compile-conpty",cc("conpty","conpty.cc","conpty.obj")),
        ("compile-path-util",cc("conpty","path_util.cc","path_util.obj")),
        ("link-conpty",link("conpty",["conpty.obj","path_util.obj"],[shlwapi])),
        ("compile-console-list",cc("conpty_console_list","conpty_console_list.cc","conpty_console_list.obj")),
        ("link-console-list",link("conpty_console_list",["conpty_console_list.obj"],[])),
    ]

# The strict bounded PE RVA/section and import layout derives from the
# previously hosted-verified sqlite-vec fixture's direct parser. This local
# parser accepts exactly the reviewed Node executable import and two named
# Node-API code exports; no text diagnostic or loader fallback.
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
        need(type(raw) is bytes and 64<=n<=MAX_BINARY and raw[:2]==b"MZ","not bounded DOS/PE bytes")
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


def pe_exports(raw:bytes,kind)->list[str]:
    """Require exactly two distinct named code exports from held AMD64 DLL bytes."""
    PELayout.need(kind in ("conpty","conpty_console_list"),"unexpected component")
    layout=PELayout(raw,True)
    need=layout.need;unpack=layout.unpack;map_rva=layout.map_rva;disjoint=layout.disjoint
    export_rva,export_size=layout.directory(0)
    need(40<=export_size<=1<<20,"invalid export directory range")
    end=export_rva+export_size
    export_off,_=map_rva(export_rva,export_size)
    _,_,_,_,dll_name,base,nfunc,nnames,func_table,name_table,ordinal_table=unpack("<IIHHIIIIIII",export_off)
    need(nfunc==nnames==len(PE_EXPORTS) and 1<=base<=0xffffffff-nfunc+1,
         "unexpected named or ordinal-only export count/base")
    claimed=[]
    def claim(rva,size):
        need(export_rva<=rva and 0<size<=end-rva,"export data outside declared directory")
        disjoint(claimed,rva,rva+size)
        return map_rva(rva,size)[0]
    claim(export_rva,40)
    functions=claim(func_table,nfunc*4);names=claim(name_table,nnames*4);ordinals=claim(ordinal_table,nnames*2)
    def ascii_string(rva):
        need(export_rva<=rva<end,"export string outside directory")
        off=map_rva(rva,1)[0]
        stop=raw.find(b"\0",off,off+min(1024,end-rva))
        need(stop>off,"unterminated or empty export string")
        data=raw[off:stop];need(all(0x21<=b<=0x7e for b in data),"non-ASCII export string")
        claim(rva,len(data)+1)
        return data.decode("ascii")
    need(ascii_string(dll_name).lower()==kind+".node","PE export module basename differs")
    seen=set(); seen_ordinals=set(); entrypoints=set()
    for i in range(nnames):
        name=ascii_string(unpack("<I",names+i*4)[0])
        ordinal=unpack("<H",ordinals+i*2)[0]
        need(name in PE_EXPORTS and name not in seen and ordinal<nfunc and ordinal not in seen_ordinals,
             "unexpected or duplicate export name or ordinal")
        entry=unpack("<I",functions+ordinal*4)[0]
        need(entry and entry not in entrypoints and not export_rva<=entry<end,"missing, aliased or forwarded code export")
        _,flags=map_rva(entry,1);need(flags&0x20000000,"export not in executable raw section")
        seen.add(name);seen_ordinals.add(ordinal);entrypoints.add(entry)
    need(seen==set(PE_EXPORTS) and seen_ordinals==set(range(nfunc)),"required export names or ordinals absent")
    return sorted(seen)


def pe_dependencies(raw:bytes,kind)->list[str]:
    """Observe every ordinary import DLL and its bounded 64-bit thunks.

    Refuse unobserved delay/bound imports, malformed descriptor/lookup/IAT
    tables, paths, aliases and reserved ordinal bits. This is static import
    evidence, not a Windows loader or complete transitive DLL audit.
    """
    PELayout.need(kind in ("conpty","conpty_console_list"),"unexpected component")
    layout=PELayout(raw,True);need=layout.need;unpack=layout.unpack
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
        folded=library.lower()
        # The reviewed official Node import library targets node.exe. No
        # other executable, vendor DLL, path, or alternate loader is allowed.
        need(re.fullmatch(r"[A-Za-z0-9_.-]{1,100}\.dll",library,re.IGNORECASE) is not None or folded=="node.exe",
             "invalid simple import library basename")
        need(folded not in seen,"duplicate import library descriptor")
        if not (folded in CRT_DLLS or CRT_API.fullmatch(folded) or (kind=="conpty" and folded=="shlwapi.dll")):
            # Only a bounded simple library basename taken from the reviewed
            # source-built image, never its path, raw bytes or tool output.
            raise Refused("unexpected direct import library: "+folded)
        seen.add(folded);dependencies.append(folded)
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
    need({"kernel32.dll","node.exe"}<=seen and (kind!="conpty" or "shlwapi.dll" in seen),
         "required direct system and Node imports absent")
    return sorted(dependencies)


def expected_export_observation():
    return {"target":"windows-x64","nodeVersion":"v24.24.0","moduleABI":137,"napiVersion":10,
            "conpty":["clear","connect","kill","resize","startProcess"],"conpty_console_list":["getConsoleProcessList"],
            "calledNativeMethods":False,"applicationRuntimeVerified":False,"releaseReady":False}

def run_fixture(state):
    state["phase"]="verify-reviewed-abi-reader-and-owned-context"
    driver=load_reviewed(HERE/"tori_native_node_abi_fixture.py",ABI_SHA,"_tori_conpty_abi")
    reader=load_reviewed(ROOT/"scripts/tori_hosted_windows_file.py",READER_SHA,"_tori_conpty_reader")
    commit=driver.trusted_context("windows-x64")
    need(platform.system()=="Windows" and platform.machine().lower() in ("amd64","x86_64"),"actual target required")
    state["phase"]="verify-current-lock-source-pins-and-export-only-probe"
    read_exact(ROOT/"pnpm-lock.yaml",LOCK_SHA,2*1024**2)
    rows=selected_pins(read_exact(HERE/"tori_native_addon_source_pins.json",PINS_SHA,128*1024))
    probe_bytes=read_exact(HERE/"native-conpty-fixture/exports.cjs",PROBE_SHA,32768)
    link_verifier=driver.load_reviewed_link_verifier()
    parent=Path(os.environ["RUNNER_TEMP"]).resolve(strict=True)
    commands=[]
    with tempfile.TemporaryDirectory(prefix="tori-source-conpty-",dir=parent) as tmp:
        root=Path(tmp);inputs=root/"inputs";inputs.mkdir();out=root/"out";out.mkdir();source=root/"source"
        env=driver.isolated_env(root,"windows-x64")
        runtime_env=dict(env)
        probe=root/"exports.cjs"
        with probe.open("xb") as stream:stream.write(probe_bytes)
        state["phase"]="acquire-only-13-pinned-official-text-members"
        staged=acquire(rows)
        stage_sources(source,staged,rows)
        recheck_sources(reader,source,rows)
        state["phase"]="verify-official-node-headers-exe-import-library"
        manifest=driver.download(inputs,"SHASUMS256.txt",driver.MANIFEST)
        driver.manifest_identity(manifest.read_bytes())
        headers=root/"headers"
        header_proof=driver.extract_headers(driver.download(inputs,"node-v24.24.0-headers.tar.xz",driver.HEADERS),headers)
        node=driver.download(inputs,"win-x64/node.exe",driver.WINDOWS_EXE)
        node_lib=driver.download(inputs,"win-x64/node.lib",driver.WINDOWS_LIB)
        linked=driver.verify_windows_inputs(link_verifier,manifest,node,node_lib)
        need(linked.get("all_short_import_targets_equal_pe_exports") is True and linked.get("release_ready") is False,"exact Windows Node link input proof unavailable")
        state["phase"]="observe-native-toolchain-and-explicit-sdk-link-inputs"
        tools,toolchain=driver.windows_tools(env)
        sdk=Path("C:/Program Files (x86)/Windows Kits/10/Lib/10.0.26100.0/um/x64")
        kernel32=sdk/"kernel32.lib";shlwapi=sdk/"shlwapi.lib"
        libs={x.name:driver.file_row(x) for x in (kernel32,shlwapi)}
        need(libs["kernel32.lib"]=={k:toolchain["selected_crt_sdk_libs"]["kernel32.lib"][k] for k in ("sha256","size")},"SDK kernel32 observation differs")
        state["phase"]="compile-selected-source-only"
        for label,argv in compile_plan(tools,headers,source,out,node_lib,kernel32,shlwapi):
            state["phase"]=label
            driver.run(label,argv,env,root,commands,timeout=600)
        addons={}
        for kind in ("conpty","conpty_console_list"):
            state["phase"]="inspect-"+kind+"-held-pe-bytes"
            addon=out/(kind+".node")
            size=addon.lstat().st_size
            need(type(size) is int and 0<size<=MAX_BINARY,"native PE image exceeds component bound")
            raw=reader.read_file(addon,size)
            need(len(raw)==size,"held addon byte size differs")
            observed={"size":size,"sha256":sha(raw)}
            state["phase"]="inspect-"+kind+"-pe32plus-exports"
            exports=pe_exports(raw,kind)
            state["phase"]="inspect-"+kind+"-pe32plus-imports"
            imports=pe_dependencies(raw,kind)
            addons[kind]={**observed,"pe_required_exports":exports,"observed_direct_dependencies":imports,
                          "pe_observation":"held-pe32plus-code-exports-and-import-descriptors"}
        recheck_sources(reader,source,rows)
        need(libs=={x.name:driver.file_row(x) for x in (kernel32,shlwapi)},"SDK input changed")
        state["phase"]="load-exact-addons-to-observe-exports-only"
        files=[(node,*driver.WINDOWS_EXE),(probe,len(probe_bytes),PROBE_SHA),
               *[(out/(k+".node"),v["size"],v["sha256"]) for k,v in addons.items()]]
        # Retain simultaneous no-write/no-delete-sharing handles across the
        # controlled runtime. The exact prior helper rejects reparse/links.
        api=reader.WindowsFileAPI()
        with contextlib.ExitStack() as stack:
            observations=[]
            for path,size,digest in files:
                h=stack.enter_context(api.open_read(path));ident=api.identity(h);reader.check_identity(ident,size)
                need(sha(api.read(h,size+1))==digest,"held exact executable/addon/probe input differs")
                other=stack.enter_context(api.open_read(path));need(api.identity(other)==ident,"named input identity differs")
                observations.append((h,other,ident))
            actual=json.loads(driver.run("observe-exact-addon-exports-only",
                [node,probe,out/"conpty.node",out/"conpty_console_list.node"],runtime_env,root,commands,timeout=120))
            need(all(api.identity(a)==api.identity(b)==identity for a,b,identity in observations),"held native input changed during export observation")
        need(actual==expected_export_observation(),"unexpected native export observation")
        for kind,v in addons.items():
            need(sha(reader.read_file(out/(kind+".node"),v["size"]))==v["sha256"],"native output changed")
        recheck_sources(reader,source,rows)
        return {"schema_version":1,"status":"verified-windows-conpty-source-compile-exports-only","source_commit":commit,
            "target":"windows-x64","lock_sha256":LOCK_SHA,"selected_sources":rows,"node_inputs":linked,
            "header_inventory":header_proof,"observed_toolchain":toolchain,"observed_sdk_link_inputs":libs,
            "commands":commands,"addons":addons,"export_observation":actual,"assertions_enabled":True,
            "source_archive_exact":False,"native_methods_called":False,"legacy_or_vendor_payload_acquired":False,
            "wrapper_runtime_verified":False,"terminal_spawn_resize_exit_verified":False,
            "owned_process_cleanup_verified":False,"full_native_dependency_closure_verified":False,
            "production_toolchain_verified":False,"actual_app_runtime_verified":False,"installer_verified":False,"release_ready":False}

def main(argv=None):
    p=argparse.ArgumentParser(description=__doc__)
    p.add_argument("--target",required=True,choices=("windows-x64",))
    p.parse_args(argv)
    state={"phase":"verify-reviewed-abi-reader-and-owned-context"}
    try:
        print(json.dumps(run_fixture(state),sort_keys=True))
        return 0
    except Exception as exc:
        blocked={"status":"blocked","phase":state["phase"],"error_type":type(exc).__name__,"release_ready":False}
        # Only this module's controlled validation reasons are emitted;
        # external helper/tool/network errors may contain paths or data.
        if type(exc) is Refused and len(str(exc))<=180 and re.fullmatch(r"[A-Za-z0-9 :._-]+",str(exc)):
            blocked["reason"]=str(exc)
        print(json.dumps(blocked,sort_keys=True))
        return 2

if __name__=="__main__":
    sys.exit(main())
