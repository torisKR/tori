"""Synthetic checks of the automatic exact-main source coordination stage."""

import copy
from pathlib import Path
import runpy
import unittest

ROOT = Path(__file__).resolve().parents[1]
C = runpy.run_path(str(ROOT / "scripts/tori_main_release_coordination.py"))
GATE = C["GATE"]
SHA = "a" * 40
OLD = "b" * 40
REPO = "torisKR/tori"
RUN = 1234
ATTEMPT = 2
WORKFLOW_ID = 4567
PREFIX = "/repos/" + REPO
REF = PREFIX + "/git/ref/heads/main"
WORKFLOW = PREFIX + "/actions/workflows/" + str(WORKFLOW_ID)
RUN_PATH = PREFIX + "/actions/runs/" + str(RUN)
JOBS = RUN_PATH + "/attempts/" + str(ATTEMPT) + "/jobs?per_page=100"
NEW_STEP = "Current additional test"


class CoordinationTests(unittest.TestCase):
    def setUp(self):
        self.env = {
            "GITHUB_EVENT_NAME": "workflow_run",
            "GITHUB_REPOSITORY": REPO,
            "GITHUB_REF": "refs/heads/main",
            "GITHUB_SHA": SHA,
            "GITHUB_WORKFLOW_SHA": SHA,
        }
        self.run = {
            "id": RUN, "workflow_id": WORKFLOW_ID, "run_attempt": ATTEMPT,
            "name": "Source verification", "path": ".github/workflows/check.yml",
            "head_sha": SHA, "head_branch": "main", "event": "push",
            "status": "completed", "conclusion": "success",
            "repository": {"full_name": REPO},
            "head_repository": {"full_name": REPO},
        }
        self.workflow = {"id": WORKFLOW_ID, "name": "Source verification",
                         "path": ".github/workflows/check.yml", "state": "active"}
        self.event = {"action": "completed", "repository": {"full_name": REPO},
                      "workflow": copy.deepcopy(self.workflow),
                      "workflow_run": copy.deepcopy(self.run)}
        self.ref = {"ref": "refs/heads/main", "object": {"type": "commit", "sha": SHA}}
        required = {job: set(names) for job, names in GATE["REQUIRED_JOBS"].items()}
        required["native-linux-compile"].add(NEW_STEP)
        lines = ["name: Source verification", "jobs:"]
        for job, names in required.items():
            lines += ["  " + job + ":", "    runs-on: ubuntu-24.04", "    steps:"]
            for name in sorted(names):
                lines += ["      - name: " + name, "        run: echo synthetic"]
        self.source = "\n".join(lines) + "\n"
        self.jobs = {"total_count": len(required), "jobs": [
            {"name": name, "run_id": RUN, "run_attempt": ATTEMPT, "head_sha": SHA,
             "status": "completed", "conclusion": "success",
             "steps": [{"name": step, "status": "completed", "conclusion": "success"}
                       for step in sorted(names)]}
            for name, names in required.items()
        ]}
        self.calls = []
        self.checkout_calls = 0
        self.final_ref = None
        self.final_run = None

    def api(self, path):
        self.calls.append(path)
        if path == REF:
            return copy.deepcopy(self.final_ref if self.calls.count(REF) == 2
                                 and self.final_ref is not None else self.ref)
        if path == WORKFLOW:
            return copy.deepcopy(self.workflow)
        if path == RUN_PATH:
            return copy.deepcopy(self.final_run if self.calls.count(RUN_PATH) == 2
                                 and self.final_run is not None else self.run)
        if path == JOBS:
            return copy.deepcopy(self.jobs)
        self.fail("unexpected API path")

    def checkout(self, request):
        self.checkout_calls += 1
        self.assertEqual(request["source_commit"], SHA)
        return self.source

    def qualify(self):
        return C["qualify"](self.event, self.env, self.api, self.checkout)

    def blocked(self):
        with self.assertRaises(C["Blocked"]):
            self.qualify()

    def test_exact_main_source_only(self):
        report = self.qualify()
        self.assertEqual(report["status"], "source-ci-qualified-publication-blocked")
        self.assertFalse(report["release_ready"])
        self.assertFalse(report["release_version_selected"])
        self.assertFalse(report["release_created"])
        self.assertEqual(report["deployment_artifacts_created"], 0)
        self.assertEqual(report["source_commit"], SHA)
        self.assertEqual(self.checkout_calls, 1)
        self.assertEqual(self.calls, [REF, WORKFLOW, RUN_PATH, JOBS, RUN_PATH, REF])

    def test_checked_in_workflow_has_current_required_steps(self):
        source = (ROOT / ".github/workflows/check.yml").read_text(encoding="utf-8")
        observed = C["named_steps"](source)
        self.assertEqual(set(observed), set(GATE["REQUIRED_JOBS"]))
        self.assertIn("Test optional MyGo terminal palette lookup in a synthetic home",
                      observed["native-linux-compile"])

    def test_manual_native_gate_remains_separate_and_blocked(self):
        with self.assertRaises(GATE["Blocked"]):
            GATE["check_intent"](event="workflow_run", repository=REPO,
                                 ref="refs/heads/main", event_sha=SHA,
                                 source_commit=SHA, tag="v1.2.3",
                                 source_ci_run_id=str(RUN))
        with self.assertRaises(GATE["Blocked"]):
            GATE["require_reviewed_native_pipeline"]()

    def test_reject_pr_fork_and_wrong_workflow_before_api(self):
        for field, value in (("event", "pull_request"), ("head_branch", "dev"),
                             ("name", "other"), ("path", ".github/workflows/other.yml"),
                             ("conclusion", "cancelled")):
            with self.subTest(field=field):
                old = self.event["workflow_run"][field]
                self.event["workflow_run"][field] = value
                self.blocked()
                self.event["workflow_run"][field] = old
        self.event["workflow_run"]["head_repository"] = {"full_name": "other/tori"}
        self.blocked()
        self.assertEqual(self.calls, [])
        self.assertEqual(self.checkout_calls, 0)

    def test_reject_different_trusted_workflow_sha(self):
        self.env["GITHUB_WORKFLOW_SHA"] = OLD
        self.blocked()
        self.assertEqual(self.calls, [])

    def test_event_workflow_metadata_must_match(self):
        self.event["workflow"]["id"] += 1
        self.blocked()
        self.assertEqual(self.calls, [])

    def test_event_path_from_workflow_and_authoritative_api(self):
        del self.event["workflow_run"]["path"]
        self.assertEqual(self.qualify()["status"], "source-ci-qualified-publication-blocked")

    def test_reject_noncanonical_run_id(self):
        self.event["workflow_run"]["id"] = "1234?other=value"
        self.blocked()
        self.assertEqual(self.calls, [])

    def test_reject_stale_main_before_checkout(self):
        self.ref["object"]["sha"] = OLD
        self.blocked()
        self.assertEqual(self.calls, [REF])
        self.assertEqual(self.checkout_calls, 0)

    def test_reject_wrong_workflow_metadata(self):
        self.workflow["path"] = ".github/workflows/other.yml"
        self.blocked()

    def test_reject_rerun_attempt_mismatch(self):
        self.run["run_attempt"] += 1
        self.blocked()

    def test_reject_job_missing_extra_or_skipped(self):
        original = copy.deepcopy(self.jobs)
        self.jobs["jobs"].pop()
        self.blocked()
        self.jobs = copy.deepcopy(original)
        self.jobs["jobs"].append(copy.deepcopy(self.jobs["jobs"][0]))
        self.jobs["total_count"] += 1
        self.blocked()
        self.jobs = copy.deepcopy(original)
        self.jobs["jobs"][0]["steps"][0]["conclusion"] = "skipped"
        self.blocked()

    def test_reject_missing_current_additional_step(self):
        for job in self.jobs["jobs"]:
            job["steps"] = [step for step in job["steps"] if step["name"] != NEW_STEP]
        self.blocked()

    def test_reject_removed_minimum_workflow_step(self):
        name = sorted(GATE["REQUIRED_JOBS"]["source"])[0]
        self.source = self.source.replace("      - name: " + name + "\n        run: echo synthetic\n", "")
        self.blocked()

    def test_reject_latest_attempt_changed_after_receipts(self):
        self.final_run = copy.deepcopy(self.run)
        self.final_run["run_attempt"] += 1
        self.blocked()

    def test_reject_main_changed_after_receipts(self):
        self.final_ref = copy.deepcopy(self.ref)
        self.final_ref["object"]["sha"] = OLD
        self.blocked()

    def test_api_route_and_redirect_denied(self):
        with self.assertRaises(C["Blocked"]):
            C["read_api"](PREFIX + "/releases", "synthetic-not-a-token")
        with self.assertRaises(C["Blocked"]):
            C["read_api"](PREFIX + "/actions/runs/1234?redirect=other", "synthetic-not-a-token")
        self.assertIsNone(C["NoRedirect"]().redirect_request(None, None, 302, "", {}, "https://example.invalid"))

    def test_reject_missing_workflow_id(self):
        del self.event["workflow_run"]["workflow_id"]
        self.blocked()
        self.assertEqual(self.calls, [])


if __name__ == "__main__":
    unittest.main()
