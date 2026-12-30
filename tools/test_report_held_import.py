import contextlib
import hashlib
import io
import json
import os
from pathlib import Path
import subprocess
import sys
import tempfile
import time
import shutil
import unittest
from unittest import mock

import report_held_import as audit


def hx(char):
    return char * 40


def make_small():
    held = {"old/a.txt": ("100644", hx("a")),
            "old/b.txt": ("100644", hx("b")),
            "old/c.txt": ("100644", hx("c")),
            "old/alias.txt": ("100644", hx("c"))}
    allowed = {"old/a.txt": ("replacement", "100644", hx("d")),
               "old/b.txt": ("supplement", "100644", hx("b"))}
    tree = {"old/a.txt": ("100644", hx("d")), "old/b.txt": ("100644", hx("b")),
            "new/한글 space.txt": ("100644", hx("e"))}
    return held, allowed, tree


def encoded_tree(tree):
    return b"".join((f"{mode} {'commit' if mode == '160000' else 'tree' if mode == '040000' else 'blob'} {sha}\t"
                      .encode("ascii") + path.encode("utf-8") + b"\0")
                    for path, (mode, sha) in tree.items())


def json_bytes(x):
    return json.dumps(x, ensure_ascii=False, sort_keys=True).encode("utf-8")


def fixture_bundle():
    """Entirely invented metadata, no repository payload, user files or network."""
    rows = [{"path": f"old/fixture-{i:05}.txt", "mode": "100644",
             "sha": audit.blob_id(f"synthetic-origin-{i}".encode()),
             "size": len(f"synthetic-origin-{i}".encode())} for i in range(2809)]
    manifests, parts = {}, []
    for i, part in enumerate(audit.PARTS):
        chunk = rows[i * 500:(i + 1) * 500]
        raw = b"".join(json_bytes(x) + b"\n" for x in chunk)
        manifests["docs/alma-import/" + part] = raw
        parts.append({"path": part, "count": len(chunk),
                      "sha256": hashlib.sha256(raw).hexdigest(), "git_blob": audit.blob_id(raw)})
    receipts = []
    for (path, key), subset in zip(audit.RECEIPTS, (rows[:3], rows[3:76])):
        raw = json_bytes({"commit": audit.PIN, key: subset})
        manifests[path] = raw
        receipts.append({"path": path, "git_blob": audit.blob_id(raw),
                         "count": len(subset)})
    replacements = [
        {"path": row["path"], "mode": "100644", "original_blob": row["sha"],
         "replacement_blob": audit.blob_id(f"synthetic-replacement-{i}".encode()),
         "size": len(f"synthetic-replacement-{i}".encode())} for i, row in enumerate(rows[76:91])
    ]
    policy = {"upstream_commit": audit.PIN, "reviewed_base": hx("f"),
              "held_count": len(rows), "held_manifest_parts": parts,
              "supplement_receipts": receipts, "replacement_exceptions": replacements}
    manifests[audit.POLICY] = json_bytes(policy)
    tree = {p: ("100644", audit.blob_id(raw)) for p, raw in manifests.items()}
    tree.update({r["path"]: ("100644", r["sha"]) for r in rows[:76]})
    tree.update({r["path"]: ("100644", r["replacement_blob"]) for r in replacements})
    tree["new/한글 space.txt"] = ("100644", hx("9"))
    return policy, manifests, tree


