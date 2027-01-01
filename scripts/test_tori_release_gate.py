"""Synthetic contracts for read-only native release preflight (no live GitHub)."""
import copy
import json
import os
import subprocess
import tempfile
import sys
import unittest
from pathlib import Path

import tori_release_gate as gate


SHA = "a" * 40
RUN_ID = "1234567"


def intent(**overrides):
    args = dict(event="workflow_dispatch", repository="torisKR/tori",
                ref="refs/heads/main", event_sha=SHA, source_commit=SHA,
                tag="v0.1.0", source_ci_run_id=RUN_ID)
    args.update(overrides)
    return gate.check_intent(**args)


def run_receipt():
    return dict(id=int(RUN_ID), run_attempt=3, head_sha=SHA, path=".github/workflows/check.yml",
                head_branch="main", event="push", status="completed", conclusion="success",
                head_repository={"full_name": "torisKR/tori"})


def jobs_receipt():
    return dict(total_count=len(gate.REQUIRED_JOBS), jobs=[
        dict(name=name, run_id=int(RUN_ID), run_attempt=3, head_sha=SHA,
             status="completed", conclusion="success",
             steps=[dict(name=step, status="completed", conclusion="success")
                    for step in sorted(required)])
        for name, required in gate.REQUIRED_JOBS.items()
    ])


class IntentTests(unittest.TestCase):
    def test_only_stable_exact_main_dispatch(self):
        self.assertEqual(intent()["version"], "0.1.0")

    def test_reject_source_preview_and_nonstable_tags(self):
        for tag in ("v0.1.0-preview", "v0.1.0-dev", "v1.0.0-rc.1", "v0.0.0",
                    "v01.2.3", "v65536.1.1", "v1.0", "v1.0.0\n", "v1.0.0;touch BAD"):
            with self.subTest(tag=tag), self.assertRaises(gate.Blocked):
                intent(tag=tag)

    def test_reject_other_events_refs_repos_and_wrong_commit(self):
        for kwargs in ({"event": "push"}, {"event": "pull_request_target"},
                       {"ref": "refs/heads/feature"}, {"ref": "refs/tags/v0.1.0"},
                       {"repository": "someone/tori"}, {"source_commit": "b" * 40},
                       {"event_sha": SHA[:8], "source_commit": SHA[:8]},
                       {"event_sha": "0" * 40, "source_commit": "0" * 40},
                       {"event_sha": "A" * 40, "source_commit": "A" * 40}):
            with self.subTest(kwargs=kwargs), self.assertRaises(gate.Blocked):
                intent(**kwargs)

    def test_reject_invalid_run_id(self):
        for rid in ("", "01", "0", "1/../2", "1\n", "-1", "9" * 30):
            with self.subTest(rid=rid), self.assertRaises(gate.Blocked):
                intent(source_ci_run_id=rid)


