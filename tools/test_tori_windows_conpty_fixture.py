import hashlib
from pathlib import Path, PurePosixPath
import unittest
import tori_windows_conpty_fixture as m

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
        good='''8664 machine (x64)\n2000 DLL\n  Section contains the following exports for test.node\n\n   ordinal hint RVA      name\n\n         1    0 00001000 napi_register_module_v1\n         2    1 00001020 node_api_module_get_api_version_v1\n\n  Summary\n'''
        self.assertEqual(m.pe_exports(good),['napi_register_module_v1','node_api_module_get_api_version_v1'])
        for bad in (good.replace('8664','14C'),good.replace('00001020','00000000'),good.replace('node_api_module_get_api_version_v1','other'),good.replace('  Summary','         3    2 00001030 unexpected\n  Summary'),good.replace('napi_register_module_v1','napi_register_module_v1 = other.dll.x'),good.replace('ordinal hint RVA      name','ordinal hint RVA explanation')):
            with self.assertRaises(m.Refused):m.pe_exports(bad)

    def test_dependencies_fail_closed(self):
        good='''Image has the following dependencies:\n\n    KERNEL32.dll\n    node.exe\n    VCRUNTIME140.dll\n    MSVCP140.dll\n    api-ms-win-crt-runtime-l1-1-0.dll\n    SHLWAPI.dll\n\n  Summary\n'''
        self.assertEqual(m.pe_dependencies(good,'conpty'),sorted(['kernel32.dll','node.exe','vcruntime140.dll','msvcp140.dll','api-ms-win-crt-runtime-l1-1-0.dll','shlwapi.dll']))
        for bad in (good.replace('node.exe','other.exe'),good.replace('SHLWAPI.dll','conpty.dll'),good.replace('KERNEL32.dll','OpenConsole.exe'),good.replace('SHLWAPI.dll','node.exe')):
            with self.assertRaises(m.Refused):m.pe_dependencies(bad,'conpty')
        with self.assertRaises(m.Refused):m.pe_dependencies(good,'conpty_console_list')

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
