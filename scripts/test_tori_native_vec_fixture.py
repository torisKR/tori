"""No actual network, compiler, extension or app execution."""
import hashlib
from io import BytesIO
from pathlib import Path
import os
import struct
import sys
import tempfile
import unittest
from dataclasses import replace
from unittest.mock import patch

import tori_native_vec_fixture as m


class Response(BytesIO):
    def __init__(self, raw, url, code=200, length=None, encoding=""):
        super().__init__(raw)
        self._url = url
        self._code = code
        self.headers = {}
        if length is not None:
            self.headers["Content-Length"] = str(length)
        if encoding:
            self.headers["Content-Encoding"] = encoding

    def getcode(self):
        return self._code

    def geturl(self):
        return self._url


class Opener:
    def __init__(self, response):
        self.response = response
        self.calls = []

    def open(self, request, timeout):
        self.calls.append((request.full_url, request.get_method(), dict(request.header_items()), timeout))
        return self.response


def inert_pe_vector_export():
    # Two synthetic sections; zero-filled code is NOT an executable program.
    # Only parser fields are populated. No actual DLL or loader is involved.
    raw=bytearray(0x600);raw[:2]=b"MZ";struct.pack_into("<I",raw,60,0x80);raw[0x80:0x84]=b"PE\0\0"
    struct.pack_into("<HHIIIHH",raw,0x84,0x8664,2,0,0,0,0xf0,0x2002)
    opt=0x98;struct.pack_into("<H",raw,opt,0x20b)
    struct.pack_into("<II",raw,opt+56,0x3000,0x200)
    struct.pack_into("<I",raw,opt+108,16);struct.pack_into("<II",raw,opt+112,0x2000,0x100)
    for off,name,va,fo,flags in ((0x188,b".text",0x1000,0x200,0x60000020),(0x1b0,b".edata",0x2000,0x400,0x40000040)):
        raw[off:off+len(name)]=name
        struct.pack_into("<IIII",raw,off+8,0x200,va,0x200,fo)
        struct.pack_into("<I",raw,off+36,flags)
    struct.pack_into("<IIHHIIIIIII",raw,0x400,0,0,0,0,0x2080,1,2,2,0x2040,0x2050,0x2060)
    struct.pack_into("<II",raw,0x440,0x1010,0x1020);struct.pack_into("<II",raw,0x450,0x2090,0x20b0)
    struct.pack_into("<HH",raw,0x460,0,1)
    for off,text in ((0x480,b"vec0.dll\0"),(0x490,b"sqlite3_vec_init\0"),(0x4b0,b"sqlite3_vec_numpy_init\0")):
        raw[off:off+len(text)]=text
    return raw


def inert_pe_vector_import(dll=True,lib=b"KERNEL32.dll"):
    # Additional inert .idata section; exact descriptor, INT/IAT and one
    # import-by-name plus one ordinal. Neither synthetic image is executable.
    raw=inert_pe_vector_export();raw.extend(b"\0"*0x200)
    struct.pack_into("<H",raw,0x86,3);struct.pack_into("<H",raw,0x96,0x2002 if dll else 2)
    struct.pack_into("<I",raw,0x98+56,0x4000)
    struct.pack_into("<II",raw,0x98+120,0x3000,40)
    struct.pack_into("<II",raw,0x98+112+12*8,0x3060,24)
    raw[0x1d8:0x1de]=b".idata";struct.pack_into("<IIII",raw,0x1d8+8,0x200,0x3000,0x200,0x600)
    struct.pack_into("<I",raw,0x1d8+36,0xc0000040)
    struct.pack_into("<IIIII",raw,0x600,0x3040,0,0,0x30a0,0x3060)
    for off in (0x640,0x660):struct.pack_into("<QQQ",raw,off,0x30c0,(1<<63)|7,0)
    raw[0x6a0:0x6a0+len(lib)+1]=lib+b"\0"
    raw[0x6c2:0x6c2+len(b"GetLastError\0")]=b"GetLastError\0"
    return raw


