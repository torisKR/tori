"""Offline, synthetic tests for the private Go backend build/stage functions."""
import hashlib
import io
import json
import os
import pathlib
import struct
import subprocess
import tarfile
import tempfile
import unittest
import zlib

import tori_stage_go as stage


def archive(path, entries):
    with tarfile.open(path, "w:gz") as tar:
        for name, kind, payload in entries:
            m = tarfile.TarInfo(name)
            if kind == "file":
                m.size = len(payload)
                m.mode = 0o755
                tar.addfile(m, io.BytesIO(payload))
            elif kind == "dir":
                m.type = tarfile.DIRTYPE
                tar.addfile(m)
            else:
                m.type = tarfile.SYMTYPE
                m.linkname = payload
                tar.addfile(m)
    return hashlib.sha256(path.read_bytes()).hexdigest()


class StageTests(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.root = pathlib.Path(self.tmp.name).resolve()

    def tearDown(self):
        self.tmp.cleanup()

    def test_output_must_be_absent_absolute(self):
        path = self.root / "stage"
        self.assertEqual(stage.new_stage_path(path), path)
        path.mkdir()
        with self.assertRaises(stage.StageError):
            stage.new_stage_path(path)
        with self.assertRaises(stage.StageError):
            stage.new_stage_path(pathlib.Path("relative"))

    def test_absolute_canonical_input_rejects_symlink(self):
        source = self.root / "blob"
        source.write_bytes(b"test")
        alias = self.root / "alias"
        alias.symlink_to(source)
        self.assertEqual(stage.checked_path(source, "file"), source)
        for path in (alias, pathlib.Path("blob"), self.root / "missing"):
            with self.subTest(path=path):
                with self.assertRaises(stage.StageError):
                    stage.checked_path(path, "file")

    def test_versions_and_targets_are_restricted(self):
        self.assertEqual(stage.target_settings("linux-x64"), ("linux", "amd64"))
        self.assertEqual(stage.target_settings("macos-arm64"), ("darwin", "arm64"))
        self.assertEqual(stage.target_settings("windows-x64"), ("windows", "amd64"))
        for target in ("alma-linux-x64", "windows/amd64", "linux-386"):
            with self.assertRaises(stage.StageError):
                stage.target_settings(target)
        self.assertTrue(stage.valid_version("0.1.0-dev"))
        for version in (" 0.1.0", "0.0.0", "1.2.999999", "0.1.0;true", "01.1.0"):
            self.assertFalse(stage.valid_version(version))

    def test_archive_exact_digest_and_safe_extract(self):
        p = self.root / "go.tar.gz"
        d = archive(p, [("go/bin/go", "file", b"approved")])
        out = self.root / "extract"
        out.mkdir()
        stage.extract_toolchain(p, d, out)
        self.assertEqual((out / "go/bin/go").read_bytes(), b"approved")
        rejected = self.root / "reject"
        rejected.mkdir()
        with self.assertRaises(stage.StageError):
            stage.extract_toolchain(p, "0" * 64, rejected)
        self.assertFalse((rejected / "go").exists())

    def test_archive_rejects_unsafe_members(self):
        for n, kind, payload in [
            ("../evil", "file", b"x"), ("go/../evil", "file", b"x"),
            ("elsewhere/bin/go", "file", b"x"), ("go/bin/go", "link", "/etc/passwd"),
            ("go/bin/go\n", "file", b"x"), ("go/bin\\go", "file", b"x"),
        ]:
            with self.subTest(n=n):
                p = self.root / "unsafe.tar.gz"
                d = archive(p, [(n, kind, payload)])
                out = pathlib.Path(tempfile.mkdtemp(dir=self.root))
                with self.assertRaises(stage.StageError):
                    stage.extract_toolchain(p, d, out)
                self.assertFalse((self.root / "evil").exists())

    def test_archive_rejects_duplicate_member(self):
        p = self.root / "dup.tar.gz"
        d = archive(p, [("go/bin/go", "file", b"a"), ("go/bin/go", "file", b"b")])
        out = self.root / "extract"
        out.mkdir()
        with self.assertRaises(stage.StageError):
            stage.extract_toolchain(p, d, out)

    def test_source_snapshot_only_uses_requested_git_blobs(self):
        git = pathlib.Path("/usr/bin/git")
        if not git.is_file():
            self.skipTest("requires explicit /usr/bin/git")
        repo = self.root / "repo"
        repo.mkdir()
        def git_run(*args):
            r = subprocess.run([str(git), "-C", str(repo), *args],
                               check=True, stdout=subprocess.PIPE, stderr=subprocess.PIPE)
            return r.stdout.decode().strip()
        git_run("init", "-q")
        (repo / "server-go").mkdir()
        (repo / "server-go/approved.go").write_bytes(b"approved")
        (repo / "unsupported.txt").write_bytes(b"not approved")
        (repo / "package.json").write_text('{"name":"tori","version":"0.1.0-dev"}')
        git_run("add", ".")
        git_run("-c", "user.name=Fixture", "-c", "user.email=fixture@example.invalid", "commit", "-qm", "approved synthetic")
        commit = git_run("rev-parse", "HEAD")
        # No working-tree materialization, including modified tracked bytes.
        (repo / "server-go/approved.go").write_bytes(b"DIRTY")
        (repo / "server-go/untracked.go").write_bytes(b"UNTRACKED")
        out = self.root / "snapshot"
        out.mkdir()
        proof = stage.snapshot_source(repo, commit, git, out, "0.1.0-dev")
        self.assertEqual((out / "server-go/approved.go").read_bytes(), b"approved")
        self.assertFalse((out / "server-go/untracked.go").exists())
        self.assertFalse((out / "unsupported.txt").exists())
        self.assertEqual(proof["source_commit"], commit)
        with self.assertRaises(stage.StageError):
            stage.snapshot_source(repo, "0" * 40, git, self.root / "bad", "0.1.0-dev")

    def test_snapshot_refuses_modified_tree_object_hash(self):
        git = pathlib.Path("/usr/bin/git")
        if not git.is_file():
            self.skipTest("requires explicit /usr/bin/git")
        repo = self.root / "tree-repo"
        repo.mkdir()
        def cmd(*args, data=None):
            return subprocess.run([str(git), "-C", str(repo), *args], input=data,
                                  check=True, stdout=subprocess.PIPE, stderr=subprocess.PIPE).stdout
        cmd("init", "-q")
        (repo / "server-go").mkdir()
        (repo / "server-go/approved.go").write_bytes(b"approved")
        (repo / "package.json").write_text('{"name":"tori","version":"0.1.0-dev"}')
        cmd("add", ".")
        cmd("-c", "user.name=Fixture", "-c", "user.email=fixture@example.invalid",
            "commit", "-qm", "approved synthetic")
        commit = cmd("rev-parse","HEAD").decode().strip()
        tree = cmd("rev-parse","HEAD:server-go").decode().strip()
        old_blob = cmd("rev-parse","HEAD:server-go/approved.go").decode().strip()
        alternative = cmd("hash-object", "-w", "--stdin", data=b"not approved").decode().strip()
        tree_object = repo / ".git/objects" / tree[:2] / tree[2:]
        raw = zlib.decompress(tree_object.read_bytes())
        self.assertIn(bytes.fromhex(old_blob), raw)
        tree_object.chmod(0o600)
        tree_object.write_bytes(zlib.compress(raw.replace(bytes.fromhex(old_blob), bytes.fromhex(alternative))))
        out = self.root / "tree-snapshot"
        out.mkdir()
        with self.assertRaises(stage.StageError):
            stage.snapshot_source(repo, commit, git, out, "0.1.0-dev")

    def test_git_tree_rejects_unexpected_modes_paths_duplicate(self):
        oid = "a" * 40
        def row(path, mode="100644"):
            return f"{mode} blob {oid}\t{path}".encode() + b"\0"
        for raw in (row("server-go/../bad"), row("other.txt"), row("server-go/link", "120000"),
                    row("server-go/ok") * 2, row("server-go/bad\npath")):
            with self.subTest(raw=raw):
                with self.assertRaises(stage.StageError):
                    stage.parse_git_tree(raw)

    def test_module_hash_matches_go_dirhash_single_file(self):
        self.assertEqual(stage.go_mod_hash(b"module example.invalid/m\n"),
                         "h1:tdYsjCN9z47Gn3J/a4+kRK/zShn6s953tAd94QX5B6c=")
        self.assertNotEqual(stage.go_mod_hash(b"bad"), stage.go_mod_hash(b"other"))

    def test_module_dep_cache_requires_zip_and_pinned_hashes(self):
        src, cache, goroot = [self.root / n for n in ("src", "cache", "goroot")]
        for d in (src, cache, goroot):
            d.mkdir()
        module = "example.invalid/module"
        version = "v1.0.0"
        mdir = cache / (module + "@" + version)
        mdir.mkdir(parents=True)
        meta = cache / "cache/download" / module / "@v"
        meta.mkdir(parents=True)
        modbytes = b"module example.invalid/module\n"
        modsum = stage.go_mod_hash(modbytes)
        checksum = "h1:" + ("A" * 43) + "="
        (meta / (version + ".mod")).write_bytes(modbytes)
        (meta / (version + ".ziphash")).write_text(checksum)
        (src / "go.sum").write_text(f"{module} {version} {checksum}\n{module} {version}/go.mod {modsum}\n")
        p1 = {"Dir": str(src), "Module": {"Path": stage.MODULE, "Main": True}}
        p2 = {"Dir": str(mdir), "Module": {"Path": module, "Version": version, "Dir": str(mdir),
                                               "Sum": checksum, "GoModSum": modsum}}
        raw = (json.dumps(p1) + json.dumps(p2)).encode()
        with self.assertRaises(stage.StageError):
            stage.verified_modules(raw, src, cache, goroot)
        # Presence only: real Go mod verify checks archive/directory bytes.
        (meta / (version + ".zip")).write_bytes(b"synthetic")
        self.assertEqual(stage.verified_modules(raw, src, cache, goroot),
                         [{"path":module,"version":version,"sum":checksum,"go_mod_sum":modsum}])
        (meta / (version + ".ziphash")).write_text("h1:" + ("B" * 43) + "=")
        with self.assertRaises(stage.StageError):
            stage.verified_modules(raw, src, cache, goroot)

    def test_buildinfo_and_header_mismatch_rejected(self):
        sample = """/safe/tori-server: go1.26.0
\tpath\tgithub.com/yetone/alma/server-go/cmd/alma-server
\tmod\tgithub.com/yetone/alma/server-go\t(devel)\t
\tbuild\t-buildmode=exe
\tbuild\t-compiler=gc
\tbuild\t-trimpath=true
\tbuild\tCGO_ENABLED=0
\tbuild\tGOARCH=amd64
\tbuild\tGOOS=linux
"""
        proof = stage.parse_buildinfo(sample, "linux", "amd64")
        self.assertFalse(proof["embedded_version_verified"])
        for bad in [sample.replace("GOARCH=amd64", "GOARCH=arm64"),
                    sample.replace("CGO_ENABLED=0", "CGO_ENABLED=1"),
                    sample.replace("/cmd/alma-server","/cmd/fake"),
                    sample.replace("-trimpath=true","-trimpath=false"),
                    sample.replace("-compiler=gc","-compiler=gccgo")]:
            with self.assertRaises(stage.StageError):
                stage.parse_buildinfo(bad, "linux", "amd64")
        h = bytearray(64)
        h[:6] = b"\x7fELF\x02\x01"
        struct.pack_into("<H", h, 18, 62)
        stage.check_header(bytes(h), "linux", "amd64")
        with self.assertRaises(stage.StageError):
            stage.check_header(bytes(h), "linux", "arm64")

    def test_build_environment_and_parallelism_are_bounded(self):
        env = stage.build_environment(self.root, self.root/"toolchain/go", self.root/"modcache", "linux", "amd64")
        self.assertEqual(env["PATH"], "")
        self.assertEqual(env["CGO_ENABLED"], "0")
        self.assertEqual(env["GOPROXY"], "off")
        self.assertEqual(env.get("GOMAXPROCS"), "2")
        self.assertEqual(env.get("XDG_CONFIG_HOME"), str(self.root/"home/.config"))
        for flags in (stage.list_flags(), stage.build_flags("0.1.0-dev")):
            idx = flags.index("-p")
            self.assertEqual(flags[idx+1], "2")

    def test_manifest_is_never_release_ready(self):
        m = stage.make_manifest("linux-x64", "0.1.0-dev", "a" * 40, "b" * 64, 12)
        self.assertEqual(m["status"], "incomplete")
        self.assertIs(m["release_ready"], False)
        self.assertEqual(m["files"], [{"role":"go-backend","path":"bin/tori-server","sha256":"b"*64,"size":12}])
        self.assertEqual(m["missing"], ["node-runtime","node-server","node-workers","native-dependencies"])
        self.assertEqual(stage.make_manifest("windows-x64", "0.1.0-dev", "a"*40, "b"*64, 12)["files"][0]["path"], "bin/tori-server.exe")
        with self.assertRaises(stage.StageError):
            stage.make_manifest("linux-x64", "0.1.0-dev", "a"*40, "b"*64, 256*1024*1024+1)

if __name__ == "__main__":
    unittest.main()
