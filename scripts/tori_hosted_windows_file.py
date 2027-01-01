"""Strict read-only Windows file observation for disposable hosted fixtures.

This is not an installer, production filesystem admission, or authorization.
Callers bind this exact reviewed source text before evaluation and independently
bind the returned bytes to their own content digest/format. No CRT file mode
comparison: Windows stat(path) may infer executable bits from the filename.
"""
from __future__ import annotations

from contextlib import contextmanager
import hashlib
from pathlib import Path
import stat
import sys
from typing import NamedTuple


class Refused(ValueError):
    pass


class FileIdentity(NamedTuple):
    attributes: int
    volume_serial: int
    file_index: int
    links: int
    size: int
    creation_time: int
    write_time: int


DEFAULT_MAX_BYTES=64<<20
NODE_LINK_MAX_BYTES=128<<20
# Exact previously reviewed Node 24.24.0 signed manifest members. This only
# admits a bounded local read of these known name/size/digest tuples; it does
# not fetch, install, execute or itself verify the Node release signature.
NODE_LINK_PINS={
    "node.exe":(91081032,"48d1892809ac34d21aed7b21b3fbf6d6a4273b34a6637215e02f2d8fcefcb38e"),
    "node.lib":(2988566,"a0a84aa03917b578d286010b7521837e9ff1136ffb2e4a406c14316c33fd06f7"),
}


def checked_path(path:Path,size:int,maximum:int)->None:
    # These are fixed runner-owned checkout/fresh temp leaves, not arbitrary
    # local filesystem inputs. Reject linked ancestors, device/UNC paths and
    # alternate names before/after the actual handle observations.
    if (not path.is_absolute() or str(path.drive).startswith("\\\\")
            or ".." in path.parts or path.resolve(strict=True)!=path
            or maximum not in (DEFAULT_MAX_BYTES,NODE_LINK_MAX_BYTES)
            or type(size) is not int or not 0<=size<=maximum):
        raise Refused("noncanonical fixture file path")
    unsafe=0x10|0x40|0x400  # directory, device, reparse point
    s=path.lstat()
    if (not stat.S_ISREG(s.st_mode) or s.st_nlink!=1 or s.st_size!=size
            or getattr(s,"st_file_attributes",0)&unsafe or path.is_symlink()):
        raise Refused("unexpected linked/nonregular fixture file")
    for parent in path.parents:
        s=parent.lstat()
        if (not stat.S_ISDIR(s.st_mode) or parent.is_symlink()
                or getattr(s,"st_file_attributes",0)&0x400):
            raise Refused("linked fixture file ancestor")


def check_identity(identity: FileIdentity, size: int) -> None:
    if (not isinstance(identity,FileIdentity) or identity.attributes&(0x10|0x40|0x400)
            or identity.links!=1 or identity.size!=size
            or not 0<identity.volume_serial<=0xffffffffffffffff
            or not 0<identity.file_index<=0xffffffffffffffffffffffffffffffff
            or not 0<=identity.creation_time<=0xffffffffffffffff
            or not 0<=identity.write_time<=0xffffffffffffffff):
        raise Refused("native handle is not one identified regular disk file")


