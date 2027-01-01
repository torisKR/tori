"""Offline synthetic tests. No live release, installer, credential or signer."""
import copy
import json
import os
from pathlib import Path
import subprocess
import tempfile
import unittest
from unittest.mock import Mock, patch

import tori_native_cd as cd
import tori_release_gate as gate


REPO = {"full_name": cd.REPO, "id": cd.REPO_ID}
SHA = "a" * 40
ENV = {"event_name": "workflow_run", "repository": cd.REPO, "repo_id": str(cd.REPO_ID), "build_run_id": "990"}
HELD = {"status": "clean", "counts": {"held_original_blob": 0, "held_path_unreviewed": 0,
        "exceptions_not_exactly_present": 0, "held_paths": 2809, "matched_supplements": 76,
        "matched_replacements": 15, "occupied_held_paths": 91, "absent_held_paths": 2718}}


def event(sha=SHA):
    return {"action": "completed", "repository": dict(REPO), "workflow_run": {
        "id": 700, "run_attempt": 2, "run_number": 190, "head_repository": dict(REPO),
        "head_sha": sha, "head_branch": "main", "event": "push", "path": ".github/workflows/check.yml",
        "status": "completed", "conclusion": "success"}}


def request(sha=SHA, version="0.1.0-dev"):
    return {**cd.event_intent(event(sha), **ENV), **cd.version_policy(version, sha), "source_tree": "9" * 40}


def jobs(sha=SHA):
    return {"total_count": len(gate.REQUIRED_JOBS), "jobs": [
        {"name": name, "run_id": 700, "run_attempt": 2, "head_sha": sha, "status": "completed",
         "conclusion": "success", "steps": [{"name": step, "status": "completed", "conclusion": "success"}
                                         for step in sorted(steps)]}
        for name, steps in gate.REQUIRED_JOBS.items()]}


class IntentTests(unittest.TestCase):
    def test_valid_event_and_preview_policy(self):
        x = request()
        self.assertEqual((x["channel"], x["tag"], x["release_sequence"], x["source_ci_run_attempt"]),
                         ("preview", "v0.1.0-preview.g" + SHA, "190", 2))
        self.assertEqual(cd.target_filename(x, "macos-arm64"), "Tori-0.1.0-preview.g" + SHA + "-macos-arm64.dmg")
        self.assertEqual(cd.target_filename(x, "windows-x64"), "Tori-0.1.0-preview.g" + SHA + "-windows-x64.exe")

    def test_stable_and_unique_preview_versions(self):
        self.assertEqual(cd.version_policy("1.2.3", SHA)["tag"], "v1.2.3")
        self.assertNotEqual(request()["tag"], request("b" * 40)["tag"])
        for version in ("0.0.0", "01.2.3", "1.2.3-preview", "1.2.3\n", "1.2.3+local", "1.65536.0", "1.2.3-dev;echo", None):
            with self.subTest(version=version), self.assertRaises(gate.Blocked):
                cd.version_policy(version, SHA)

    def test_event_ownership_and_push_binding(self):
        for field, value in (("head_repository", {"full_name": cd.REPO, "id": 5}), ("event", "pull_request"),
                             ("head_branch", "feature"), ("path", ".github/workflows/other.yml"),
                             ("conclusion", "failure"), ("status", "in_progress"), ("head_sha", "0" * 40),
                             ("head_sha", "A" * 40), ("run_number", True), ("id", 0), ("run_attempt", "2")):
            with self.subTest(field=field, value=value), self.assertRaises(gate.Blocked):
                payload = event()
                payload["workflow_run"][field] = value
                cd.event_intent(payload, **ENV)
        for x in ({"event_name": "push"}, {"repository": "fork/tori"}, {"repo_id": "123"}, {"build_run_id": "1\n"}):
            with self.subTest(x=x), self.assertRaises(gate.Blocked):
                cd.event_intent(event(), **{**ENV, **x})
        for x in ({"action": "requested"}, {"repository": {"full_name": cd.REPO, "id": 7}}):
            with self.subTest(x=x), self.assertRaises(gate.Blocked):
                cd.event_intent({**event(), **x}, **ENV)

    def test_api_run_attempt_sequence_and_steps_binding(self):
        x = request()
        run = event()["workflow_run"]
        cd.check_source_ci(x, run, jobs())
        for field, value in (("run_attempt", 3), ("run_number", 191), ("head_sha", "b" * 40), ("head_repository", {"full_name": cd.REPO, "id": 4})):
            with self.subTest(field=field), self.assertRaises(gate.Blocked):
                cd.check_source_ci(x, {**run, field: value}, jobs())
        bad = jobs()
        bad["jobs"][0]["steps"][0]["conclusion"] = "skipped"
        with self.assertRaises(gate.Blocked):
            cd.check_source_ci(x, run, bad)


