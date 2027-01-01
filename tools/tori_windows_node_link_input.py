"""Static, exact Node v24.24.0 Windows linker-input verification.

No native binary loading, compilation, installation, download or signing.
The pinned manifest was independently verified against the official Node
release key; this command rebinds its exact bytes and any supplied files.
"""
import argparse
from contextlib import contextmanager
import hashlib
import json
import mmap
import os
from pathlib import Path
import re
import stat
import struct
import sys
import types

NODE_VERSION = "24.24.0"
NODE_MODULE_ABI = 137
MANIFEST_SHA256 = "b32739fdcdf461db1b6a446350f9fbc8fe147e65bc38976015c6553181de21cb"
RELEASE_PRIMARY_KEY = "5BE8A3F6C8A5C01D106C0AD820B1A390B168D356"
SIGNED_MEMBERS = {
    "win-x64/node.exe": "48d1892809ac34d21aed7b21b3fbf6d6a4273b34a6637215e02f2d8fcefcb38e",
    "win-x64/node.lib": "a0a84aa03917b578d286010b7521837e9ff1136ffb2e4a406c14316c33fd06f7",
    "node-v24.24.0-headers.tar.xz": "d1457d79ca67a0ecdeaf4b3b08bbdc4a077762a0bfc1aec92162bc131ac2804d",
}
REQUIRED_EXPORTS = {"node_module_register", "napi_get_version", "napi_create_function", "napi_get_cb_info", "napi_set_named_property"}
AMD64=0x8664
REVIEWED_NODE_EXE_SIZE=91081032
REVIEWED_EXPORT_COUNT=9656
REVIEWED_EXPORT_INVENTORY_SHA256="ee318d0b7a9b795a3357dcce5442116eb3cd807a4e6f7d098cf2914b178f28bc"
REVIEWED_NODE_LIB_SIZE=2988566
REVIEWED_COFF_MEMBER_COUNT=9661
HOSTED_WINDOWS_READER_PATH=Path(__file__).resolve().parent.parent/"scripts"/"tori_hosted_windows_file.py"
HOSTED_WINDOWS_READER_SIZE=9727
HOSTED_WINDOWS_READER_SHA256="09c5a5b031ebf6e6e091277ef408c0cbd5b495b995e208766d55b2694488affe"
HOSTED_WINDOWS_READER_MODULE="_tori_reviewed_link_windows_file_v1"


class Blocked(ValueError):
    pass


def need(ok, reason):
    if not ok:
        raise Blocked(reason)


def snapshot(s):
    return (s.st_dev,s.st_ino,s.st_mode,s.st_nlink,s.st_size,s.st_mtime_ns,s.st_ctime_ns)


def load_reviewed_hosted_windows_reader():
    # Bootstrap only this exact small non-executable .py source. Bind the
    # actual immutable bytes before evaluation and never use a named import,
    # sys.path or cached bytecode. Actual Windows binary reads below use its
    # no-write/delete-share Win32 handle and FileIdInfo 128-bit identity.
    path=HOSTED_WINDOWS_READER_PATH
    before=path.lstat()
    need(path.is_absolute() and path.resolve(strict=True)==path and stat.S_ISREG(before.st_mode) and
         before.st_nlink==1 and before.st_size==HOSTED_WINDOWS_READER_SIZE and
         not getattr(before,"st_file_attributes",0)&getattr(stat,"FILE_ATTRIBUTE_REPARSE_POINT",0x400),
         "unreviewed or linked shared Windows reader source")
    flags=os.O_RDONLY|getattr(os,"O_NOFOLLOW",0)|getattr(os,"O_BINARY",0)|getattr(os,"O_NONBLOCK",0)
    with os.fdopen(os.open(path,flags),"rb") as stream:
        need(snapshot(before)==snapshot(os.fstat(stream.fileno())),"shared Windows reader source changed before open")
        raw=stream.read(HOSTED_WINDOWS_READER_SIZE+1)
        need(len(raw)==HOSTED_WINDOWS_READER_SIZE and
             snapshot(before)==snapshot(os.fstat(stream.fileno()))==snapshot(path.lstat()) and
             hashlib.sha256(raw).hexdigest()==HOSTED_WINDOWS_READER_SHA256 and b"\0" not in raw,
             "shared Windows reader source changed before evaluation")
    raw.decode("utf-8",errors="strict")
    name=HOSTED_WINDOWS_READER_MODULE
    need(name not in sys.modules,"unexpected preloaded shared Windows reader")
    module=types.ModuleType(name);module.__file__=str(path)
    sys.modules[name]=module
    try:
        exec(compile(raw,str(path),"exec",dont_inherit=True),module.__dict__)
    finally:
        sys.modules.pop(name,None)
    need(callable(getattr(module,"read_file",None)) and callable(getattr(module,"read_node_link_member",None)),
         "reviewed shared Windows reader entrypoint absent")
    return module