class GitCheckoutTests(unittest.TestCase):
    def make_checkout(self, root, version="0.1.0"):
        def git(*args):
            return subprocess.check_output(["git", "-C", str(root), *args],
                                           stderr=subprocess.DEVNULL, text=True,
                                           env={"PATH": os.environ["PATH"], "HOME": str(root),
                                                "GIT_CONFIG_NOSYSTEM": "1", "GIT_CONFIG_GLOBAL": os.devnull}).strip()
        git("init", "-b", "main")
        git("config", "user.email", "synthetic@example.invalid")
        git("config", "user.name", "Synthetic")
        (root / "package.json").write_text('{"name":"tori","version":"' + version + '"}')
        git("add", "package.json")
        git("commit", "-m", "synthetic")
        sha = git("rev-parse", "HEAD")
        git("update-ref", "refs/remotes/origin/main", sha)
        git("tag", "-a", "v0.1.0", "-m", "synthetic")
        return git, intent(event_sha=sha, source_commit=sha)

    def test_exact_tagged_commit_and_package_version(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            _, request = self.make_checkout(root)
            gate.check_checkout(root, request)

    def test_mismatched_or_missing_tag_rejected(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            git, request = self.make_checkout(root)
            git("tag", "-d", "v0.1.0")
            with self.assertRaises(gate.Blocked):
                gate.check_checkout(root, request)
            git("commit", "--allow-empty", "-m", "wrong commit")
            git("tag", "v0.1.0")
            git("checkout", "--detach", request["source_commit"])
            with self.assertRaises(gate.Blocked):
                gate.check_checkout(root, request)

    def test_source_dev_version_cannot_become_stable_by_tag(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            _, request = self.make_checkout(root, "0.1.0-dev")
            with self.assertRaisesRegex(gate.Blocked, "package version"):
                gate.check_checkout(root, request)

    def test_wrong_main_ancestry_rejected(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            git, request = self.make_checkout(root)
            git("update-ref", "-d", "refs/remotes/origin/main")
            with self.assertRaises(gate.Blocked):
                gate.check_checkout(root, request)

    def test_worktree_version_not_trusted(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            _, request = self.make_checkout(root, "0.1.0-dev")
            (root / "package.json").write_text('{"name":"tori","version":"0.1.0"}')
            with self.assertRaises(gate.Blocked):
                gate.check_checkout(root, request)


class CIReceiptTests(unittest.TestCase):
    def test_exact_completed_main_push_run(self):
        self.assertEqual(gate.check_ci_run(intent(), run_receipt()), 3)
        gate.check_ci_jobs(intent(), 3, jobs_receipt())

    def test_wrong_run_revision_repository_workflow_or_attempt_rejected(self):
        for updates in ({"head_sha": "b" * 40}, {"event": "pull_request"},
                        {"head_branch": "feature"}, {"id": 1},
                        {"path": ".github/workflows/other.yml"},
                        {"head_repository": {"full_name": "someone/tori"}},
                        {"run_attempt": True}, {"run_attempt": 0},
                        {"status": "in_progress"}, {"conclusion": "cancelled"}):
            with self.subTest(updates=updates), self.assertRaises(gate.Blocked):
                gate.check_ci_run(intent(), {**run_receipt(), **updates})

    def test_missing_or_duplicate_job_rejected(self):
        for mutation in ("missing", "duplicate", "incomplete_page"):
            receipt = jobs_receipt()
            if mutation == "missing":
                receipt["jobs"].pop()
                receipt["total_count"] -= 1
            elif mutation == "duplicate":
                receipt["jobs"][-1] = copy.deepcopy(receipt["jobs"][0])
            else:
                receipt["total_count"] += 1
            with self.subTest(mutation=mutation), self.assertRaises(gate.Blocked):
                gate.check_ci_jobs(intent(), 3, receipt)

    def test_stale_or_mixed_attempt_or_sha_rejected(self):
        for updates in ({"run_attempt": 2}, {"run_id": 1}, {"head_sha": "b" * 40},
                        {"status": "in_progress"}, {"conclusion": "failure"}):
            receipt = jobs_receipt()
            receipt["jobs"][0].update(updates)
            with self.subTest(updates=updates), self.assertRaises(gate.Blocked):
                gate.check_ci_jobs(intent(), 3, receipt)

    def test_skipped_missing_or_duplicate_step_rejected(self):
        for mutation in ("skipped", "missing", "duplicate"):
            receipt = jobs_receipt()
            steps = receipt["jobs"][0]["steps"]
            if mutation == "skipped":
                steps[0]["conclusion"] = "skipped"
            elif mutation == "missing":
                steps.pop()
            else:
                steps.append(copy.deepcopy(steps[0]))
            with self.subTest(mutation=mutation), self.assertRaises(gate.Blocked):
                gate.check_ci_jobs(intent(), 3, receipt)


class ActualCLITests(unittest.TestCase):
    make_checkout = GitCheckoutTests.make_checkout

    def test_cli_preview_input_and_successful_receipts_still_exit_two(self):
        # Copy only the reviewed gate into synthetic tracked Git source.
        with tempfile.TemporaryDirectory() as tmp:
            parent = Path(tmp)
            root = parent / "source"
            root.mkdir()
            git, request = self.make_checkout(root)
            script = root / "scripts" / "tori_release_gate.py"
            script.parent.mkdir()
            script.write_bytes(Path(gate.__file__).read_bytes())
            git("add", "scripts")
            git("commit", "-m", "synthetic gate source")
            sha = git("rev-parse", "HEAD")
            git("update-ref", "refs/remotes/origin/main", sha)
            git("tag", "-d", "v0.1.0")
            git("tag", "v0.1.0")
            env = {"PATH": os.environ["PATH"], "HOME": str(parent),
                   "GITHUB_EVENT_NAME": "workflow_dispatch",
                   "GITHUB_REPOSITORY": "torisKR/tori", "GITHUB_REF": "refs/heads/main",
                   "GITHUB_SHA": sha, "EXPECTED_SOURCE": sha, "RELEASE_TAG": "v0.1.0",
                   "SOURCE_CI_RUN_ID": RUN_ID, "TORI_RELEASE_READY": "1"}
            run = {**run_receipt(), "head_sha": sha}
            jobs = jobs_receipt()
            for job in jobs["jobs"]:
                job["head_sha"] = sha
            held = {"status": "clean", "counts": {"held_original_blob": 0,
                 "held_path_unreviewed": 0, "exceptions_not_exactly_present": 0,
                 "held_paths": 2809, "matched_supplements": 76, "matched_replacements": 15,
                 "occupied_held_paths": 91, "absent_held_paths": 2718}}
            for name, value in (("run", run), ("jobs", jobs), ("held", held)):
                (parent / name).write_text(json.dumps(value))
            def cli(*args, overrides=None):
                return subprocess.run([sys.executable, "-B", str(script), *args],
                                      env={**env, **(overrides or {})}, text=True,
                                      stdout=subprocess.PIPE, stderr=subprocess.PIPE, check=False)
            accepted_intent = cli("intent")
            self.assertEqual(accepted_intent.returncode, 0, accepted_intent.stderr)
            self.assertIs(json.loads(accepted_intent.stdout)["release_ready"], False)
            preview = cli("intent", overrides={"RELEASE_TAG": "v0.1.0-preview"})
            self.assertEqual(preview.returncode, 2)
            self.assertIn("stable", json.loads(preview.stdout)["reason"])
            final = cli("final", "--run", str(parent / "run"), "--jobs", str(parent / "jobs"),
                        "--held", str(parent / "held"))
            self.assertEqual(final.returncode, 2, final.stderr)
            result = json.loads(final.stdout)
            self.assertIs(result["release_ready"], False)
            self.assertIn("native release remains unavailable", result["reason"])


class HeldAndPublicationTests(unittest.TestCase):
    def test_held_report_requires_clean_and_exact_review_counts(self):
        clean = {"status": "clean", "counts": {"held_original_blob": 0,
                 "held_path_unreviewed": 0, "exceptions_not_exactly_present": 0,
                 "held_paths": 2809, "matched_supplements": 76, "matched_replacements": 15,
                 "occupied_held_paths": 91, "absent_held_paths": 2718}}
        gate.check_held_report(clean)
        for field in clean["counts"]:
            changed = copy.deepcopy(clean)
            changed["counts"][field] += 1
            with self.subTest(field=field), self.assertRaises(gate.Blocked):
                gate.check_held_report(changed)
        for status in ("incomplete", "review"):
            with self.assertRaises(gate.Blocked):
                gate.check_held_report({**clean, "status": status})

    def test_release_denied_even_with_clean_checks_and_fabricated_input(self):
        # There is no evidence input, bypass flag or success return for promotion.
        with self.assertRaisesRegex(gate.Blocked, "native release remains unavailable"):
            gate.require_reviewed_native_pipeline()

    def test_workflow_has_no_external_writes_or_preview_trigger(self):
        workflow = (Path(__file__).resolve().parents[1] / ".github/workflows/tori-native-release-preflight.yml").read_text()
        self.assertIn("workflow_dispatch:", workflow)
        self.assertIn("contents: read", workflow)
        self.assertIn("actions: read", workflow)
        self.assertIn("persist-credentials: false", workflow)
        self.assertIn("tori_release_gate.py final", workflow)
        for forbidden in ("contents: write", "id-token: write", "attestations: write",
                          "pull_request", "push:", "upload-artifact", "gh release create",
                          "gh release upload", "gh release edit", "almapack", "npm publish",
                          "continue-on-error"):
            self.assertNotIn(forbidden, workflow)


if __name__ == "__main__":
    unittest.main()