class NativeFixtureTests(unittest.TestCase):
    def setUp(self):
        temp = tempfile.TemporaryDirectory()
        self.addCleanup(temp.cleanup)
        self.root = Path(temp.name).resolve()
        self.repo = Path(__file__).resolve().parent.parent

    def license_fixture(self):
        spec = next(s for s in m.reviewed_sources() if s.root == "vec" and s.source == "LICENSE-MIT")
        raw = (self.repo/"docs/non-audio-licenses/SQLITE-VEC-MIT.txt").read_bytes()
        return spec, raw

    def test_reviewed_helper_bytes_checked_before_eval(self):
        original=(self.repo/"scripts/tori_stage_sqlite_vec_source.py").read_bytes()
        self.assertEqual(len(original),m.REVIEWED_HELPER_SIZE)
        self.assertEqual(hashlib.sha256(original).hexdigest(),m.REVIEWED_HELPER_SHA256)
        marker=self.root/"ran"
        code=("from pathlib import Path\nPath("+repr(str(marker))+").write_text('unexpected')\n").encode()
        # Same-size tamper would execute a marker if evaluated before SHA check.
        tampered=self.root/"helper.py"
        tampered.write_bytes(code+b" "*(len(original)-len(code)))
        with self.assertRaises(m.Refused):
            m.load_reviewed_helper(tampered)
        self.assertFalse(marker.exists())
        good=self.root/"exact.py";good.write_bytes(original)
        module=m.load_reviewed_helper(good)
        self.assertEqual(module.VEC_COMMIT,m.reviewed.VEC_COMMIT)
        self.assertNotIn(m.HELPER_MODULE_NAME,sys.modules)
        with patch.dict(sys.modules,{m.HELPER_MODULE_NAME:module}),self.assertRaises(m.Refused):
            m.load_reviewed_helper(good)

    def test_shared_windows_helper_exact_pin_before_eval(self):
        original=(self.repo/"scripts/tori_hosted_windows_file.py").read_bytes()
        self.assertEqual(len(original),m.WINDOWS_HELPER_SIZE)
        self.assertEqual(hashlib.sha256(original).hexdigest(),m.WINDOWS_HELPER_SHA256)
        marker=self.root/"marker";p=self.root/"tampered.py"
        code=("from pathlib import Path\nPath("+repr(str(marker))+").write_text('unexpected')\n").encode()
        p.write_bytes(code+b" "*(len(original)-len(code)))
        with self.assertRaises(m.Refused):
            m.load_bound_module(p,m.WINDOWS_HELPER_SIZE,m.WINDOWS_HELPER_SHA256,
                                m.WINDOWS_HELPER_MODULE_NAME,m.read_plain_bounded_file)
        self.assertFalse(marker.exists())
        self.assertNotIn(m.WINDOWS_HELPER_MODULE_NAME,sys.modules)

    def test_windows_native_read_only_open_flags_and_disk_type(self):
        import ctypes
        from types import SimpleNamespace
        from unittest.mock import Mock
        api=m.windows_file.WindowsFileAPI.__new__(m.windows_file.WindowsFileAPI)
        api.c=SimpleNamespace(c_void_p=ctypes.c_void_p,get_last_error=lambda:5)
        api.open_w=Mock(return_value=123);api.type=Mock(return_value=1);api.close=Mock(return_value=True)
        p=self.root/"inert.exe"
        with api.open_read(p) as handle: self.assertEqual(handle,123)
        api.open_w.assert_called_once_with(str(p),0x80000000,1,None,3,0x08200000,None)
        api.type.assert_called_once_with(123);api.close.assert_called_once_with(123)
        api.type.return_value=3 # FILE_TYPE_PIPE
        with self.assertRaises(m.windows_file.Refused):
            with api.open_read(p): self.fail("nondisk handle entered")
        self.assertEqual(api.close.call_count,2)
        api.open_w.return_value=ctypes.c_void_p(-1).value
        with self.assertRaises(m.windows_file.Refused):
            with api.open_read(p): self.fail("invalid handle entered")
        self.assertEqual(api.close.call_count,2)

    def test_windows_file_handle_identity_not_crt_filename_mode(self):
        # Fixed read-only native API fixture: a filename-derived executable
        # st_mode and CRT descriptor st_mode are deliberately not compared.
        # This is not proof of the actual Windows runner's Win32 calls.
        from contextlib import contextmanager
        p=self.root/"inert.exe"; raw=b"fixture bytes"; p.write_bytes(raw)
        api=m.windows_file
        ident=api.FileIdentity(0x20,4,8,1,len(raw),11,12)
        class FakeAPI:
            def __init__(self): self.active=[]; self.calls=[]
            @contextmanager
            def open_read(self,path):
                handle=len(self.calls)+1; self.calls.append(("open",path)); self.active.append(handle)
                try: yield handle
                finally: self.active.remove(handle)
            def identity(self,handle):
                if handle not in self.active: raise RuntimeError("closed handle")
                return ident
            def read(self,handle,count):
                self.calls.append(("read",count)); return raw
        fake=FakeAPI()
        with patch.object(m.os,"fstat",side_effect=AssertionError("CRT fstat must not classify Windows filename mode")):
            self.assertEqual(api.read_file(p,len(raw),api=fake),raw)
        self.assertEqual([c[0] for c in fake.calls],["open","read","open"])
        self.assertEqual(fake.active,[])
        with patch.object(m.sys,"platform","win32"),patch.object(m.windows_file,"read_file",return_value=raw) as read,patch.object(m.os,"fstat",side_effect=AssertionError("CRT fstat forbidden")):
            self.assertEqual(m.read_bounded_file(p,len(raw)),raw);read.assert_called_once_with(p,len(raw))
        # Reproduce old stat/fstat comparison's refusal with a synthetic
        # filename-vs-descriptor mode difference (not an actual Win trace).
        from types import SimpleNamespace
        info=p.lstat(); fields={n:getattr(info,n) for n in ("st_dev","st_ino","st_mode","st_nlink","st_size","st_mtime_ns","st_ctime_ns")}
        fields["st_mode"] ^= 0o111
        with patch.object(m.os,"fstat",return_value=SimpleNamespace(**fields)),self.assertRaisesRegex(m.Refused,"changed on open"):
            m.read_plain_bounded_file(p,len(raw))

    def test_windows_file_rejects_changed_handle_or_path_and_unsafe_types(self):
        from contextlib import contextmanager
        p=self.root/"inert.exe"; raw=b"abc"; p.write_bytes(raw)
        api=m.windows_file; ident=api.FileIdentity(0x20,4,8,1,len(raw),11,12)
        class FakeAPI:
            def __init__(self,ids): self.ids=iter(ids); self.active=[]; self.reads=0
            @contextmanager
            def open_read(self,path):
                h=len(self.active)+1; self.active.append(h)
                try: yield h
                finally: self.active.remove(h)
            def identity(self,handle): return next(self.ids)
            def read(self,handle,count): self.reads+=1; return raw
        for field,value in (("attributes",0x400),("attributes",0x10),("attributes",0x40),
                            ("links",2),("size",99),("file_index",0),("volume_serial",0)):
            f=FakeAPI([ident._replace(**{field:value})])
            with self.subTest(field=field,value=value),self.assertRaises(api.Refused):
                api.read_file(p,len(raw),api=f)
            self.assertEqual(f.reads,0);self.assertEqual(f.active,[])
        for ids in ([ident,ident._replace(write_time=13)],
                    [ident,ident,ident._replace(file_index=9)],
                    [ident,ident,ident,ident._replace(links=2)]):
            f=FakeAPI(ids)
            with self.subTest(ids=ids),self.assertRaises(api.Refused): api.read_file(p,len(raw),api=f)
            self.assertEqual(f.active,[])

    def test_windows_win32_identity_requires_file_id_info_and_keeps_other_fields(self):
        import ctypes as c
        from types import SimpleNamespace
        from unittest.mock import Mock
        api=m.windows_file.WindowsFileAPI.__new__(m.windows_file.WindowsFileAPI)
        d=c.c_uint32
        class Time(c.Structure): _fields_=[("dwLowDateTime",d),("dwHighDateTime",d)]
        class Legacy(c.Structure):
            _fields_=[("attributes",d),("creation",Time),("access",Time),("write",Time),
                      ("volume",d),("size_high",d),("size_low",d),("links",d),("index_high",d),("index_low",d)]
        class Full(c.Structure): _fields_=[("volume",c.c_uint64),("identifier",c.c_ubyte*16)]
        api.c=SimpleNamespace(byref=c.byref,sizeof=c.sizeof,get_last_error=lambda:50)
        api.record=Legacy;api.file_id_record=Full
        def legacy(handle,ref):
            r=ref._obj;r.attributes=0x20;r.links=1;r.size_low=3;r.creation.dwLowDateTime=11;r.write.dwLowDateTime=12
            r.volume=7;r.index_low=8;return True
        def full(handle,info_class,ref,size):
            self.assertEqual((handle,info_class,size),(123,18,24))
            r=ref._obj;r.volume=(1<<48)|4;r.identifier[:]=((1<<112)|8).to_bytes(16,"little");return True
        api.info=Mock(side_effect=legacy);api.file_id=Mock(side_effect=full)
        want=m.windows_file.FileIdentity(0x20,(1<<48)|4,(1<<112)|8,1,3,11,12)
        self.assertEqual(api.identity(123),want)
        api.info.assert_called_once();api.file_id.assert_called_once()
        api.file_id.side_effect=None;api.file_id.return_value=False
        with self.assertRaisesRegex(m.windows_file.Refused,"full file identity"):
            api.identity(123)
        self.assertEqual(api.file_id.call_count,2)

    def test_windows_refS_full_file_id_not_legacy_64_bit(self):
        from contextlib import contextmanager
        api=m.windows_file; p=self.root/"inert.exe";raw=b"abc";p.write_bytes(raw)
        full=api.FileIdentity(0x20,(1<<48)|4,(1<<112)|8,1,len(raw),11,12)
        api.check_identity(full,len(raw))
        class FakeAPI:
            @contextmanager
            def open_read(self,path): yield path
            def __init__(self): self.ids=iter((full,full,full._replace(file_index=(2<<112)|8)))
            def identity(self,handle): return next(self.ids)
            def read(self,handle,count): return raw
        with self.assertRaisesRegex(api.Refused,"path/handle identity changed"):
            api.read_file(p,len(raw),api=FakeAPI())

    def test_node_large_read_exception_only_exact_previously_reviewed_members(self):
        api=m.windows_file
        want={"node.exe":(91081032,"48d1892809ac34d21aed7b21b3fbf6d6a4273b34a6637215e02f2d8fcefcb38e"),
              "node.lib":(2988566,"a0a84aa03917b578d286010b7521837e9ff1136ffb2e4a406c14316c33fd06f7")}
        self.assertEqual(api.NODE_LINK_PINS,want)
        self.assertEqual((api.DEFAULT_MAX_BYTES,api.NODE_LINK_MAX_BYTES),(64<<20,128<<20))
        p=self.root/"node.exe";size,digest=want[p.name];p.write_bytes(b"inert")
        with patch.object(api,"_read_file",return_value=b"inert") as read:
            for bad in ((self.root/"other.exe",size,digest),(p,size-1,digest),(p,size,"0"*64)):
                with self.assertRaises(api.Refused): api.read_node_link_member(*bad)
            read.assert_not_called()
            with self.assertRaisesRegex(api.Refused,"SHA mismatch"): api.read_node_link_member(p,size,digest)
            read.assert_called_once_with(p,size,128<<20,None)
        with patch.object(api,"WindowsFileAPI") as opened,self.assertRaises(api.Refused):
            api.read_file(p,size)
        opened.assert_not_called()

    def test_inert_file_suffix_read_actual_host(self):
        # On hosted Windows this exercises actual CreateFileW/handle metadata
        # and ReadFile for both text and executable suffixes. Never execute.
        raw=b"inert fixture, not an executable"
        for suffix in (".py",".exe",".dll"):
            p=self.root/("inert"+suffix);p.write_bytes(raw)
            self.assertEqual(m.read_bounded_file(p,len(raw)),raw)
        with self.assertRaises(m.Refused): m.read_exact_local(p,len(raw),"0"*64)

    def test_exact_source_inventory(self):
        specs = m.reviewed_sources()
        self.assertEqual(len(specs), 10)
        self.assertEqual(len({s.destination for s in specs}), len(specs))
        self.assertEqual(len({s.url for s in specs}), len(specs))
        for s in specs:
            self.assertTrue(s.url.startswith("https://raw.githubusercontent.com/"))
            self.assertTrue(any(commit in s.url for commit in (m.reviewed.VEC_COMMIT,m.reviewed.BINDINGS_COMMIT,m.reviewed.BETTER_COMMIT)))
            self.assertRegex(s.sha256, r"^[0-9a-f]{64}$")
            self.assertRegex(s.blob, r"^[0-9a-f]{40}$")
            self.assertGreater(s.size,0)
            self.assertNotIn(".tgz",s.url)
        self.assertEqual(next(s for s in specs if s.source.endswith("sqlite3.c")).size,9282307)

    def test_exact_approved_text_fetch_only(self):
        spec,raw=self.license_fixture()
        opener=Opener(Response(raw,spec.url,length=len(raw)))
        self.assertEqual(m.fetch_exact(spec,opener),raw)
        url,method,headers,timeout=opener.calls[0]
        self.assertEqual((url,method,timeout),(spec.url,"GET",45))
        self.assertNotIn("Authorization",headers)
        self.assertNotIn("Cookie",headers)

    def test_unapproved_url_refused_before_fetch(self):
        spec,raw=self.license_fixture()
        opener=Opener(Response(raw,spec.url))
        with self.assertRaises(m.Refused):
            m.fetch_exact(replace(spec,url="https://foreign.invalid/source"),opener)
        self.assertFalse(opener.calls)

    def test_redirect_status_hash_and_encoding(self):
        spec,raw=self.license_fixture()
        for response in (
            Response(raw,"https://foreign.invalid/source"),
            Response(raw,spec.url,code=302),
            Response(raw,spec.url,encoding="gzip"),
            Response(raw,spec.url,length=len(raw)-1),
            Response(raw+b"x",spec.url),
            Response(b"x"*len(raw),spec.url),
        ):
            with self.subTest(response=response),self.assertRaises(m.Refused):
                m.fetch_exact(spec,Opener(response))

    def test_nontext_source_refused_even_if_digest_matches(self):
        for raw in (b"bad\x00text",b"bad\xff"):
            with self.assertRaises(m.Refused):
                m.verify_text(raw,len(raw),hashlib.sha256(raw).hexdigest())

    def test_source_failure_before_output_or_compiler(self):
        with patch.object(m,"read_exact_local",return_value=b"fixture"),              patch.object(m,"fetch_exact",side_effect=m.Refused("fixture denied")),              patch.object(m,"write_new") as write, patch.object(m,"command") as command:
            with self.assertRaises(m.Refused):
                m.stage_sources(self.repo,self.root)
            write.assert_not_called()
            command.assert_not_called()
            self.assertEqual(list(self.root.iterdir()),[])

    def test_no_local_or_unowned_runner(self):
        commit="a"*40
        with self.assertRaises(m.Refused):
            m.fixture_context("macos-arm64",commit,{},self.repo)
        with patch("tori_native_vec_fixture.platform.system",return_value="Darwin"),patch("tori_native_vec_fixture.platform.machine",return_value="arm64"):
            temp=self.root/"runner-temp";temp.mkdir()
            repo=self.root/"checkout";repo.mkdir()
            env={"GITHUB_ACTIONS":"true","RUNNER_ENVIRONMENT":"github-hosted","GITHUB_REPOSITORY":"torisKR/tori","GITHUB_REPOSITORY_ID":"1518362903","GITHUB_EVENT_NAME":"pull_request","GITHUB_BASE_REF":"main","RUNNER_OS":"macOS","RUNNER_ARCH":"ARM64","GITHUB_RUN_ID":"1","GITHUB_RUN_ATTEMPT":"1","RUNNER_TEMP":str(temp)}
            ok=m.fixture_context("macos-arm64",commit,env,repo)
            self.assertEqual(ok.parent,temp)
            for changes in ({"RUNNER_ENVIRONMENT":"self-hosted"},{"GITHUB_REPOSITORY":"other/repo"},{"GITHUB_REPOSITORY_ID":"99"},{"GITHUB_BASE_REF":"other"},{"RUNNER_ARCH":"X64"},{"GITHUB_RUN_ID":"0"}):
                with self.subTest(changes=changes),self.assertRaises(m.Refused):
                    m.fixture_context("macos-arm64",commit,{**env,**changes},repo)
            push={**env,"GITHUB_EVENT_NAME":"push","GITHUB_REF":"refs/heads/main"}
            self.assertEqual(m.fixture_context("macos-arm64",commit,push,repo).parent,temp)
            with self.assertRaises(m.Refused):
                m.fixture_context("macos-arm64",commit,{**push,"GITHUB_REF":"refs/heads/other"},repo)

    def test_minimal_environment_and_fixed_compile_args(self):
        root=self.root/"mac";root.mkdir()
        with patch.dict(os.environ,{"GITHUB_TOKEN":"secret-fixture","HTTP_PROXY":"bad","CFLAGS":"bad","HOME":"bad"}):
            env=m.isolated_environment(root,"macos-arm64")
        self.assertNotIn("GITHUB_TOKEN",env)
        self.assertNotIn("HTTP_PROXY",env)
        self.assertNotIn("CFLAGS",env)
        self.assertEqual(env["HOME"],str(root/"home"))
        # Absolute synthetic compiler path is never executed.
        compiler=self.root/"cc"
        mac=m.compile_commands("macos-arm64",compiler,["-arch","arm64","-isysroot","/sdk"])
        win=m.compile_commands("windows-x64",compiler,[])
        self.assertIn("-DSQLITE_VEC_ENABLE_NEON",mac[0])
        self.assertNotIn("-DSQLITE_VEC_ENABLE_NEON",win[0])
        self.assertEqual(mac[2:],("out/vec0.dylib","out/vec_host"))
        self.assertEqual(win[2:],("out/vec0.dll","out/vec_host.exe"))
        for ext,host,_,_ in (mac,win):
            self.assertNotIn("-DSQLITE_CORE",ext)
            self.assertNotIn("-lsqlite3",ext)
            self.assertIn("host/sqlite3.c",host)
            self.assertIn("host/vec_host.c",host)

    def test_synthetic_native_binary_header_checks(self):
        # Tiny inert fabricated headers only; never execute these files.
        mac=self.root/"fixture.dylib"
        mac.write_bytes(b"\xcf\xfa\xed\xfe"+struct.pack("<III",0x0100000c,0,6)+b"\0"*16)
        self.assertEqual(m.binary_digest(mac,"macos-arm64",True)["bytes"],32)
        with self.assertRaises(m.Refused):
            m.binary_digest(mac,"macos-arm64",False)
        pe=self.root/"fixture.dll"
        raw=bytearray(100);raw[:2]=b"MZ";struct.pack_into("<I",raw,60,64);raw[64:68]=b"PE\0\0"
        struct.pack_into("<H",raw,68,0x8664);struct.pack_into("<H",raw,86,0x2002);struct.pack_into("<H",raw,88,0x20b)
        pe.write_bytes(raw)
        self.assertEqual(m.binary_digest(pe,"windows-x64",True)["bytes"],100)
        with self.assertRaises(m.Refused):
            m.binary_digest(pe,"windows-x64",False)

    def test_export_and_dependency_policy_no_execution(self):
        ext=self.root/"vec0.dylib"
        tools={"tools":{"nm":{"path":"/fake/nm"},"otool":{"path":"/fake/otool"},"objdump":{"path":"/fake/objdump"}}}
        with patch.object(m,"command",side_effect=["000000 T _sqlite3_vec_init\n",f"{ext}:\n\tout/vec0.dylib (compatibility version 0.0.0)\n\t/usr/lib/libSystem.B.dylib (version 1)\n"]) as call:
            got=m.inspect_extension(self.root,{},"macos-arm64",tools,ext)
            self.assertEqual(got["export"],"_sqlite3_vec_init")
            self.assertEqual(call.call_count,2)
        with patch.object(m,"command",side_effect=["000000 T _sqlite3_vec_init\n",f"{ext}:\n\t/tmp/foreign.dylib (version 1)\n"]),self.assertRaises(m.Refused):
            m.inspect_extension(self.root,{},"macos-arm64",tools,ext)
        win_ext=self.root/"vec0.dll";win_ext.write_bytes(inert_pe_vector_import())
        info=m.binary_digest(win_ext,"windows-x64",True)
        # Exact held bytes now prove both export and imports; no objdump text
        # execution/display bound/fallback in the Windows inspection path.
        with patch.object(m,"command") as executed:
            got=m.inspect_extension(self.root,{},"windows-x64",tools,win_ext,info)
            self.assertEqual(got["export"],"sqlite3_vec_init")
            self.assertEqual(got["export_rva"],0x1010)
            self.assertEqual(got["dependencies"],["KERNEL32.dll"])
            self.assertEqual(got["import_symbol_count"],2)
        executed.assert_not_called()
        win_ext.write_bytes(inert_pe_vector_import(lib=b"sqlite3.dll"))
        info=m.binary_digest(win_ext,"windows-x64",True)
        with patch.object(m,"command") as executed,self.assertRaises(m.Refused):
            m.inspect_extension(self.root,{},"windows-x64",tools,win_ext,info)
        executed.assert_not_called()
        changed=inert_pe_vector_import();changed[-1]=1;win_ext.write_bytes(changed)
        with patch.object(m,"command") as executed,self.assertRaises(m.Refused):
            m.inspect_extension(self.root,{},"windows-x64",tools,win_ext,info)
        executed.assert_not_called()

    def test_pe_export_exact_named_code_from_bytes(self):
        raw=bytes(inert_pe_vector_export())
        got=m.pe_vector_entrypoint(raw)
        self.assertEqual(got,{"export":"sqlite3_vec_init","export_rva":0x1010,"export_ordinal":1})
        # A printable matching name in unrelated bytes cannot supply proof.
        bad=bytearray(raw);bad[0x490]=ord("X");bad[0x250:0x250+len(b"sqlite3_vec_init\0")]=b"sqlite3_vec_init\0"
        with self.assertRaises(m.Refused): m.pe_vector_entrypoint(bytes(bad))
        for bad in (raw[:70],raw[:0x19f],raw[:0x4b0],raw[:0x5ff]):
            with self.subTest(n=len(bad)),self.assertRaises(m.Refused): m.pe_vector_entrypoint(bad)

    def test_pe_export_refuses_forwarded_noncode_bad_ordinals_and_overlapping_sections(self):
        # Every change corrupts exactly one synthetic field. No output is
        # executed, and no text-output parser supplies a fallback.
        changes=((0x440,"<I",0x2080), # forwarded or export-directory target
                 (0x440,"<I",0),      # null address table entry
                 (0x440,"<I",0x3100), # unmapped RVA
                 (0x188+36,"<I",0x40000020), # named target non-executable
                 (0x460,"<H",2),       # ordinal index outside function table
                 (0x454,"<I",0x2090), # duplicate name
                 (0x418,"<I",0xffffffff), # excessive name count
                 (0x400+32,"<I",0x2040), # overlapping name/function table
                 (0x450,"<I",0x20ff), # unterminated / invalid name
                 (0x1b0+12,"<I",0x1000), # overlapping virtual sections
                 (0x1b0+20,"<I",0x200), # overlapping raw sections
                 (0x1b0+20,"<I",0x180), # raw region aliases headers
                 (0x98+112,"<I",0x2800), # unmapped export directory
                 (0x98+116,"<I",0x10000000), # invalid export range
                 (0x84,"<H",0x14c), # wrong machine
                 (0x98,"<H",0x10b)) # PE32, not PE32+
        for offset,fmt,value in changes:
            bad=inert_pe_vector_export();struct.pack_into(fmt,bad,offset,value)
            with self.subTest(offset=hex(offset),value=value),self.assertRaises(m.Refused):
                m.pe_vector_entrypoint(bytes(bad))

    def test_pe_import_directory_exact_names_and_thunks(self):
        for dll in (True,False):
            raw=bytes(inert_pe_vector_import(dll))
            self.assertEqual(m.pe_import_dependencies(raw,dll),{"dependencies":["KERNEL32.dll"],"import_symbol_count":2,"import_observation":"pe32plus-import-descriptors"})
        # A PE permits an import directory size covering more than the
        # descriptor array; parsing still stops at the exact null descriptor.
        raw=inert_pe_vector_import();struct.pack_into("<I",raw,0x98+124,0x100)
        self.assertEqual(m.pe_import_dependencies(bytes(raw),True)["import_symbol_count"],2)
        # Zero OriginalFirstThunk is valid for unbound imports: observe the
        # same coherent bounded initial IAT directly, not an absent proof.
        raw=inert_pe_vector_import();struct.pack_into("<I",raw,0x600,0)
        self.assertEqual(m.pe_import_dependencies(bytes(raw),True)["import_symbol_count"],2)

    def test_pe_import_refuses_malformed_or_unobserved_import_routes(self):
        changes=((0x98+124,"<I",20), # no null descriptor within directory
                 (0x600+12,"<I",0x3900), # DLL name outside raw section
                 (0x600+16,"<I",0), # no IAT
                 (0x600+4,"<I",1), # bound timestamp
                 (0x640,"<Q",0x100000000), # oversized import-by-name RVA
                 (0x640+8,"<Q",(1<<63)|(1<<32)|7), # reserved ordinal bits
                 (0x660,"<Q",0x30d0), # IAT vs lookup mismatch
                 (0x600,"<I",0x3000), # thunk aliases descriptors
                 (0x98+112+13*8,"<Q",(20<<32)|0x30d0), # delay imports
                 (0x98+112+11*8,"<Q",(20<<32)|0x30d0), # bound imports
                 (0x98+112+12*8,"<Q",(8<<32)|0x3060), # truncated claimed IAT
                 (0x98+112+12*8,"<Q",(0x300<<32)|0x3060)) # IAT extends beyond raw section
        for off,fmt,value in changes:
            raw=inert_pe_vector_import();struct.pack_into(fmt,raw,off,value)
            with self.subTest(off=hex(off)),self.assertRaises(m.Refused):m.pe_import_dependencies(bytes(raw),True)
        for lib in (b"..\\KERNEL32.dll",b"C:/kernel32.dll",b"not-a-library",b""):
            with self.subTest(lib=lib),self.assertRaises(m.Refused):m.pe_import_dependencies(bytes(inert_pe_vector_import(lib=lib)),True)
        raw=inert_pe_vector_import();struct.pack_into("<I",raw,0x98+124,60)
        raw[0x614:0x628]=raw[0x600:0x614]
        with self.assertRaises(m.Refused):m.pe_import_dependencies(bytes(raw),True)

    def test_standalone_host_no_system_sqlite(self):
        tools={"tools":{"otool":{"path":"/fake/otool"},"objdump":{"path":"/fake/objdump"}}}
        host=self.root/"host"
        with patch.object(m,"command",return_value=f"{host}:\n\t/usr/lib/libSystem.B.dylib (version 1)\n"):
            self.assertEqual(m.inspect_host(self.root,{},"macos-arm64",tools,host)["dependencies"],["/usr/lib/libSystem.B.dylib"])
        with patch.object(m,"command",return_value=f"{host}:\n\t/usr/lib/libsqlite3.dylib (version 1)\n"),self.assertRaises(m.Refused):
            m.inspect_host(self.root,{},"macos-arm64",tools,host)
        host=self.root/"vec_host.exe";host.write_bytes(inert_pe_vector_import(False))
        info=m.binary_digest(host,"windows-x64",False)
        with patch.object(m,"command") as executed:
            self.assertEqual(m.inspect_host(self.root,{},"windows-x64",tools,host,info)["dependencies"],["KERNEL32.dll"])
        executed.assert_not_called()
        host.write_bytes(inert_pe_vector_import(False,b"sqlite3.dll"));info=m.binary_digest(host,"windows-x64",False)
        with patch.object(m,"command") as executed,self.assertRaises(m.Refused):
            m.inspect_host(self.root,{},"windows-x64",tools,host,info)
        executed.assert_not_called()

    def test_native_fixture_refusal_identifies_phase_without_changing_output_bound(self):
        from contextlib import redirect_stderr
        from io import StringIO
        self.assertEqual(m.MAX_TOOL_OUTPUT,256<<10)
        root=self.root;tools={"tools":{}}
        with patch.object(m.sys,"argv",["fixture","--target","windows-x64","--source-commit","a"*40]), \
             patch.object(m,"fixture_context",return_value=root),patch.object(m,"stage_sources",return_value=([],{})), \
             patch.object(m,"isolated_environment",return_value={}),patch.object(m,"identify_tools",return_value=(root/"cc",[],tools)), \
             patch.object(m,"assert_toolchain"),patch.object(m,"command",side_effect=m.Refused("native tool output exceeds fixture bound")) as command:
            err=StringIO()
            with redirect_stderr(err):self.assertEqual(m.main(),2)
            self.assertIn("refused (compile-extension): native tool output exceeds fixture bound",err.getvalue())
            self.assertEqual(command.call_count,1)

    def test_native_binary_link_and_source_substitution_denied(self):
        p=self.root/"fixture"
        p.write_bytes(b"synthetic")
        alias=self.root/"alias"
        try:
            alias.symlink_to(p)
        except OSError:
            # Standard Windows runner may deny creating symlinks; exercise
            # the explicit reparse/alias rejection without granting privilege.
            with patch.object(Path,"is_symlink",return_value=True),self.assertRaises(m.Refused):
                m.read_bounded_file(p,len(b"synthetic"))
        else:
            with self.assertRaises(m.Refused):
                m.read_bounded_file(alias,len(b"synthetic"))
        try:
            os.link(p,self.root/"hardlink")
        except OSError:
            info=p.lstat()
            class Linked:
                st_mode=info.st_mode
                st_nlink=2
            with patch.object(Path,"lstat",return_value=Linked()),self.assertRaises(m.Refused):
                m.read_bounded_file(p,len(b"synthetic"))
        else:
            with self.assertRaises(m.Refused):
                m.read_bounded_file(p,len(b"synthetic"))

    def test_exact_harness_and_workflow_source(self):
        raw=(self.repo/"scripts/native-vec-fixture/vec_host.c").read_bytes()
        self.assertEqual(len(raw),m.HARNESS_BYTES)
        self.assertEqual(hashlib.sha256(raw).hexdigest(),m.HARNESS_SHA256)
        self.assertIn(b'sqlite3_open_v2(":memory:"',raw)
        self.assertIn(b'sqlite3_load_extension(db, argv[1], "sqlite3_vec_init"',raw)
        self.assertIn(m.MARKER.encode(),raw)
        workflow=(self.repo/".github/workflows/tori-native-vec-fixture.yml").read_text()
        for expected in ("contents: read","runner: macos-15","runner: windows-2022","persist-credentials: false",
                         "github.event.pull_request.head.repo.full_name == github.repository","workflow_dispatch:",
                         "github.ref == 'refs/heads/main'","github.repository_id == '1518362903'","GIT_CONFIG_KEY_0: core.autocrlf","GIT_CONFIG_VALUE_0: 'false'","GIT_CONFIG_KEY_1: core.eol","GIT_CONFIG_VALUE_1: lf"):
            self.assertIn(expected,workflow)
        self.assertEqual(workflow.count("scripts/tori_hosted_windows_file.py"),2)
        self.assertIn("group: tori-native-vec-fixture-${{ github.event_name == 'pull_request' && format('pr-{0}', github.event.pull_request.number) || format('ref-{0}', github.ref) }}",workflow)
        self.assertIn("cancel-in-progress: true",workflow)
        for prohibited in ("contents: write","pull_request_target:","upload-artifact","secrets.","macos-15-xlarge"):
            self.assertNotIn(prohibited,workflow)


if __name__=="__main__":
    unittest.main()