class ReportTests(unittest.TestCase):
    def test_synthetic_matrix(self):
        h, a, clean = make_small()
        cases = [
            ("unrelated new file", {}, "clean", 0, 0),
            ("same original path", {"old/c.txt": ("100644", hx("c"))}, "review", 1, 0),
            ("moved original", {"new/copy.txt": ("100644", hx("c"))}, "review", 1, 0),
            ("held changed", {"old/c.txt": ("100644", hx("f"))}, "review", 0, 1),
            ("supplement changed", {"old/b.txt": ("100644", hx("e"))}, "review", 0, 1),
            ("replacement changed", {"old/a.txt": ("100644", hx("e"))}, "review", 0, 1),
            ("replacement wrong mode", {"old/a.txt": ("120000", hx("d"))}, "review", 0, 1),
            ("supplement copied", {"new/b-copy.txt": ("100644", hx("b"))}, "review", 1, 0),
            ("replacement overwritten by original", {"old/a.txt": ("100644", hx("a"))}, "review", 1, 0),
            ("duplicate original hash, one current path", {"new/c.txt": ("100644", hx("c"))}, "review", 1, 0),
            ("unrelated new replacement bytes", {"new/d.txt": ("100644", hx("d"))}, "clean", 0, 0),
            ("mix and count separately", {"new/old.txt": ("100644", hx("a")),
                                          "old/c.txt": ("100644", hx("e"))}, "review", 1, 1),
            ("held file path replaced by directory", {"old/c.txt": ("040000", hx("8"))}, "review", 0, 1),
            ("held directory plus moved original child", {"old/c.txt": ("040000", hx("8")),
                                                      "old/c.txt/child": ("100644", hx("c"))}, "review", 1, 1),
            ("unrelated directory", {"new/dir": ("040000", hx("8"))}, "clean", 0, 0),
        ]
        for name, diff, status, old_count, path_count in cases:
            with self.subTest(name=name):
                tree = clean | diff
                got = audit.report(tree, h, a)
                self.assertEqual(got["status"], status)
                self.assertEqual(got["counts"]["held_original_blob"], old_count)
                self.assertEqual(got["counts"]["held_path_unreviewed"], path_count)
                self.assertEqual(got["counts"]["tracked_entries"], sum(m != "040000" for m, _ in tree.values()))
                self.assertEqual(got, audit.report(dict(reversed(list(tree.items()))), h, a))
        missing = audit.report({"new/a": clean["new/한글 space.txt"]}, h, a)
        self.assertEqual(missing["status"], "clean")
        self.assertEqual(missing["counts"]["exceptions_not_exactly_present"], 2)
        self.assertEqual(missing["counts"]["absent_held_paths"], 4)

    def test_nul_tree_valid_unicode_and_newline(self):
        tree = {"new/한글 name\nwith-tab\t.txt": ("100644", hx("7")),
                "new/submodule": ("160000", hx("8")), "new/dir": ("040000", hx("9"))}
        self.assertEqual(audit.parse_tree(encoded_tree(tree)), tree)

    def test_bad_or_incomplete_tree(self):
        good = encoded_tree({"safe.txt": ("100644", hx("1"))})
        for raw in (good[:-1], good + good, good.replace(b"100644", b"999999"),
                    good.replace(b"1111111111111111111111111111111111111111", b"short"),
                    good.replace(b"safe.txt", b"../outside"),
                    good.replace(b"blob", b"tree"), good.replace(b"100644", b"040000")):
            with self.subTest(raw=raw):
                with self.assertRaises(audit.Incomplete):
                    audit.parse_tree(raw)

    def test_policy_typed_and_digest_checked(self):
        policy, files, tree = fixture_bundle()
        held, exceptions = audit.load_policy(lambda path, _: files[path], policy)
        self.assertEqual(len(held), 2809)
        self.assertEqual(len(exceptions), 91)
        self.assertEqual(audit.report(tree, held, exceptions)["status"], "clean")
        part = "docs/alma-import/held-00.jsonl"
        receipt = audit.RECEIPTS[0][0]
        for changed in ({**files, part: files[part] + b"\n"},
                        {**files, receipt: files[receipt] + b" "}):
            with self.assertRaises(audit.Incomplete):
                audit.load_policy(lambda path, _: changed[path], policy)
        wrong = {**policy, "held_count": 2808}
        with self.assertRaises(audit.Incomplete):
            audit.load_policy(lambda path, _: files[path], wrong)
        row = policy["replacement_exceptions"][0]
        bad = {**row, "replacement_blob": row["original_blob"]}
        with self.assertRaises(audit.Incomplete):
            audit.load_policy(lambda path, _: files[path], policy | {
                "replacement_exceptions": [bad, *policy["replacement_exceptions"][1:]]})
        with self.assertRaises(audit.Incomplete):
            audit.object_json(b'{"a":1,"a":2}')

    def test_run_head_only_fixed_receipts_not_payload(self):
        policy, files, tree = fixture_bundle()
        expected = hx("f")
        seen = []
        def git(*args):
            seen.append(args)
            if args == ("rev-parse", "--verify", "HEAD^{commit}"):
                return (expected + "\n").encode()
            if args == ("ls-tree", "-r", "-t", "-z", "--full-tree", expected):
                return encoded_tree(tree)
            self.assertEqual(args[:2], ("cat-file", "blob"))
            self.assertTrue(args[2].startswith(expected + ":"))
            path = args[2].split(":", 1)[1]
            self.assertIn(path, files)
            return files[path]
        result = audit.run_head(expected, git, policy_blob=audit.blob_id(files[audit.POLICY]))
        self.assertEqual(result["status"], "clean")
        self.assertEqual(result["counts"]["matched_supplements"], 76)
        self.assertEqual(result["counts"]["matched_replacements"], 15)
        self.assertEqual(set(a[2].split(":", 1)[1] for a in seen if a[:2] == ("cat-file", "blob")), set(files))
        with self.assertRaisesRegex(audit.Incomplete, "head_mismatch"):
            audit.run_head(hx("0"), git, policy_blob=audit.blob_id(files[audit.POLICY]))

    def test_changed_fixed_manifest_stops_before_reading_it(self):
        policy, files, tree = fixture_bundle()
        expected = hx("f")
        part = "docs/alma-import/held-00.jsonl"
        for target in (audit.POLICY, part, audit.RECEIPTS[0][0]):
            with self.subTest(target=target):
                changed = tree | {target: ("100644", hx("9"))}
                calls = []
                def git(*args):
                    calls.append(args)
                    if args[0] == "rev-parse":
                        return (expected + "\n").encode()
                    if args[0] == "ls-tree":
                        return encoded_tree(changed)
                    self.assertEqual(args[:2], ("cat-file", "blob"))
                    return files[args[2].split(":", 1)[1]]
                with self.assertRaisesRegex(audit.Incomplete, "manifest_tree_mismatch"):
                    audit.run_head(expected, git, policy_blob=audit.blob_id(files[audit.POLICY]))
                self.assertNotIn(("cat-file", "blob", f"{expected}:{target}"), calls)

    def test_main_reports_counts_not_paths(self):
        for status, rc in (("clean", 0), ("review", 0)):
            with self.subTest(status=status), mock.patch.object(
                    audit, "run_head", return_value={"status": status, "counts": {"held_paths": 2}}):
                out = io.StringIO()
                with contextlib.redirect_stdout(out):
                    actual = audit.main(["--head", hx("1")])
                self.assertEqual(actual, rc)
                self.assertEqual(json.loads(out.getvalue()), {"status": status, "counts": {"held_paths": 2}})
        with mock.patch.object(audit, "run_head", side_effect=audit.Incomplete("head_mismatch")):
            out = io.StringIO()
            with contextlib.redirect_stdout(out):
                actual = audit.main(["--head", hx("1")])
            self.assertEqual(actual, 2)
            self.assertEqual(json.loads(out.getvalue()), {"status": "incomplete", "reason": "head_mismatch"})

    @unittest.skipUnless(os.name == "posix", "POSIX metadata subprocess is supported")
    def test_git_read_commands_no_inherited_config_or_network(self):
        with mock.patch.dict(os.environ, {"GIT_DIR": "/unrelated", "GIT_CONFIG_COUNT": "1",
                "GIT_CONFIG_KEY_0": "a", "GIT_CONFIG_VALUE_0": "b"}, clear=False):
            with mock.patch.object(audit, "bounded_output", return_value=b"ok") as run:
                self.assertEqual(audit.local_git(Path("/synthetic"), "ls-tree", "-r", "-t", "-z",
                                                "--full-tree", hx("1")), b"ok")
                args, _ = run.call_args
                self.assertEqual(args[0][:3], ["git", "-C", "/synthetic"])
                env = args[1]
                self.assertNotIn("GIT_DIR", env)
                self.assertNotIn("GIT_CONFIG_COUNT", env)
                self.assertEqual(env["GIT_NO_LAZY_FETCH"], "1")
                self.assertEqual(env["GIT_ALLOW_PROTOCOL"], "")
                self.assertEqual(env["GIT_CONFIG_GLOBAL"], os.devnull)

    def test_non_posix_git_stops_before_subprocess(self):
        root = Path("/synthetic")
        with mock.patch.object(audit.os, "name", "nt"), mock.patch.object(audit, "bounded_output") as run:
            with self.assertRaisesRegex(audit.Incomplete, "platform_unverified"):
                audit.local_git(root, "ls-tree")
            run.assert_not_called()

    @unittest.skipUnless(os.name == "posix" and shutil.which("git"), "POSIX Git required")
    def test_real_git_directory_at_held_file_path(self):
        policy, manifests, _ = fixture_bundle()
        env = dict(PATH=os.environ.get("PATH", ""), LC_ALL="C",
                   GIT_CONFIG_NOSYSTEM="1", GIT_CONFIG_GLOBAL=os.devnull,
                   GIT_NO_REPLACE_OBJECTS="1", GIT_NO_LAZY_FETCH="1",
                   GIT_ALLOW_PROTOCOL="", GIT_PROTOCOL_FROM_USER="0",
                   GIT_TERMINAL_PROMPT="0")
        if "SystemRoot" in os.environ:
            env["SystemRoot"] = os.environ["SystemRoot"]
        with tempfile.TemporaryDirectory(prefix="tori-held-synthetic-") as tmp:
            root = Path(tmp)
            def git(*args):
                p = subprocess.run(
                    ["git", "-C", tmp, "-c", "user.name=Fixture",
                     "-c", "user.email=fixture@example.invalid",
                     "-c", "commit.gpgsign=false", "-c", "core.hooksPath=" + os.devnull,
                     *args],
                    env=env, stdin=subprocess.DEVNULL, stdout=subprocess.PIPE,
                    stderr=subprocess.DEVNULL, check=True)
                return p.stdout
            def put(path, raw):
                f = root / path
                f.parent.mkdir(parents=True, exist_ok=True)
                f.write_bytes(raw)
            git("init", "--quiet", "--template=", "--object-format=sha1")
            for path, raw in manifests.items():
                put(path, raw)
            for i in range(76):
                put(f"old/fixture-{i:05}.txt", f"synthetic-origin-{i}".encode())
            for i in range(76, 91):
                put(f"old/fixture-{i:05}.txt", f"synthetic-replacement-{i-76}".encode())
            git("add", "--", ".")
            git("commit", "--quiet", "-m", "synthetic fixture")
            policy_blob = audit.blob_id(manifests[audit.POLICY])
            def check():
                head = git("rev-parse", "HEAD").decode().strip()
                return audit.run_head(head, lambda *a: audit.local_git(root, *a),
                                      policy_blob=policy_blob)
            before = check()
            self.assertEqual(before["status"], "clean")
            self.assertEqual(before["counts"]["matched_supplements"], 76)
            self.assertEqual(before["counts"]["matched_replacements"], 15)
            leaves = before["counts"]["tracked_entries"]

            # A complete NUL prefix can look clean while a late original blob
            # alias makes the real Git tree need review. Faults after that
            # prefix must not become a successful metadata read.
            late = "zz-late-original-alias.txt"
            put(late, b"synthetic-origin-93")
            git("add", "--", ".")
            git("commit", "--quiet", "-m", "synthetic late alias")
            actual = check()
            self.assertEqual(actual["status"], "review")
            self.assertEqual(actual["counts"]["held_original_blob"], 1)
            head = git("rev-parse", "HEAD").decode().strip()
            full = git("ls-tree", "-r", "-t", "-z", "--full-tree", head)
            prefix = b"".join(row + b"\0" for row in full.split(b"\0")[:-1]
                              if not row.endswith(b"\t" + late.encode("ascii")))
            self.assertTrue(full.startswith(prefix))
            self.assertLess(len(prefix), len(full))
            held, exceptions = audit.load_policy(lambda path, _: manifests[path], policy)
            self.assertEqual(audit.report(audit.parse_tree(prefix), held, exceptions)["status"], "clean")
            self.assertEqual(audit.report(audit.parse_tree(full), held, exceptions)["status"], "review")

            original_popen = subprocess.Popen
            for fault in (MemoryError, RuntimeError, SystemExit):
                with self.subTest(reader_fault=fault.__name__):
                    processes = []
                    class FaultAfterPrefix:
                        def __init__(self, pipe):
                            self.pipe, self.left = pipe, len(prefix)
                        def read(self, n):
                            if not self.left:
                                raise fault("invented reader fault")
                            chunk = self.pipe.read(min(n, self.left))
                            self.left -= len(chunk)
                            return chunk
                        def close(self):
                            self.pipe.close()
                        @property
                        def closed(self):
                            return self.pipe.closed
                    def launch(*args, **kwargs):
                        p = original_popen(*args, **kwargs)
                        p.stdout = FaultAfterPrefix(p.stdout)
                        processes.append(p)
                        return p
                    with mock.patch.object(audit.subprocess, "Popen", side_effect=launch), \
                            mock.patch.object(audit.threading, "excepthook") as hook:
                        with self.assertRaisesRegex(audit.Incomplete, "git_metadata_unavailable"):
                            audit.bounded_output(
                                ["git", "-C", tmp, "ls-tree", "-r", "-t", "-z", "--full-tree", head], env)
                        hook.assert_not_called()
                    self.assertEqual(len(processes), 1)
                    self.assertEqual(processes[0].stdout.left, 0)
                    self.assertIsNotNone(processes[0].poll())
                    self.assertTrue(processes[0].stdout.closed)
            git("rm", "--", late)

            # Original held path used as directory, with exact invented original
            # blob moved to a child. Also a directory with benign new bytes.
            put("old/fixture-00091.txt/child.txt", b"synthetic-origin-91")
            put("old/fixture-00092.txt/child.txt", b"new invented child")
            git("add", "--", ".")
            git("commit", "--quiet", "-m", "synthetic directories")
            after = check()
            self.assertEqual(after["status"], "review")
            self.assertEqual(after["counts"]["held_path_unreviewed"], 2)
            self.assertEqual(after["counts"]["held_original_blob"], 1)
            self.assertEqual(after["counts"]["tracked_entries"], leaves + 2)
            self.assertGreaterEqual(after["counts"]["tracked_directories"],
                                    before["counts"]["tracked_directories"] + 2)
            self.assertEqual(after["counts"]["matched_supplements"], 76)
            self.assertEqual(after["counts"]["matched_replacements"], 15)

    @unittest.skipUnless(os.name == "posix", "POSIX bounded subprocess verified")
    def test_main_interruption_still_propagates_and_reaps(self):
        original = subprocess.Popen
        need = audit.need
        processes = []
        def launch(*args, **kwargs):
            p = original(*args, **kwargs)
            processes.append(p)
            return p
        def interrupt(ok, code):
            if code == "git_metadata_timeout":
                raise KeyboardInterrupt
            return need(ok, code)
        with mock.patch.object(audit.subprocess, "Popen", side_effect=launch), \
                mock.patch.object(audit, "need", side_effect=interrupt):
            with self.assertRaises(KeyboardInterrupt):
                audit.bounded_output(
                    [sys.executable, "-B", "-c", "import os,time; os.close(1); time.sleep(5)"],
                    {}, timeout=2)
        self.assertEqual(len(processes), 1)
        self.assertIsNotNone(processes[0].poll())
        self.assertTrue(processes[0].stdout.closed)
        with mock.patch.object(audit, "run_head", side_effect=KeyboardInterrupt):
            with self.assertRaises(KeyboardInterrupt):
                audit.main(["--head", hx("1")])

    @unittest.skipUnless(os.name == "posix", "POSIX bounded subprocess verified")
    def test_stdout_close_failure_is_structured_after_reaping(self):
        original = subprocess.Popen
        processes = []
        class CloseFault:
            def __init__(self, pipe):
                self.pipe = pipe
            def read(self, n):
                return self.pipe.read(n)
            def close(self):
                self.pipe.close()
                raise OSError("invented close fault")
            @property
            def closed(self):
                return self.pipe.closed
        def launch(*args, **kwargs):
            p = original(*args, **kwargs)
            p.stdout = CloseFault(p.stdout)
            processes.append(p)
            return p
        with mock.patch.object(audit.subprocess, "Popen", side_effect=launch):
            with self.assertRaisesRegex(audit.Incomplete, "git_cleanup_failed"):
                audit.bounded_output([sys.executable, "-B", "-c", "print('synthetic')"],
                                     {}, timeout=2)
        self.assertEqual(len(processes), 1)
        self.assertIsNotNone(processes[0].poll())
        self.assertTrue(processes[0].stdout.closed)

    @unittest.skipUnless(os.name == "posix", "POSIX bounded subprocess verified")
    def test_real_bounded_output_exact_cap_oversize_timeout_and_cleanup(self):
        env = {k: os.environ[k] for k in ("PATH", "SystemRoot", "PATHEXT")
               if k in os.environ}
        original = subprocess.Popen
        processes = []
        def launch(*args, **kwargs):
            self.assertEqual(kwargs["stderr"], subprocess.DEVNULL)
            self.assertEqual(kwargs["stdin"], subprocess.DEVNULL)
            self.assertEqual(kwargs["bufsize"], 0)
            p = original(*args, **kwargs)
            processes.append(p)
            return p
        def run(code, limit=1024, timeout=2):
            return audit.bounded_output([sys.executable, "-B", "-c", code],
                                        env, max_bytes=limit, timeout=timeout)
        with mock.patch.object(audit.subprocess, "Popen", side_effect=launch):
            self.assertEqual(run("import sys; sys.stderr.write('synthetic stderr'); "
                                 "sys.stdout.buffer.write(b'x'*1024)"), b"x"*1024)
            start = time.monotonic()
            with self.assertRaisesRegex(audit.Incomplete, "git_metadata_too_large"):
                run("import sys; sys.stderr.write('synthetic stderr'); "
                    "sys.stdout.buffer.write(b'x'*131072); sys.stdout.flush(); "
                    "__import__('time').sleep(5)")
            self.assertLess(time.monotonic() - start, 3.0)
            start = time.monotonic()
            with self.assertRaisesRegex(audit.Incomplete, "git_metadata_timeout"):
                run("import time; time.sleep(5)", timeout=0.15)
            self.assertLess(time.monotonic() - start, 3.0)
            start = time.monotonic()
            with self.assertRaisesRegex(audit.Incomplete, "git_metadata_timeout"):
                run("import os,time; os.close(1); time.sleep(5)", timeout=0.15)
            self.assertLess(time.monotonic() - start, 3.0)
            with self.assertRaisesRegex(audit.Incomplete, "git_metadata_unavailable"):
                run("import sys; sys.stderr.write('synthetic stderr'); sys.exit(9)")
        self.assertEqual(len(processes), 5)
        for process in processes:
            self.assertIsNotNone(process.poll())
            self.assertTrue(process.stdout.closed)


if __name__ == "__main__":
    unittest.main()