@contextmanager
def exact_file(path, expected, maximum):
    before=path.lstat()
    need(path.is_absolute() and path.resolve(strict=True)==path and stat.S_ISREG(before.st_mode) and before.st_nlink==1 and
         not getattr(before,"st_file_attributes",0)&getattr(stat,"FILE_ATTRIBUTE_REPARSE_POINT",0x400) and 0<before.st_size<=maximum,
         "unreviewed, linked or oversized link input")
    if sys.platform=="win32":
        # No comparison of Windows CRT path-vs-descriptor mode bits (which
        # CPython 3.11.9 synthesizes from .exe suffixes), nor reliance on
        # a truncated ReFS inode. The exact shared reader checks both held
        # native file identities, including full FileIdInfo, and refuses
        # write/delete sharing while reading. Parse the same immutable
        # bytes verified here; no second file/mmap read or fallback.
        reader=load_reviewed_hosted_windows_reader()
        signed_sizes={SIGNED_MEMBERS["win-x64/node.exe"]:REVIEWED_NODE_EXE_SIZE,
                      SIGNED_MEMBERS["win-x64/node.lib"]:REVIEWED_NODE_LIB_SIZE}
        want_size=signed_sizes.get(expected)
        try:
            if want_size is not None:
                need(before.st_size==want_size,"signed Node link member size differs")
                raw=reader.read_node_link_member(path,want_size,expected)
            else:
                raw=reader.read_file(path,before.st_size)
        except reader.Refused as exc:
            raise Blocked("shared Windows linker input rejected: "+str(exc)) from exc
        need(type(raw) is bytes and len(raw)==before.st_size and hashlib.sha256(raw).hexdigest()==expected,
             "shared Windows linker input digest or size differs")
        yield raw
        return
    flags=os.O_RDONLY|getattr(os,"O_NOFOLLOW",0)|getattr(os,"O_BINARY",0)|getattr(os,"O_NONBLOCK",0)
    with os.fdopen(os.open(path,flags),"rb") as f:
        need(snapshot(before)==snapshot(os.fstat(f.fileno())), "link input changed before open")
        h=hashlib.sha256()
        remaining=before.st_size
        while remaining:
            b=f.read(min(remaining,1024*1024))
            need(b,"link input truncated")
            h.update(b);remaining-=len(b)
        need(not f.read(1) and h.hexdigest()==expected and snapshot(before)==snapshot(os.fstat(f.fileno())),
             "signed member digest or file identity differs")
        with mmap.mmap(f.fileno(),0,access=mmap.ACCESS_READ) as data:
            yield data
        need(snapshot(before)==snapshot(os.fstat(f.fileno()))==snapshot(path.lstat()),"link input changed during static inspection")


def check_manifest(raw):
    need(hashlib.sha256(raw).hexdigest()==MANIFEST_SHA256, "unreviewed signed Node manifest")
    rows={}
    for line in raw.decode("ascii",errors="strict").splitlines():
        m=re.fullmatch(r"([0-9a-f]{64})  ([A-Za-z0-9_./+-]+)",line)
        need(m and m[2] not in rows,"invalid or duplicate signed manifest member")
        rows[m[2]]=m[1]
    need(all(rows.get(k)==v for k,v in SIGNED_MEMBERS.items()),"signed Windows link member checksum differs")


