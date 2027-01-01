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
        with patch.object(m,"command",return_value="DLL Name: KERNEL32.dll\n[Ordinal/Name Pointer] Table\n[   0] sqlite3_vec_init\n"):
            self.assertEqual(m.inspect_extension(self.root,{},"windows-x64",tools,self.root/"vec0.dll")["export"],"sqlite3_vec_init")
        with patch.object(m,"command",return_value="DLL Name: sqlite3.dll\n[Ordinal/Name Pointer] Table\n[   0] sqlite3_vec_init\n"),self.assertRaises(m.Refused):
            m.inspect_extension(self.root,{},"windows-x64",tools,self.root/"vec0.dll")

    def test_pe_export_old_and_new_binutils_formats(self):
        for rows in ("[   0] sqlite3_vec_init\n[   1] sqlite3_vec_numpy_init",
                     "[   0] +base[   1]  0000 sqlite3_vec_init\n[   1] +base[   2]  0001 sqlite3_vec_numpy_init"):
            text="DLL Name: KERNEL32.dll\n[Ordinal/Name Pointer] Table\n"+rows+"\n\nThe Function Table"
            self.assertIn("sqlite3_vec_init",m.pe_named_exports(text))
        for text in (
            "[0] sqlite3_vec_init", # outside named table
            "[Ordinal/Name Pointer] Table\n[0] nonsense sqlite3_vec_init",
            "[Ordinal/Name Pointer] Table\n[0] sqlite3_vec_init\n[1] sqlite3_vec_init",
            "[Ordinal/Name Pointer] Table\n[0] sqlite3_vec_init\n[0] another",
            "[Ordinal/Name Pointer] Table\n[0] sqlite3_vec_init\n\n[Ordinal/Name Pointer] Table\n[0] sqlite3_vec_init",
        ):
            with self.subTest(text=text),self.assertRaises(m.Refused):
                m.pe_named_exports(text)

    def test_standalone_host_no_system_sqlite(self):
        tools={"tools":{"otool":{"path":"/fake/otool"},"objdump":{"path":"/fake/objdump"}}}
        host=self.root/"host"
        with patch.object(m,"command",return_value=f"{host}:\n\t/usr/lib/libSystem.B.dylib (version 1)\n"):
            self.assertEqual(m.inspect_host(self.root,{},"macos-arm64",tools,host)["dependencies"],["/usr/lib/libSystem.B.dylib"])
        with patch.object(m,"command",return_value=f"{host}:\n\t/usr/lib/libsqlite3.dylib (version 1)\n"),self.assertRaises(m.Refused):
            m.inspect_host(self.root,{},"macos-arm64",tools,host)
        with patch.object(m,"command",return_value="DLL Name: KERNEL32.dll\nDLL Name: msvcrt.dll\n"):
            self.assertEqual(m.inspect_host(self.root,{},"windows-x64",tools,host)["dependencies"],["KERNEL32.dll","msvcrt.dll"])
        with patch.object(m,"command",return_value="DLL Name: sqlite3.dll\n"),self.assertRaises(m.Refused):
            m.inspect_host(self.root,{},"windows-x64",tools,host)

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
        for prohibited in ("contents: write","pull_request_target:","upload-artifact","secrets.","macos-15-xlarge"):
            self.assertNotIn(prohibited,workflow)


if __name__=="__main__":
    unittest.main()
