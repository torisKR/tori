"""Offline tests of host admission, exact source pins and fixed tool argv."""
import json
import os
import subprocess
from pathlib import Path
import tempfile
import unittest
from unittest.mock import patch

import tori_native_node_abi_fixture as fixture


def context(target="windows-x64"):
    return {"GITHUB_ACTIONS":"true","GITHUB_REPOSITORY":"torisKR/tori","GITHUB_REPOSITORY_ID":"1518362903",
            "GITHUB_EVENT_NAME":"workflow_dispatch","GITHUB_REF":"refs/heads/main","GITHUB_SHA":"a"*40,"FIXTURE_SOURCE_COMMIT":"a"*40,
            "RUNNER_OS":"Windows" if target=="windows-x64" else "macOS",
            "RUNNER_ARCH":"X64" if target=="windows-x64" else "ARM64"}


class ContextTests(unittest.TestCase):
    def test_only_main_owned_exact_target_dispatch(self):
        for target in fixture.TARGETS:
            self.assertEqual(fixture.trusted_context(target,context(target)),"a"*40)
        for field,value in (("GITHUB_ACTIONS","false"),("GITHUB_REPOSITORY","other/tori"),("GITHUB_REPOSITORY_ID","1"),
                            ("GITHUB_EVENT_NAME","pull_request_target"),("GITHUB_REF","refs/heads/other"),
                            ("GITHUB_SHA","0"*40),("FIXTURE_SOURCE_COMMIT","c"*40),("RUNNER_ARCH","ARM64"),("RUNNER_OS","Linux")):
            with self.subTest(field=field),self.assertRaises(fixture.Blocked):
                fixture.trusted_context("windows-x64",{**context(),field:value})

    def test_owned_pr_head_not_merge_sha_and_main_push(self):
        repo={"full_name":"torisKR/tori","id":1518362903}
        env={**context(),"GITHUB_EVENT_NAME":"pull_request","GITHUB_REF":"refs/pull/51/merge","FIXTURE_SOURCE_COMMIT":"b"*40}
        event={"action":"synchronize","repository":repo,"pull_request":{"head":{"repo":repo,"sha":"b"*40},
               "base":{"repo":repo,"ref":"main"}}}
        self.assertEqual(fixture.trusted_context("windows-x64",env,event),"b"*40)
        for wrong in ({"full_name":"other/tori","id":1518362903},{"full_name":"torisKR/tori","id":1}):
            bad={**event,"pull_request":{**event["pull_request"],"head":{"repo":wrong,"sha":"b"*40}}}
            with self.assertRaises(fixture.Blocked):fixture.trusted_context("windows-x64",env,bad)
        with self.assertRaises(fixture.Blocked):
            fixture.trusted_context("windows-x64",{**env,"FIXTURE_SOURCE_COMMIT":"a"*40},event)
        push={**context(),"GITHUB_EVENT_NAME":"push"}
        self.assertEqual(fixture.trusted_context("windows-x64",push,{"repository":repo,"ref":"refs/heads/main","after":"a"*40}),"a"*40)
        with self.assertRaises(fixture.Blocked):
            fixture.trusted_context("windows-x64",push,{"repository":repo,"ref":"refs/heads/main","after":"b"*40})

    def test_refusal_before_network_or_native_command(self):
        with patch.dict(os.environ,{},clear=True),patch.object(fixture,"download",side_effect=AssertionError("no network")),patch.object(fixture,"run",side_effect=AssertionError("no tool")),patch("builtins.print") as p:
            self.assertEqual(fixture.main(["--target","windows-x64"]),2)
            self.assertFalse(json.loads(p.call_args.args[0])["release_ready"])

    def test_isolated_child_env_does_not_inherit_credentials_or_node_options(self):
        with tempfile.TemporaryDirectory() as tmp,patch.dict(os.environ,{"GH_TOKEN":"never-pass","NODE_OPTIONS":"--require evil","ANTHROPIC_API_KEY":"never-pass"}):
            e=fixture.isolated_env(Path(tmp),"windows-x64")
            self.assertNotIn("GH_TOKEN",e);self.assertNotIn("NODE_OPTIONS",e);self.assertNotIn("ANTHROPIC_API_KEY",e)
            self.assertTrue(Path(e["HOME"]).is_relative_to(Path(tmp)))
            self.assertTrue(Path(e["TMP"]).is_relative_to(Path(tmp)))


