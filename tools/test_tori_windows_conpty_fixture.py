import hashlib
import struct
from pathlib import Path, PurePosixPath
import unittest
import tori_windows_conpty_fixture as m

def inert_pe(kind,names=None):
    # Inert zero-filled sections are ONLY parser fixtures, never executable.
    names=names if names is not None else [b'KERNEL32.dll',b'node.exe',b'SHLWAPI.dll']
    raw=bytearray(0xe00);raw[:2]=b"MZ";struct.pack_into("<I",raw,60,0x80);raw[0x80:0x84]=b"PE\0\0"
    struct.pack_into("<HHIIIHH",raw,0x84,0x8664,3,0,0,0,0xf0,0x2002)
    opt=0x98;struct.pack_into("<H",raw,opt,0x20b)
    struct.pack_into("<II",raw,opt+56,0x4000,0x200);struct.pack_into("<I",raw,opt+108,16)
    struct.pack_into("<II",raw,opt+112,0x2000,0x180)
    struct.pack_into("<II",raw,opt+120,0x3000,20*(len(names)+1))
    struct.pack_into("<II",raw,opt+112+12*8,0x3200,len(names)*16)
    for off,name,va,fo,size,flags in ((0x188,b".text",0x1000,0x200,0x200,0x60000020),(0x1b0,b".edata",0x2000,0x400,0x200,0x40000040),(0x1d8,b".idata",0x3000,0x600,0x800,0xc0000040)):
        raw[off:off+len(name)]=name
        struct.pack_into("<IIII",raw,off+8,size,va,size,fo);struct.pack_into("<I",raw,off+36,flags)
    struct.pack_into("<IIHHIIIIIII",raw,0x400,0,0,0,0,0x2070,1,2,2,0x2040,0x2050,0x2060)
    struct.pack_into("<II",raw,0x440,0x1010,0x1020);struct.pack_into("<II",raw,0x450,0x2090,0x20c0);struct.pack_into("<HH",raw,0x460,0,1)
    for off,text in ((0x470,kind.encode()+b".node\0"),(0x490,b"napi_register_module_v1\0"),(0x4c0,b"node_api_module_get_api_version_v1\0")):
        raw[off:off+len(text)]=text
    # Alias offset used in wrong-name test below is inside actual name.
    for i,name in enumerate(names):
        lookup=0x3100+i*16;iat=0x3200+i*16;library=0x3300+i*64;symbol=0x3500+i*48
        struct.pack_into("<IIIII",raw,0x600+i*20,lookup,0,0,library,iat)
        for rva in (lookup,iat):struct.pack_into("<QQ",raw,0x600+rva-0x3000,symbol,0)
        raw[0x600+library-0x3000:0x600+library-0x3000+len(name)+1]=name+b"\0"
        text=b"synthetic_symbol\0";off=0x600+symbol-0x3000+2;raw[off:off+len(text)]=text
    return raw