class GitAndHardGateTests(unittest.TestCase):
    def make_repo(self, root, version="0.1.0-dev"):
        def git(*args):
            return subprocess.check_output(["git", "-C", str(root), *args], text=True, stderr=subprocess.DEVNULL,
                                           env={"PATH": os.environ["PATH"], "HOME": str(root),
                                                "GIT_CONFIG_GLOBAL": os.devnull, "GIT_CONFIG_NOSYSTEM": "1"}).strip()
        git("init", "-b", "main")
        git("config", "user.email", "fixture@example.invalid")
        git("config", "user.name", "Fixture")
        (root / "package.json").write_text(json.dumps({"name": "tori", "version": version}))
        git("add", "package.json")
        git("commit", "-m", "fixture")
        sha = git("rev-parse", "HEAD")
        git("update-ref", "refs/remotes/origin/main", sha)
        return git, cd.event_intent(event(sha), **ENV)

    def test_exact_head_tree_version_and_tag(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            git, intent = self.make_repo(root)
            x = cd.checkout_intent(root, intent)
            self.assertEqual(x["source_tree"], git("rev-parse", "HEAD^{tree}"))
            self.assertEqual(x["tag"], "v0.1.0-preview.g" + intent["source_commit"])
            git("tag", x["tag"])
            self.assertEqual(x, cd.checkout_intent(root, intent))

    def test_dirty_stale_main_and_conflicting_stable_tag(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            git, intent = self.make_repo(root, "1.2.3")
            (root / "untracked").write_text("fixture")
            with self.assertRaisesRegex(gate.Blocked, "not clean"):
                cd.checkout_intent(root, intent)
            (root / "untracked").unlink()
            git("commit", "--allow-empty", "-m", "other")
            git("tag", "v1.2.3")
            git("update-ref", "refs/remotes/origin/main", git("rev-parse", "HEAD"))
            git("checkout", "--detach", intent["source_commit"])
            with self.assertRaisesRegex(gate.Blocked, "current main"):
                cd.checkout_intent(root, intent)
            git("update-ref", "refs/remotes/origin/main", intent["source_commit"])
            with self.assertRaisesRegex(gate.Blocked, "immutable release tag"):
                cd.checkout_intent(root, intent)

    def test_preflight_remains_blocked_and_downstream_never_called(self):
        x = request()
        result = cd.preflight(x, event()["workflow_run"], jobs(), HELD)
        self.assertEqual(result["status"], "native-cd-blocked")
        self.assertIs(result["native_gate_ready"], False)
        self.assertIs(result["native_admitted"], False)
        with patch.object(cd, "json_command", side_effect=AssertionError("must not invoke recipe/verifier")), patch.object(cd, "GitHubTransport", side_effect=AssertionError("must not use token/transport")):
            with patch.dict(os.environ, {"TORI_RELEASE_READY": "1", "GH_TOKEN": "synthetic-never-used"}):
                for action in (lambda: cd.require_admission(x), lambda: cd.build_target(x, "macos-arm64", Path("/not-used")),
                               lambda: cd.publish_candidates(x, Path("/not-used"))):
                    with self.assertRaisesRegex(gate.Blocked, "native release remains unavailable"):
                        action()

    def test_mocked_future_hard_gate_is_not_sufficient(self):
        x = request()
        with patch.object(gate, "require_reviewed_native_pipeline", return_value=None):
            with patch.object(cd, "json_command", return_value={"status": "ready"}):
                with self.assertRaisesRegex(gate.Blocked, "recipe"):
                    cd.require_admission(x)
            fake_recipe = {"status": "ready", "native_recipe_ready": True, "targets": list(cd.TARGETS)}
            with patch.object(cd, "json_command", side_effect=[fake_recipe, {"status": "ready", "candidate_verification_ready": True}]):
                with self.assertRaisesRegex(gate.Blocked, "manifest"):
                    cd.require_admission(x)

    def test_actual_cli_with_exact_synthetic_git_and_all_receipts_never_builds(self):
        with tempfile.TemporaryDirectory() as tmp:
            base = Path(tmp)
            root = base / "source"
            root.mkdir()
            git, _ = self.make_repo(root)
            (root / "scripts").mkdir()
            for module in (cd, gate):
                (root / "scripts" / Path(module.__file__).name).write_bytes(Path(module.__file__).read_bytes())
            git("add", "scripts")
            git("commit", "-m", "fixture CLI")
            sha = git("rev-parse", "HEAD")
            git("update-ref", "refs/remotes/origin/main", sha)
            payloads = {"event": event(sha), "run": event(sha)["workflow_run"], "jobs": jobs(sha), "held": HELD}
            for name, payload in payloads.items():
                (base / name).write_text(json.dumps(payload))
            env = {"PATH": os.environ["PATH"], "HOME": str(base), "GITHUB_EVENT_NAME": "workflow_run",
                   "GITHUB_REPOSITORY": cd.REPO, "GITHUB_REPOSITORY_ID": str(cd.REPO_ID), "GITHUB_RUN_ID": "990",
                   "TORI_RELEASE_READY": "1", "PYTHONDONTWRITEBYTECODE": "1"}
            cmd = [os.sys.executable, "-B", str(root / "scripts/tori_native_cd.py")]
            def call(action, *extra):
                return subprocess.run([*cmd, action, "--event", str(base / "event"), *extra],
                                      cwd=root, env=env, capture_output=True, check=False)
            r = call("preflight", "--run", str(base / "run"), "--jobs", str(base / "jobs"),
                     "--held", str(base / "held"), "--github-output", str(base / "outputs"))
            self.assertEqual(r.returncode, 0, r.stderr)
            self.assertIn("native_gate_ready=false", (base / "outputs").read_text())
            self.assertFalse(json.loads(r.stdout)["release_ready"])
            for action, extra in (("readiness", []), ("build", ["--target", "windows-x64", "--output", str(base / "absent")]),
                                  ("publish", ["--candidate-root", str(base / "absent")])):
                r = call(action, *extra)
                self.assertEqual(r.returncode, 2, r.stderr)
                self.assertFalse(json.loads(r.stdout)["release_ready"])
            self.assertFalse((base / "absent").exists())


class FakeTransport:
    """Private in-memory metadata only; tiny fixture bytes, not installers."""
    def __init__(self, intent):
        self.intent = intent
        self.log = []
        self.assets = []
        self.drift_at_publish = False
        self.bad_asset_digest = False
        self.release_exists = False
        self.published = False
        self.ci_drift = None
        self.version_conflict = False

    def current_main(self):
        self.log.append("main")
        return "b" * 40 if self.drift_at_publish and self.log.count("main") > 1 else self.intent["source_commit"]

    def verify_source_ci(self, req):
        self.log.append("verify-ci")
        if self.ci_drift == self.log.count("verify-ci"):
            raise gate.Blocked("source CI changed")

    def check_release_inventory(self, req, own_draft_id=None):
        self.log.append("inventory")
        if self.version_conflict:
            raise gate.Blocked("stable version conflict")

    def create_or_verify_tag(self, req):
        self.log.append("tag")
        if self.release_exists:
            raise gate.Blocked("existing release")

    def verify_tag(self, req):
        self.log.append("verify-tag")

    def record(self):
        return {"id": 91, "tag_name": self.intent["tag"], "target_commitish": self.intent["source_commit"],
                "draft": not self.published, "prerelease": self.intent["channel"] == "preview", "assets": copy.deepcopy(self.assets)}

    def create_draft(self, req):
        self.log.append("draft")
        return self.record()

    def upload(self, rid, path):
        assert rid == 91
        self.log.append("upload:" + path.name)
        row = cd.file_digest(path)
        self.assets.append({"id": len(self.assets) + 100, "name": path.name, "state": "uploaded",
                            "size": row["size_bytes"], "digest": "sha256:" + ("0" * 64 if self.bad_asset_digest else row["sha256"]),
                            "browser_download_url": cd.expected_asset_urls(self.intent, path.name)})

    def release(self, rid):
        assert rid == 91
        self.log.append("get")
        return self.record()

    def publish(self, rid, req):
        assert rid == 91
        self.log.append("publish")
        self.published = True
        return self.record()


class PromotionTests(unittest.TestCase):
    def make_fixture(self, root):
        x = request()
        paths = [root / cd.target_filename(x, t) for t in cd.TARGETS]
        for i, path in enumerate(paths):
            path.write_text("synthetic inert fixture " + str(i))
        manifest = root / cd.MANIFEST
        manifest.write_text("synthetic manifest bytes; no production signature")
        return x, paths, manifest

    def test_order_and_exact_draft_id_in_isolated_transport(self):
        with tempfile.TemporaryDirectory() as tmp:
            x, paths, manifest = self.make_fixture(Path(tmp))
            t = FakeTransport(x)
            def sign(req, release_id, rows, draft):
                self.assertEqual(release_id, 91)
                self.assertEqual({r["filename"] for r in rows}, {p.name for p in paths})
                self.assertTrue(draft["draft"])
                t.log.append("sign")
                return manifest
            def verify(req, path, release, published):
                self.assertEqual(path, manifest)
                self.assertEqual(release["draft"], not published)
                self.assertEqual(len(release["assets"]), 3)
                t.log.append("verify-published" if published else "verify-draft")
            # The direct orchestration helper is transport sequencing only.
            # Its fake return is not production authority or an installer.
            out = cd.promote(x, paths, {p.name: cd.file_digest(p) for p in paths}, t, sign, verify)
            self.assertTrue(out["release_ready"])
            self.assertEqual(t.log, ["verify-ci", "main", "tag", "draft", *["upload:" + p.name for p in paths], "get",
                            "sign", "upload:" + cd.MANIFEST, "get", "verify-draft", "verify-ci", "inventory", "main", "verify-tag", "publish", "verify-published"])

    def test_publish_refused_when_drift_digest_existing_or_verifier_fails(self):
        for failure in ("drift", "digest", "existing", "verify"):
            with self.subTest(failure=failure), tempfile.TemporaryDirectory() as tmp:
                x, paths, manifest = self.make_fixture(Path(tmp))
                t = FakeTransport(x)
                t.drift_at_publish = failure == "drift"
                t.bad_asset_digest = failure == "digest"
                t.release_exists = failure == "existing"
                def verify(*_):
                    if failure == "verify":
                        raise gate.Blocked("synthetic verifier failed")
                with self.assertRaises(gate.Blocked):
                    cd.promote(x, paths, {p.name: cd.file_digest(p) for p in paths}, t, lambda *_: manifest, verify)
                self.assertFalse(t.published)

    def test_absent_extra_or_linked_candidate_refused_before_transport(self):
        with tempfile.TemporaryDirectory() as tmp:
            x, paths, manifest = self.make_fixture(Path(tmp))
            for candidates in (paths[:1], [*paths, manifest], [paths[0], paths[0]]):
                t = FakeTransport(x)
                with self.assertRaises(gate.Blocked):
                    cd.promote(x, candidates, {}, t, lambda *_: manifest, lambda *_: None)
                self.assertEqual(t.log, [])
            alias = Path(tmp) / "alias"
            os.link(paths[0], alias)
            t = FakeTransport(x)
            with self.assertRaisesRegex(gate.Blocked, "linked"):
                cd.promote(x, paths, {}, t, lambda *_: manifest, lambda *_: None)
            self.assertEqual(t.log, [])

    def test_bytes_changed_after_independent_candidate_hash(self):
        with tempfile.TemporaryDirectory() as tmp:
            x, paths, manifest = self.make_fixture(Path(tmp))
            verified = {p.name: cd.file_digest(p) for p in paths}
            paths[0].write_text("different inert bytes")
            t = FakeTransport(x)
            with self.assertRaisesRegex(gate.Blocked, "candidate bytes differ"):
                cd.promote(x, paths, verified, t, lambda *_: manifest, lambda *_: None)
            self.assertEqual(t.log, [])

    def test_release_metadata_rejects_wrong_digest_size_name_url_state_id(self):
        with tempfile.TemporaryDirectory() as tmp:
            x, paths, _ = self.make_fixture(Path(tmp))
            t = FakeTransport(x)
            for p in paths:
                t.upload(91, p)
            want = {p.name: cd.file_digest(p) for p in paths}
            cd.verify_uploaded_assets(x, t.record(), want)
            for key, value in (("digest", None), ("size", 0), ("name", "source.zip"),
                               ("browser_download_url", "https://evil.invalid"), ("state", "starter"), ("id", 101)):
                body = t.record()
                body["assets"][0][key] = value
                with self.subTest(key=key), self.assertRaises(gate.Blocked):
                    cd.verify_uploaded_assets(x, body, want)

    def test_only_exact_404_can_mean_absence(self):
        t = object.__new__(cd.GitHubTransport)
        t.env = {}
        def response(code, body, rc):
            return subprocess.CompletedProcess([], rc, b"HTTP/2 " + str(code).encode() + b"\r\nX-Stub: x\r\n\r\n" +
                                               json.dumps(body).encode(), b"")
        with patch.object(cd.subprocess, "run", return_value=response(404, {"message": "Not Found"}, 1)):
            self.assertIsNone(t.optional_get("fixed"))
        for status, body, rc in ((403, {"message": "Forbidden"}, 1), (500, {"message": "Not Found"}, 1),
                                  (404, {"message": "unexpected"}, 1), (404, {"message": "Not Found"}, 0)):
            with self.subTest(status=status), patch.object(cd.subprocess, "run", return_value=response(status, body, rc)), self.assertRaises(gate.Blocked):
                t.optional_get("fixed")

    def test_existing_draft_and_unknown_inventory_refusal(self):
        t = object.__new__(cd.GitHubTransport)
        x = request()
        for rows in ([{"tag_name": x["tag"], "draft": True}], [{"missing": "tag_name"}], {"bad": "value"}):
            t.get_list = Mock(return_value=rows)
            with self.assertRaises(gate.Blocked):
                t.check_no_release(x)


    def test_promotion_rechecks_ci_before_any_mutation_and_before_publish(self):
        for phase in (1, 2):
            with self.subTest(phase=phase), tempfile.TemporaryDirectory() as tmp:
                x, paths, manifest = self.make_fixture(Path(tmp))
                t = FakeTransport(x)
                t.ci_drift = phase
                with self.assertRaisesRegex(gate.Blocked, "source CI changed"):
                    cd.promote(x, paths, {p.name: cd.file_digest(p) for p in paths}, t,
                               lambda *_: manifest, lambda *_: None)
                self.assertFalse(t.published)
                if phase == 1:
                    self.assertEqual(t.log, ["verify-ci"])
                else:
                    self.assertIn("draft", t.log)
                    self.assertNotIn("publish", t.log)

    def test_stable_monotonic_inventory_before_tag_or_publish(self):
        t = object.__new__(cd.GitHubTransport)
        x = request(version="1.2.3")
        old = {"id": 50, "tag_name": "v1.2.2", "draft": False, "prerelease": False}
        preview = {"id": 51, "tag_name": "v9.9.9-preview.g" + SHA, "draft": False, "prerelease": True}
        own = {"id": 91, "tag_name": "v1.2.3", "draft": True, "prerelease": False}
        t.get_list = Mock(return_value=[old, preview])
        t.check_no_release(x)
        t.get_list = Mock(return_value=[old, preview, own])
        t.check_release_inventory(x, 91)
        for bad in ({**old, "tag_name": "v2.0.0"}, {**old, "tag_name": "not-a-stable-version"},
                    {**old, "tag_name": "v01.2.2"}, {**old, "draft": None}, {**old, "prerelease": None}):
            with self.subTest(bad=bad):
                t.get_list = Mock(return_value=[bad])
                with self.assertRaises(gate.Blocked):
                    t.check_no_release(x)
                t.get_list = Mock(return_value=[bad, own])
                with self.assertRaises(gate.Blocked):
                    t.check_release_inventory(x, 91)
        for rows in ([old], [old, {**own, "draft": False}], [old, own, {**own, "id": 92}]):
            t.get_list = Mock(return_value=rows)
            with self.assertRaises(gate.Blocked):
                t.check_release_inventory(x, 91)

    def test_authoritative_ci_recheck_exact_ids_and_changed_attempt(self):
        t = object.__new__(cd.GitHubTransport)
        x = request()
        t.api = Mock(side_effect=[event()["workflow_run"], jobs()])
        t.verify_source_ci(x)
        self.assertEqual([c.args[0] for c in t.api.call_args_list], [
            "repos/torisKR/tori/actions/runs/700",
            "repos/torisKR/tori/actions/runs/700/attempts/2/jobs?per_page=100"])
        t.api = Mock(side_effect=[{**event()["workflow_run"], "run_attempt": 3}, jobs()])
        with self.assertRaises(gate.Blocked):
            t.verify_source_ci(x)


class AggregateContractTests(unittest.TestCase):
    def fixture(self, base):
        source = base / "downloads"
        source.mkdir(mode=0o700)
        intent = request()
        verified = {}
        for target in cd.TARGETS:
            target_dir = source / target
            target_dir.mkdir(mode=0o700)
            artifact = target_dir / cd.target_filename(intent, target)
            artifact.write_bytes(("synthetic non-installer " + target).encode())
            records = []
            for name in ("build.json", "runtime-smoke.json", "install-smoke.json", "platform-signature.json", "sbom.json"):
                path = target_dir / name
                path.write_text("synthetic non-proof " + target + name)
                records.append(cd.file_digest(path))
            verified[target] = {"target": target, "asset": cd.file_digest(artifact), "receipts": sorted(records, key=lambda r: r["filename"])}
        return intent, source, verified

    def test_exact_disjoint_private_aggregate_and_independent_bytes(self):
        with tempfile.TemporaryDirectory() as tmp:
            base = Path(tmp)
            intent, source, verified = self.fixture(base)
            out = base / "combined"
            self.assertEqual(cd.normalize_candidates(intent, source, out, verified), out)
            self.assertEqual(set(x.name for x in out.iterdir()), set(cd.TARGETS) | {verified[t]["asset"]["filename"] for t in cd.TARGETS})
            self.assertEqual(out.stat().st_mode & 0o777, 0o700)
            for target in cd.TARGETS:
                asset = verified[target]["asset"]
                a = out / asset["filename"]
                self.assertEqual(cd.file_digest(a), asset)
                self.assertEqual(a.stat().st_mode & 0o777, 0o600)
                self.assertFalse(os.path.samefile(a, source / target / a.name))
                self.assertEqual((out / target).stat().st_mode & 0o777, 0o700)
                self.assertEqual(sorted(x.name for x in (out / target).iterdir()), sorted(r["filename"] for r in verified[target]["receipts"]))
                for r in verified[target]["receipts"]:
                    self.assertEqual(cd.file_digest(out / target / r["filename"]), r)
            self.assertEqual(cd.aggregate_records(intent, out), verified)

    def test_refuses_unverified_duplicate_extra_missing_links_and_ot_overlap(self):
        for mode in ("missing", "extra", "digest", "duplicate", "symlink", "hardlink", "target-alias", "overlap", "existing", "parent-group-write", "unverified-target"):
            with self.subTest(mode=mode), tempfile.TemporaryDirectory() as tmp:
                base = Path(tmp)
                intent, source, verified = self.fixture(base)
                out = base / "combined"
                target = cd.TARGETS[0]
                path = source / target / "build.json"
                if mode == "missing": path.unlink()
                if mode == "extra": (source / target / "extra.json").write_text("extra")
                if mode == "digest": path.write_text("changed")
                if mode == "duplicate": verified[target]["receipts"][1] = verified[target]["receipts"][0]
                if mode == "symlink":
                    outside = base / "outside"
                    outside.write_bytes(path.read_bytes())
                    path.unlink(); path.symlink_to(outside)
                if mode == "hardlink": os.link(path, base / "outside")
                if mode == "target-alias":
                    moved = base / "moved"
                    (source / target).rename(moved); (source / target).symlink_to(moved, target_is_directory=True)
                if mode == "overlap": out = source / "combined"
                if mode == "existing": out.mkdir()
                if mode == "parent-group-write":
                    parent = base / "shared"; parent.mkdir(); parent.chmod(0o770); out = parent / "combined"
                if mode == "unverified-target": verified.pop(target)
                with self.assertRaises((gate.Blocked, OSError)):
                    cd.normalize_candidates(intent, source, out, verified)
                if mode != "existing": self.assertFalse(out.exists())

    def test_independent_target_and_aggregate_verifier_require_exact_receipts(self):
        with tempfile.TemporaryDirectory() as tmp:
            base = Path(tmp)
            intent, source, verified = self.fixture(base)
            target = cd.TARGETS[0]
            result = {"status": "verified-native-candidate", **verified[target]}
            with patch.object(cd, "json_command", return_value=result) as call:
                self.assertEqual(cd.verify_target_candidate(intent, target, source / target), verified[target])
                self.assertIn("target", call.call_args.args[0])
            with patch.object(cd, "json_command", return_value={"status":"verified-native-candidate", "asset": verified[target]["asset"]}):
                with self.assertRaises(gate.Blocked): cd.verify_target_candidate(intent, target, source / target)
            out = cd.normalize_candidates(intent, source, base / "combined", verified)
            with patch.object(cd, "json_command", return_value={"status":"verified-native-candidate-set", "targets":[verified[t] for t in cd.TARGETS]}) as call:
                cd.verify_aggregate_candidate(intent, out, verified)
                self.assertIn("aggregate", call.call_args.args[0])
            with patch.object(cd, "json_command", return_value={"status":"verified-native-candidate-set", "targets":[]}):
                with self.assertRaises(gate.Blocked): cd.verify_aggregate_candidate(intent, out, verified)

    def test_draft_intent_check_gets_same_release_json_id_aggregate_and_manifest(self):
        with tempfile.TemporaryDirectory() as tmp:
            base = Path(tmp)
            intent, source, records = self.fixture(base)
            out = cd.normalize_candidates(intent, source, base / "combined", records)
            t = FakeTransport(intent)
            for target in cd.TARGETS: t.upload(91, out / records[target]["asset"]["filename"])
            draft = t.record()
            manifest = base / cd.MANIFEST
            receipt = base / "draft-release-api.json"
            def fake_sign_and_verify(args, **_):
                if "sign-draft" in args:
                    manifest.write_text("synthetic unsigned test data")
                    return {"status": "signed-and-verified-release-manifest"}
                return {"status": "verified-release-intent"}
            with patch.object(cd, "json_command", side_effect=fake_sign_and_verify) as call:
                self.assertEqual(cd.sign_verified_draft(intent, 91, draft, out, base, records), manifest)
                self.assertEqual(json.loads(receipt.read_text()), draft)
                sign_args, verify_args = [c.args[0] for c in call.call_args_list]
                for args in (sign_args, verify_args):
                    self.assertEqual(args[args.index("--release-id")+1], "91")
                    self.assertEqual(args[args.index("--release-json")+1], str(receipt))
                    self.assertEqual(args[args.index("--candidate-root")+1], str(out))
                self.assertEqual(verify_args[verify_args.index("--manifest")+1], str(manifest))
            with patch.object(cd, "json_command", side_effect=AssertionError("wrong id must fail before sign")):
                with self.assertRaises(gate.Blocked): cd.sign_verified_draft(intent, 99, draft, out, base, records)

    def test_tampered_aggregate_receipt_cannot_be_resigned_as_verified(self):
        with tempfile.TemporaryDirectory() as tmp:
            base = Path(tmp)
            intent, source, records = self.fixture(base)
            out = cd.normalize_candidates(intent, source, base / "combined", records)
            t = FakeTransport(intent)
            for target in cd.TARGETS: t.upload(91, out / records[target]["asset"]["filename"])
            (out / cd.TARGETS[0] / "build.json").write_text("changed after independent verification")
            with patch.object(cd, "json_command", side_effect=AssertionError("tampered receipt cannot sign")):
                with self.assertRaisesRegex(gate.Blocked, "changed after independent verification"):
                    cd.sign_verified_draft(intent, 91, t.record(), out, base, records)
            self.assertFalse((base / "draft-release-api.json").exists())


class WorkflowShapeTests(unittest.TestCase):
    def test_supported_arm64_native_runner_keeps_admission_and_target(self):
        workflow = (cd.ROOT / ".github/workflows/tori-native-cd.yml").read_text()
        mac = workflow.split("\n  build-macos:", 1)[1].split("\n  build-windows:", 1)[0]
        self.assertIn("runs-on: macos-15\n", mac)
        self.assertNotIn("runs-on: macos-14", mac)
        self.assertNotIn("runs-on: macos-15-intel", mac)
        self.assertIn("if: needs.source-admission.outputs.native_admitted == 'true'", mac)
        self.assertIn("--target macos-arm64", mac)

    def test_automatic_trigger_and_least_write_exact_artifact_transfer(self):
        workflow = (cd.ROOT / ".github/workflows/tori-native-cd.yml").read_text()
        self.assertIn('workflow_run:\n    workflows: ["Source verification"]\n    branches: [main]\n    types: [completed]', workflow)
        self.assertNotIn("pull_request_target", workflow)
        self.assertNotIn("workflow_dispatch:", workflow)
        self.assertNotIn("secrets.", workflow)
        self.assertEqual(workflow.count("contents: write"), 1)
        pre, publish = workflow.split("\n  publish:", 1)
        self.assertNotIn("contents: write", pre)
        self.assertIn("needs: [source-admission, build-macos, build-windows]", publish)
        self.assertIn("needs.build-macos.result == 'success'", publish)
        self.assertIn("needs.build-windows.result == 'success'", publish)
        self.assertEqual(workflow.count("persist-credentials: false"), 4)
        self.assertEqual(workflow.count("fetch-depth: 0"), 4)
        self.assertNotIn("run-id:", workflow)
        self.assertNotIn("github-token:", workflow)
        self.assertEqual(workflow.count("overwrite: false"), 2)
        self.assertEqual(workflow.count("if-no-files-found: error"), 2)
        self.assertIn("github.event.workflow_run.head_repository.id == 1518362903", pre)
        self.assertIn("native_gate_ready == 'true'", pre)
        self.assertIn("native_admitted == 'true'", pre)
        for line in workflow.splitlines():
            if " uses: " in line:
                self.assertRegex(line, r"uses: actions/[a-z-]+@[0-9a-f]{40} # ")
        for target in cd.TARGETS:
            name = "tori-native-" + target + "-${{ github.run_id }}-${{ github.run_attempt }}"
            self.assertEqual(workflow.count("name: " + name), 2)
        self.assertIn("scripts/tori_native_cd.py publish --event", publish)




if __name__ == "__main__":
    unittest.main()