class SourceTests(unittest.TestCase):
    def test_ephemeral_git_checkout_preserves_exact_blob_under_crlf_default(self):
        # Actual Git checkout in an exclusively owned synthetic directory;
        # no global configuration, no remote, and no user worktree changes.
        with tempfile.TemporaryDirectory() as temp:
            root=Path(temp); repo=root/"repo"; repo.mkdir();home=root/"home";home.mkdir()
            base={k:os.environ[k] for k in ("PATH","SystemRoot","PATHEXT","COMSPEC") if k in os.environ}
            base.update(HOME=str(home),USERPROFILE=str(home),GIT_CONFIG_GLOBAL=os.devnull,GIT_CONFIG_NOSYSTEM="1",GIT_OPTIONAL_LOCKS="0")
            def git(*args,env=None):
                return subprocess.check_output(["git","-C",str(repo),*args],env=base if env is None else env,stderr=subprocess.PIPE)
            git("init","-b","main")
            git("config","user.name","Synthetic")
            git("config","user.email","fixture@example.invalid")
            git("config","core.autocrlf","false")
            p=repo/"pinned.txt"; raw=b"exact fixture\nline two\n"; p.write_bytes(raw)
            git("add","pinned.txt");git("commit","-m","fixture")
            self.assertEqual(git("show","HEAD:pinned.txt"),raw)
            git("config","core.autocrlf","true")
            p.unlink();git("checkout","--","pinned.txt")
            self.assertEqual(p.read_bytes(),raw.replace(b"\n",b"\r\n"))
            cfg={**base,"GIT_CONFIG_COUNT":"2","GIT_CONFIG_KEY_0":"core.autocrlf","GIT_CONFIG_VALUE_0":"false",
                 "GIT_CONFIG_KEY_1":"core.eol","GIT_CONFIG_VALUE_1":"lf"}
            p.unlink();git("checkout","--","pinned.txt",env=cfg)
            self.assertEqual(p.read_bytes(),raw)
            self.assertEqual(git("config","--local","--get","core.autocrlf").strip(),b"true")

    def test_owned_source_hashes(self):
        for name,digest in fixture.SOURCE_HASHES.items():
            self.assertEqual(fixture.sha((fixture.FIXTURES/name).read_bytes()),digest)
        self.assertIn("NAPI_MODULE_INIT()", (fixture.FIXTURES/"napi.cc").read_text())
        self.assertIn("NODE_MODULE_INIT()", (fixture.FIXTURES/"v8.cc").read_text())
        smoke=(fixture.FIXTURES/"smoke.cjs").read_text()
        self.assertIn("process.versions.modules, '137'",smoke)
        self.assertIn("process.versions.napi, '10'",smoke)
        self.assertIn("actualAppRuntimeVerified: false, releaseReady: false",smoke)

    def test_reviewed_windows_helper_tamper_refused_before_compile(self):
        with tempfile.TemporaryDirectory() as temp:
            path=Path(temp)/"helper.py"
            path.write_text("raise AssertionError('must never evaluate changed helper')")
            with patch.object(fixture,"LINK_VERIFIER_PATH",path,create=True),patch("builtins.compile",side_effect=AssertionError("changed helper reached compile")):
                with self.assertRaises(fixture.Blocked):
                    fixture.load_reviewed_link_verifier()

    def test_reviewed_windows_helper_exact_source_and_no_import_cache(self):
        self.assertEqual(fixture.sha(fixture.LINK_VERIFIER_PATH.read_bytes()),fixture.LINK_VERIFIER_SHA256)
        helper=fixture.load_reviewed_link_verifier()
        self.assertEqual(helper.__name__,"_tori_reviewed_windows_node_link_input")
        self.assertEqual(helper.NODE_MODULE_ABI,137)
        self.assertTrue(callable(helper.verify))
        with tempfile.TemporaryDirectory() as temp:
            path=Path(temp)/"helper.py"
            path.write_bytes(fixture.LINK_VERIFIER_PATH.read_bytes())
            os.link(path,Path(temp)/"alias.py")
            with patch.object(fixture,"LINK_VERIFIER_PATH",path),patch("builtins.compile",side_effect=AssertionError("linked helper reached compile")):
                with self.assertRaises(fixture.Blocked):
                    fixture.load_reviewed_link_verifier()

    def test_header_boundaries_and_exact_manifest(self):
        self.assertEqual(fixture.relative_header("node-v24.24.0/include/node/node_version.h"),"node_version.h")
        for bad in ("../private.h","x/../private.h","unknown.png","/outside.h","x//a.h"):
            with self.subTest(bad=bad),self.assertRaises(fixture.Blocked):
                fixture.relative_header("node-v24.24.0/include/node/"+bad)
        self.assertIsNone(fixture.relative_header("node-v24.24.0/npm/file.js"))
        with self.assertRaises(fixture.Blocked):
            fixture.manifest_identity(b"unreviewed checksum data")