def pe_export_names(data):
    """Bounded PE32+ AMD64 EXE export table parser; no Windows loader."""
    n=len(data)
    def at(off,size):
        need(type(off) is int and 0<=off<=n and 0<=size<=n-off,"PE range out of bounds")
        return off
    def unpack(fmt,off):
        return struct.unpack_from(fmt,data,at(off,struct.calcsize(fmt)))
    need(n>=64 and data[:2]==b"MZ","not DOS/PE executable")
    (pe,)=unpack("<I",60)
    need(data[at(pe,24):pe+4]==b"PE\x00\x00","invalid PE signature")
    machine,nsections,_,_,_,optsize,characteristics=unpack("<HHIIIHH",pe+4)
    need(machine==AMD64 and 1<=nsections<=96 and characteristics&2 and not characteristics&0x2000,
         "not Windows x64 executable")
    opt=pe+24
    need(120<=optsize<=4096 and unpack("<H",opt)[0]==0x20b,"not PE32+ executable")
    at(opt,optsize+nsections*40)
    dirs=unpack("<I",opt+108)[0]
    need(dirs>=1,"PE export directory absent")
    export_rva,export_size=unpack("<II",opt+112)
    need(40<=export_size<=32*1024**2 and export_rva>0,"PE export directory invalid")
    section_table=opt+optsize
    sections=[]
    for i in range(nsections):
        off=section_table+i*40
        virtual_size,virtual_addr,raw_size,raw_off=unpack("<IIII",off+8)
        if raw_size:
            at(raw_off,raw_size)
            sections.append((virtual_addr,raw_size,raw_off))
    def rva_to_offset(rva,size):
        hits=[raw_off+(rva-va) for va,rs,raw_off in sections if va<=rva and 0<=size<=rs-(rva-va)]
        need(len(hits)==1,"PE RVA missing or ambiguous")
        return at(hits[0],size)
    def cstring(rva):
        off=rva_to_offset(rva,1)
        end=data.find(b"\x00",off,min(n,off+4096))
        need(end>off and rva_to_offset(rva,end-off+1)==off,"PE export name out of bounds")
        raw=bytes(data[off:end])
        need(all(0x21<=c<=0x7e for c in raw),"PE export name not printable ASCII")
        return raw.decode("ascii")
    ex=rva_to_offset(export_rva,40)
    _,_,_,_,dll_rva,ordinal_base,nfuncs,nnames,func_rva,name_rva,ord_rva=unpack("<IIHHIIIIIII",ex)
    need(0<nnames<=nfuncs<=100000 and 0<ordinal_base<2**32,"PE export counts invalid")
    image_name=cstring(dll_rva)
    need(image_name.casefold()=="node.exe","unexpected Node PE export image identity")
    fn=rva_to_offset(func_rva,nfuncs*4)
    nm=rva_to_offset(name_rva,nnames*4)
    od=rva_to_offset(ord_rva,nnames*2)
    names=set()
    ordinals=set()
    for i in range(nnames):
        (rva,)=unpack("<I",nm+i*4)
        (ordinal,)=unpack("<H",od+i*2)
        need(ordinal<nfuncs,"PE export ordinal invalid")
        (func,)=unpack("<I",fn+ordinal*4)
        need(func>0,"PE named export is empty")
        name=cstring(rva)
        need(name not in names,"duplicate PE export name")
        names.add(name);ordinals.add(ordinal_base+ordinal)
    need(REQUIRED_EXPORTS<=names,"required Node API exports absent")
    return sorted(names), sorted(ordinals)


def inspect_import_archive(data, names, ordinals):
    """Bounded conservative check of short COFF import objects only.

    Exact signed bytes remain mandatory; this does not validate MSVC link,
    static object behavior, V8 ABI compatibility or OS import resolution.
    """
    n=len(data)
    need(data[:8]==b"!<arch>\n","not COFF archive")
    offset=8;count=0;imports=[]
    name_set=set(names);ordinal_set=set(ordinals)
    while offset<n:
        need(count<100000 and n-offset>=60 and data[offset+58:offset+60]==b"`\n","invalid COFF archive member header")
        header=bytes(data[offset:offset+60])
        field=header[48:58].decode("ascii").strip()
        need(field.isascii() and field.isdecimal(),"invalid COFF archive member size")
        size=int(field); start=offset+60
        need(0<=size<=n-start,"COFF archive member out of bounds")
        end=start+size
        member=header[:16].decode("ascii").strip()
        count+=1
        # Linker indices/name tables have no native import object.
        if member not in ("/","//","/SYM64/") and size>=4:
            sig1,sig2=struct.unpack_from("<HH",data,start)
            if sig1==0 and sig2==0xffff:
                need(size>=20,"truncated COFF short import header")
                _,_,version,machine,_,payload,hint,typeinfo=struct.unpack_from("<HHHHIIHH",data,start)
                need(version==0 and machine==AMD64 and payload<=size-20 and payload>0 and (typeinfo>>5)==0,
                     "unexpected COFF short import version/machine/size/type")
                strings=bytes(data[start+20:start+20+payload]).split(b"\x00")
                need(len(strings)>=3 and strings[-1]==b"" and strings[0] and strings[1],"invalid short import strings")
                sym,dll=strings[0].decode("ascii"),strings[1].decode("ascii")
                need(dll.casefold()=="node.exe","import library references a different image")
                name_type=(typeinfo>>2)&7
                if name_type==0:
                    need(hint in ordinal_set,"short import ordinal not in paired Node exports")
                    target=f"ordinal:{hint}"
                elif name_type==1:
                    target=sym
                    need(target in name_set,"short import symbol absent from paired Node exports")
                elif name_type==4:
                    need(len(strings)==4 and strings[2],"missing import export-as name")
                    target=strings[2].decode("ascii")
                    need(target in name_set,"import export-as symbol absent from paired Node exports")
                else:
                    raise Blocked("unreviewed decorated short-import name policy")
                imports.append(target)
            else:
                need(sig1==AMD64,"unreviewed non-AMD64 COFF object")
        if size&1:
            need(end<n and data[end:end+1]==b"\n","invalid COFF archive padding")
            end+=1
        offset=end
    need(offset==n and count>0 and imports and len(imports)==len(set(imports)),"missing or duplicate exact AMD64 short import members")
    return count,sorted(set(imports))