class Contract(unittest.TestCase):
    def test_source_scope_exact_and_no_vendor(self):
        self.assertEqual(len(m.SOURCE_BLOBS), 13)
        self.assertEqual(set(m.SOURCE_BLOBS), {
            'node-pty/LICENSE','node-pty/package.json','node-pty/binding.gyp',
            'node-pty/src/win/conpty.cc','node-pty/src/win/conpty.h',
            'node-pty/src/win/conpty_console_list.cc','node-pty/src/win/path_util.cc','node-pty/src/win/path_util.h',
            'node-addon-api/LICENSE.md','node-addon-api/package.json','node-addon-api/napi.h',
            'node-addon-api/napi-inl.h','node-addon-api/napi-inl.deprecated.h'})
        self.assertEqual(len(m.SOURCE_REPOS),2)
        for name in m.SOURCE_BLOBS:
            self.assertIn(m.source_url(name), [f'https://raw.githubusercontent.com/{repo}/{ref}/{name.split("/",1)[1]}' for repo,ref in m.SOURCE_REPOS.values()])
        for name in ('node-pty/src/win/winpty.cc','node-pty/../x','node-pty/prebuilds/win32-x64/conpty.dll','node-pty/LICENSE/'):
            with self.assertRaises(m.Refused):m.source_url(name)

    def test_exact_bytes_both_hashes_not_just_metadata(self):
        raw=b'ordinary source\n'
        p={'size':len(raw),'sha256':hashlib.sha256(raw).hexdigest(),'git_blob_sha1':hashlib.sha1(b'blob '+str(len(raw)).encode()+b'\0'+raw).hexdigest()}
        self.assertEqual(m.verify_member(raw,p),raw)
        for bad in (raw+b'!', b'X'+raw[1:]):
            with self.assertRaises(m.Refused):m.verify_member(bad,p)
        with self.assertRaises(m.Refused):m.verify_member(raw,{**p,'git_blob_sha1':'0'*40})
        nul=b'not\0text'
        q={'size':len(nul),'sha256':hashlib.sha256(nul).hexdigest(),'git_blob_sha1':hashlib.sha1(b'blob '+str(len(nul)).encode()+b'\0'+nul).hexdigest()}
        with self.assertRaises(m.Refused):m.verify_member(nul,q)

    def test_compile_plan_target_only_explicit_sources_and_dlls(self):
        root=PurePosixPath('/fixture')
        plan=m.compile_plan({'cl':root/'cl.exe','link':root/'link.exe'},root/'headers',root/'source',root/'out',root/'node.lib',root/'kernel32.lib',root/'shlwapi.lib')
        self.assertEqual([x[0] for x in plan],['compile-conpty','compile-path-util','link-conpty','compile-console-list','link-console-list'])
        argv=[[str(s) for s in args] for _,args in plan]
        self.assertEqual([x for a in argv for x in a if x.endswith('.cc')],['/fixture/source/node-pty/src/win/conpty.cc','/fixture/source/node-pty/src/win/path_util.cc','/fixture/source/node-pty/src/win/conpty_console_list.cc'])
        self.assertEqual([x for a in argv for x in a if x.startswith('/OUT:')],['/OUT:/fixture/out/conpty.node','/OUT:/fixture/out/conpty_console_list.node'])
        self.assertTrue(all('/UNDEBUG' in argv[i] and '/DNAPI_VERSION=10' in argv[i] and '/DNDEBUG' not in argv[i] for i in (0,1,3)))
        self.assertIn('/fixture/shlwapi.lib',argv[2])
        self.assertNotIn('/fixture/shlwapi.lib',argv[4])
        self.assertTrue(all(not any(s in x.lower() for s in ('winpty.','openconsole','conpty.dll','npm','node-gyp')) for a in argv for x in a))

    def test_exports_parser_strict_named_pe_exports(self):
        good=inert_pe('conpty')
        self.assertEqual(m.pe_exports(bytes(good),'conpty'),['napi_register_module_v1','node_api_module_get_api_version_v1'])
        for off,fmt,value in ((0x84,'<H',0x14c),(0x96,'<H',2),(0x444,'<I',0),
                              (0x444,'<I',0x2090),(0x444,'<I',0x3010),
                              (0x460,'<H',1),(0x414,'<I',3),(0x1b0+12,'<I',0x1000),
                              (0x1b0+20,'<I',0x200)):
            bad=bytearray(good);struct.pack_into(fmt,bad,off,value)
            with self.assertRaises(m.Refused):m.pe_exports(bytes(bad),'conpty')
        for off,value in ((0x490,b'not_expected_export_name\0'),(0x470,b'wrong.node\0')):
            bad=bytearray(good);bad[off:off+len(value)]=value
            with self.assertRaises(m.Refused):m.pe_exports(bytes(bad),'conpty')
        with self.assertRaises(m.Refused):m.pe_exports(bytes(good[:0x450]),'conpty')
        with self.assertRaises(m.Refused):m.pe_exports('dumpbin fake text','conpty')

    def test_direct_pe_import_dependencies(self):
        names=[b'KERNEL32.dll',b'node.exe',b'VCRUNTIME140.dll',b'MSVCP140.dll',
               b'api-ms-win-crt-runtime-l1-1-0.dll',b'SHLWAPI.dll']
        good=inert_pe('conpty',names)
        self.assertEqual(m.pe_dependencies(bytes(good),'conpty'),sorted(x.decode().lower() for x in names))
        self.assertEqual(m.pe_dependencies(bytes(inert_pe('conpty_console_list',names[:-1])),'conpty_console_list'),
                         sorted(x.decode().lower() for x in names[:-1]))
        for bad_names in ([b'KERNEL32.dll',b'other.exe',b'SHLWAPI.dll'],[b'KERNEL32.dll',b'node.exe',b'conpty.dll',b'SHLWAPI.dll'],
                          [b'KERNEL32.dll',b'node.exe',b'OpenConsole.exe',b'SHLWAPI.dll'],
                          [b'KERNEL32.dll',b'node.exe',b'node.exe',b'SHLWAPI.dll'],[b'KERNEL32.dll',b'node.exe'],
                          [b'KERNEL32.dll',b'node.exe',b'../SHLWAPI.dll']):
            with self.assertRaises(m.Refused):m.pe_dependencies(bytes(inert_pe('conpty',bad_names)),'conpty')
        with self.assertRaises(m.Refused):m.pe_dependencies(bytes(good),'conpty_console_list')

    def test_pe_import_rejects_bound_delay_thunks_and_rva_aliases(self):
        good=inert_pe('conpty')
        for off,fmt,value in ((0x98+112+13*8,'<Q',0x2800003000),(0x98+112+11*8,'<Q',0x2800003000),
                              (0x604,'<I',1),(0x600,'<I',0x3000),(0x610,'<I',0x3208),
                              (0x800,'<Q',0x3530),(0x700,'<Q',0x3530),
                              (0x98+112+8,'<I',0x5000),(0x98+112+12*8+4,'<I',8)):
            bad=bytearray(good);struct.pack_into(fmt,bad,off,value)
            with self.assertRaises(m.Refused):m.pe_dependencies(bytes(bad),'conpty')

    def test_fixture_authority_remains_false_and_probe_exports_only(self):
        want=m.expected_export_observation()
        self.assertEqual(want['conpty'],['clear','connect','kill','resize','startProcess'])
        self.assertEqual(want['conpty_console_list'],['getConsoleProcessList'])
        self.assertIs(want['calledNativeMethods'],False)
        self.assertIs(want['applicationRuntimeVerified'],False)
        self.assertIs(want['releaseReady'],False)
        source=(Path(__file__).parent/'native-conpty-fixture'/'exports.cjs').read_text()
        self.assertIn('Object.keys',source); self.assertIn('typeof addon[key]',source)
        for operation in ('addon.startProcess(', 'addon.connect(', 'addon.resize(', 'addon.kill(', 'addon.getConsoleProcessList(', 'child_process', 'spawn(', 'exec(', 'process.kill('):
            self.assertNotIn(operation,source)

    def test_workflow_owned_read_only_no_artifact_or_release(self):
        text=(Path(__file__).resolve().parent.parent/'.github/workflows/tori-windows-conpty-fixture.yml').read_text()
        for x in ('contents: read','windows-2022','github.repository_id','1518362903','persist-credentials: false','GIT_CONFIG_VALUE_0: \'false\'','--target windows-x64','github.event.pull_request.head.repo.id'):
            self.assertIn(x,text)
        for x in ('pull_request_target','contents: write','upload-artifact','secrets.','npm install','npm publish'):
            self.assertNotIn(x,text)