class ToolPlanTests(unittest.TestCase):
    def test_fixed_target_invocations_and_both_registration_kinds(self):
        for target in fixture.TARGETS:
            for kind in ("napi","v8"):
                with self.subTest(target=target,kind=kind),tempfile.TemporaryDirectory() as tmp:
                    root=Path(tmp);out=root/"out";out.mkdir()
                    records=[]
                    invocations=[]
                    tools={name:root/name for name in ("cl","link","dumpbin","clang++","otool","nm")}
                    symbols=("napi_register_module_v1","node_api_module_get_api_version_v1") if kind=="napi" else ("node_register_module_v137",)
                    def fake(label,argv,env,directory,rec,timeout=120):
                        invocations.append((label,[str(x) for x in argv]))
                        if label=="link-"+kind:(out/(kind+".node")).write_bytes(b"synthetic-only")
                        if label=="inspect-"+kind:return "8664 machine (x64) DLL "+ "\n".join(symbols)
                        if label=="inspect-header-"+kind:return "ARM64 BUNDLE"
                        if label=="inspect-export-"+kind:return "\n".join("_"+s for s in symbols)
                        return ""
                    with patch.object(fixture,"run",side_effect=fake):
                        _,proof=fixture.compile_fixture(target,kind,root/(kind+".cc"),root/"headers",out,root,{},records,tools,
                                                         root/"sdk",root/"node.lib")
                    self.assertEqual(proof["registration_symbols"],list(symbols))
                    argv="\n".join(" ".join(x[1]) for x in invocations)
                    self.assertNotIn("npm",argv);self.assertNotIn("node-gyp",argv)
                    if target=="windows-x64":
                        self.assertIn("/MACHINE:X64",argv);self.assertIn(str(root/"node.lib"),argv)
                        self.assertIn("/std:c++20",argv);self.assertIn("/Zc:__cplusplus",argv)
                    else:
                        self.assertIn("-mmacosx-version-min=13.5",argv);self.assertIn("-bundle -undefined dynamic_lookup",argv)

    def test_workflow_owned_pr_main_read_only_exact_targets(self):
        text=(fixture.FIXTURES.parent.parent/".github/workflows/tori-node-native-abi-fixture.yml").read_text()
        self.assertIn("on:\n  pull_request:",text)
        self.assertIn("  workflow_dispatch:",text)
        self.assertIn("  push:",text)
        self.assertIn("github.event.pull_request.head.repo.full_name == github.repository",text)
        self.assertIn("github.event.pull_request.base.ref == 'main'",text)
        self.assertEqual(text.count("      - 'tools/native-node-abi-fixture/**'"),2)
        self.assertIn("github.ref == 'refs/heads/main'",text)
        self.assertIn("runner: macos-15",text);self.assertIn("runner: windows-2022",text)
        self.assertIn("permissions:\n  contents: read",text)
        for forbidden in ("contents: write","secrets.","upload-artifact","pull_request_target","workflow_run:","macos-14"):
            self.assertNotIn(forbidden,text)
        for line in ("GIT_CONFIG_COUNT: '2'","GIT_CONFIG_KEY_0: core.autocrlf","GIT_CONFIG_VALUE_0: 'false'",
                     "GIT_CONFIG_KEY_1: core.eol","GIT_CONFIG_VALUE_1: lf"):
            self.assertIn(line,text)
            self.assertLess(text.index(line),text.index("uses: actions/checkout@"))
        self.assertIn("persist-credentials: false",text)
        self.assertIn("ref: ${{ github.event_name == 'pull_request' && github.event.pull_request.head.sha || github.sha }}",text)


if __name__=="__main__":
    unittest.main()