def inventory_hash(names):
    return hashlib.sha256("\n".join(names).encode()).hexdigest()


def verify(manifest,node_exe,node_lib=None):
    with exact_file(manifest,MANIFEST_SHA256,1024*1024) as data: check_manifest(data[:])
    with exact_file(node_exe,SIGNED_MEMBERS["win-x64/node.exe"],256*1024**2) as data:
        names,ordinals=pe_export_names(data)
        exe_size=len(data)
    export_hash=inventory_hash(names)
    need(exe_size==REVIEWED_NODE_EXE_SIZE and len(names)==REVIEWED_EXPORT_COUNT and
         export_hash==REVIEWED_EXPORT_INVENTORY_SHA256,"reviewed Node PE export inventory changed")
    result={"status":"verified-official-windows-node-runtime-link-source",
            "node_version":NODE_VERSION,"node_module_abi_from_pinned_headers":NODE_MODULE_ABI,
            "manifest_sha256":MANIFEST_SHA256,"previously_verified_release_primary_key":RELEASE_PRIMARY_KEY,
            "node_exe_sha256":SIGNED_MEMBERS["win-x64/node.exe"],"node_exe_size":exe_size,
            "pe_machine":"AMD64","pe_export_count":len(names),
            "pe_export_names_sha256":export_hash,
            "required_export_names":sorted(REQUIRED_EXPORTS),"expected_node_lib_sha256":SIGNED_MEMBERS["win-x64/node.lib"],
            "node_lib_bytes_verified":False,"native_link_verified":False,"runtime_verified":False,"release_ready":False}
    if node_lib is not None:
        with exact_file(node_lib,SIGNED_MEMBERS["win-x64/node.lib"],64*1024**2) as data:
            count,imports=inspect_import_archive(data,names,ordinals)
            need(len(data)==REVIEWED_NODE_LIB_SIZE and count==REVIEWED_COFF_MEMBER_COUNT and
                 imports==names and inventory_hash(imports)==REVIEWED_EXPORT_INVENTORY_SHA256,
                 "signed import library targets differ from exact paired Node exports")
            result.update(status="verified-official-windows-node-import-input",
                          node_lib_sha256=SIGNED_MEMBERS["win-x64/node.lib"],node_lib_size=len(data),
                          node_lib_bytes_verified=True,coff_member_count=count,short_import_target_count=len(imports),
                          short_import_targets_sha256=inventory_hash(imports),all_short_import_targets_equal_pe_exports=True)
    return result


def main(argv=None):
    parser=argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--manifest",type=Path,required=True)
    parser.add_argument("--node-exe",type=Path,required=True)
    parser.add_argument("--node-lib",type=Path)
    args=parser.parse_args(argv)
    try:
        print(json.dumps(verify(args.manifest,args.node_exe,args.node_lib),sort_keys=True))
        return 0
    except (Blocked,OSError,ValueError,struct.error) as exc:
        print(json.dumps({"status":"blocked","release_ready":False,"reason":str(exc) if isinstance(exc,Blocked) else "invalid or unavailable link input"}))
        return 2


if __name__=="__main__":
    sys.exit(main())
