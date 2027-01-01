"""Static PE/COFF synthetic tests. Never runs Node, compiler or native input."""
import hashlib
import os
from pathlib import Path
import struct
import tempfile
import unittest

import tori_windows_node_link_input as link


def pe_fixture(names=None):
    names=sorted(link.REQUIRED_EXPORTS) if names is None else names
    raw=bytearray(0x2000)
    raw[:2]=b"MZ"; struct.pack_into("<I",raw,60,0x80)
    raw[0x80:0x84]=b"PE\0\0"
    struct.pack_into("<HHIIIHH",raw,0x84,link.AMD64,1,0,0,0,0xf0,0x22)
    opt=0x98; struct.pack_into("<H",raw,opt,0x20b)
    struct.pack_into("<I",raw,opt+108,16)
    struct.pack_into("<II",raw,opt+112,0x1000,0x800)
    sec=opt+0xf0; raw[sec:sec+8]=b".rdata\0\0"
    struct.pack_into("<IIII",raw,sec+8,0x1000,0x1000,0x1000,0x400)
    struct.pack_into("<IIHHIIIIIII",raw,0x400,0,0,0,0,0x1080,1,len(names),len(names),0x1100,0x1200,0x1300)
    raw[0x480:0x489]=b"node.exe\0"
    cur=0x800
    for i,name in enumerate(names):
        struct.pack_into("<I",raw,0x500+i*4,0x1800+i)
        struct.pack_into("<I",raw,0x600+i*4,0x1000+cur-0x400)
        struct.pack_into("<H",raw,0x700+i*2,i)
        b=name.encode()+b"\0";raw[cur:cur+len(b)]=b;cur+=len(b)
    return raw


def coff_member(symbol,dll="node.exe",machine=link.AMD64):
    payload=symbol.encode()+b"\0"+dll.encode()+b"\0"
    body=struct.pack("<HHHHIIHH",0,0xffff,0,machine,0,len(payload),0,4)+payload
    header=(b"node.exe/".ljust(16)+b"0".ljust(12)+b"0".ljust(6)+b"0".ljust(6)+b"644".ljust(8)+str(len(body)).encode().ljust(10)+b"`\n")
    assert len(header)==60
    return header+body+(b"\n" if len(body)&1 else b"")


class LinkInputTests(unittest.TestCase):
    def test_pe_fixture_export_identity(self):
        names,ords=link.pe_export_names(pe_fixture())
        self.assertEqual(names,sorted(link.REQUIRED_EXPORTS))
        self.assertEqual(ords,list(range(1,len(names)+1)))

    def test_invalid_pe_machine_type_rva_image_symbols(self):
        for change in ("machine","dll","directory","noexport","image","duplicate","missing","truncated"):
            with self.subTest(change=change):
                b=pe_fixture()
                if change=="machine": struct.pack_into("<H",b,0x84,0xaa64)
                elif change=="dll": struct.pack_into("<H",b,0x94+2,0x2022)
                elif change=="directory": struct.pack_into("<I",b,0x98+112,0xfffffff0)
                elif change=="noexport": struct.pack_into("<I",b,0x98+108,0)
                elif change=="image": b[0x480:0x489]=b"else.exe\0"
                elif change=="duplicate": struct.pack_into("<I",b,0x604,struct.unpack_from("<I",b,0x600)[0])
                elif change=="missing": b=pe_fixture(["unrelated"])
                elif change=="truncated": b=b[:128]
                with self.assertRaises(link.Blocked):
                    link.pe_export_names(b)

    def test_short_coff_imports_match_pe_names(self):
        names,ords=link.pe_export_names(pe_fixture())
        b=b"!<arch>\n"+b"".join(coff_member(x) for x in names)
        count,imports=link.inspect_import_archive(b,names,ords)
        self.assertEqual(count,len(names))
        self.assertEqual(imports,names)

    def test_coff_wrong_target_machine_image_duplicate_truncation(self):
        names,ords=link.pe_export_names(pe_fixture())
        for change in (coff_member("not_exported"),coff_member(names[0],dll="other.dll"),
                       coff_member(names[0],machine=0xaa64),coff_member(names[0])*2,
                       coff_member(names[0])[:61],b""):
            with self.subTest(length=len(change)), self.assertRaises(link.Blocked):
                link.inspect_import_archive(b"!<arch>\n"+change,names,ords)

    def test_exact_bytes_before_parser_no_aliases(self):
        with tempfile.TemporaryDirectory() as tmp:
            root=Path(tmp); p=root/"reviewed"
            p.write_bytes(b"synthetic")
            expected=hashlib.sha256(b"synthetic").hexdigest()
            with link.exact_file(p,expected,128) as data:
                self.assertEqual(data[:],b"synthetic")
            with self.assertRaises(link.Blocked):
                with link.exact_file(p,"0"*64,128): pass
            alias=root/"alias"; alias.symlink_to(p)
            with self.assertRaises(link.Blocked):
                with link.exact_file(alias,expected,128): pass
            os.link(p,root/"hard")
            with self.assertRaises(link.Blocked):
                with link.exact_file(p,expected,128): pass

    def test_unreviewed_manifest_refused(self):
        with self.assertRaisesRegex(link.Blocked,"unreviewed signed Node manifest"):
            link.check_manifest(b"0"*64+b"  win-x64/node.lib\n")


if __name__=="__main__":
    unittest.main()