class WindowsFileAPI:
    """One fixed Win32 read-only API; no ambient DLL or process execution."""
    def __init__(self):
        if sys.platform!="win32":
            raise Refused("native file handle reader requires Windows")
        import ctypes as c
        from ctypes import wintypes as w
        self.c=c; self.w=w
        # System32 search only, and exact Win32 structure layout. The Python
        # CRT descriptor is deliberately not used for identity or byte reads.
        k=c.WinDLL("kernel32.dll",use_last_error=True,winmode=0x800)
        class BY_HANDLE_FILE_INFORMATION(c.Structure):
            _fields_=[("attributes",w.DWORD),("creation",w.FILETIME),
                      ("access",w.FILETIME),("write",w.FILETIME),
                      ("volume",w.DWORD),("size_high",w.DWORD),("size_low",w.DWORD),
                      ("links",w.DWORD),("index_high",w.DWORD),("index_low",w.DWORD)]
        # BY_HANDLE_FILE_INFORMATION's legacy 64-bit file index is not
        # unique on ReFS. FileIdInfo is required on every observed handle;
        # retain legacy information only for attributes, links, size/times.
        class FILE_ID_INFO(c.Structure):
            _fields_=[("volume",c.c_uint64),("identifier",c.c_ubyte*16)]
        if c.sizeof(BY_HANDLE_FILE_INFORMATION)!=52 or c.sizeof(FILE_ID_INFO)!=24:
            raise Refused("unexpected Win32 file information layout")
        self.record=BY_HANDLE_FILE_INFORMATION
        self.file_id_record=FILE_ID_INFO
        self.open_w=k.CreateFileW
        self.open_w.argtypes=[w.LPCWSTR,w.DWORD,w.DWORD,w.LPVOID,w.DWORD,w.DWORD,w.HANDLE]
        self.open_w.restype=w.HANDLE
        self.info=k.GetFileInformationByHandle
        self.info.argtypes=[w.HANDLE,c.POINTER(self.record)];self.info.restype=w.BOOL
        self.file_id=k.GetFileInformationByHandleEx
        self.file_id.argtypes=[w.HANDLE,c.c_int,w.LPVOID,w.DWORD];self.file_id.restype=w.BOOL
        self.type=k.GetFileType
        self.type.argtypes=[w.HANDLE];self.type.restype=w.DWORD
        self.read_w=k.ReadFile
        self.read_w.argtypes=[w.HANDLE,w.LPVOID,w.DWORD,c.POINTER(w.DWORD),w.LPVOID]
        self.read_w.restype=w.BOOL
        self.close=k.CloseHandle
        self.close.argtypes=[w.HANDLE];self.close.restype=w.BOOL

    def error(self, phase):
        return Refused(f"Win32 fixture file {phase} failed ({self.c.get_last_error()})")

    @contextmanager
    def open_read(self,path):
        # GENERIC_READ, FILE_SHARE_READ only, OPEN_EXISTING,
        # FILE_FLAG_OPEN_REPARSE_POINT | FILE_FLAG_SEQUENTIAL_SCAN.
        # No write/delete share while the primary handle is actually open.
        h=self.open_w(str(path),0x80000000,1,None,3,0x00200000|0x08000000,None)
        if h is None or h==self.c.c_void_p(-1).value:
            raise self.error("open")
        try:
            if self.type(h)!=1:  # FILE_TYPE_DISK, not pipe/device/console.
                raise Refused("native fixture handle is not disk type")
            yield h
        finally:
            if not self.close(h):
                raise self.error("close")

    def identity(self,handle):
        r=self.record()
        if not self.info(handle,self.c.byref(r)):
            raise self.error("information")
        i=self.file_id_record()
        # FileIdInfo (18) returns the complete 128-bit FILE_ID_128 and
        # 64-bit volume serial. Failure has no weaker identity fallback.
        if not self.file_id(handle,18,self.c.byref(i),self.c.sizeof(i)):
            raise self.error("full file identity")
        pair=lambda high,low: (int(high)<<32)|int(low)
        return FileIdentity(int(r.attributes),int(i.volume),int.from_bytes(bytes(i.identifier),"little"),
                            int(r.links),pair(r.size_high,r.size_low),
                            pair(r.creation.dwHighDateTime,r.creation.dwLowDateTime),
                            pair(r.write.dwHighDateTime,r.write.dwLowDateTime))

    def read(self,handle,count):
        out=bytearray()
        while len(out)<count:
            amount=min(count-len(out),1<<20)
            chunk=self.c.create_string_buffer(amount);n=self.w.DWORD()
            if not self.read_w(handle,chunk,amount,self.c.byref(n),None):
                raise self.error("read")
            if n.value>amount:
                raise Refused("native fixture read exceeded bound")
            if n.value==0:
                break
            out.extend(chunk.raw[:n.value])
        return bytes(out)


def read_file(path: Path, size: int, *, api=None) -> bytes:
    """Exact bounded bytes from same no-follow handle and matching path.

    ``api`` exists for inert synthetic tests only. Production callers use the
    fixed Win32 API. Two simultaneous read-only handles must identify the
    same full 64-bit volume / 128-bit file ID, attributes, nlinks, size and
    stable timestamps.
    No read is authorized on the strength of a filename or content hash alone.
    """
    return _read_file(path,size,DEFAULT_MAX_BYTES,api)


def read_node_link_member(path:Path,size:int,digest:str)->bytes:
    """Only exact separately reviewed signed Node Windows link inputs.

    The default 64MiB fixture limit is unchanged. This separate method never
    accepts a caller-supplied arbitrary bound; only either exact pinned tuple
    can use the 128MiB cap. ReadFile is chunk-bounded, and the parser receives
    the same immutable bytes whose SHA256 matched, not a second path read.
    Caller must independently verify the signed Node release manifest.
    """
    if NODE_LINK_PINS.get(path.name)!=(size,digest):
        raise Refused("not an exact reviewed Node Windows link member")
    raw=_read_file(path,size,NODE_LINK_MAX_BYTES,None)
    if len(raw)!=size or hashlib.sha256(raw).hexdigest()!=digest:
        raise Refused("reviewed Node link member SHA mismatch")
    return raw


def _read_file(path:Path,size:int,maximum:int,api)->bytes:
    checked_path(path,size,maximum)
    if api is None:
        api=WindowsFileAPI()
    with api.open_read(path) as handle:
        before=api.identity(handle)
        check_identity(before,size)
        raw=api.read(handle,size+1)
        if len(raw)!=size or api.identity(handle)!=before:
            raise Refused("native fixture file changed during read")
        # Keep primary handle open with no write/delete sharing while checking
        # the path again. Reparse-point leaf identity must never be followed.
        with api.open_read(path) as second:
            observed=api.identity(second)
            check_identity(observed,size)
            if observed!=before or api.identity(handle)!=before:
                raise Refused("native fixture path/handle identity changed")
            checked_path(path,size,maximum)
    return raw
