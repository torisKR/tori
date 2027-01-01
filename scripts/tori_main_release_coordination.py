"""Read-only qualification of a successful exact Tori main-push source CI run.

This is an automatic source coordination stage, not a native build or release.
It never creates a tag, artifact, release, attestation or update manifest.
"""

import json
import os
from pathlib import Path
import re
import runpy
import sys
from urllib.error import URLError
from urllib.request import HTTPRedirectHandler, Request, build_opener

ROOT = Path(__file__).resolve().parents[1]
GATE = runpy.run_path(str(ROOT / "scripts/tori_release_gate.py"))
Blocked = GATE["Blocked"]
need = GATE["need"]
REPO = GATE["REPO"]
WORKFLOW = ".github/workflows/check.yml"
WORKFLOW_NAME = "Source verification"
PREFIX = "/repos/" + REPO
SHA = GATE["SHA"]
bounded_integer = GATE["positive_integer"]
MAX_RECEIPT = 1024 * 1024


def same_repo(record):
    return type(record) is dict and type(record.get("full_name")) is str and record["full_name"].casefold() == REPO.casefold()


def event_request(event, env):
    need(env.get("GITHUB_EVENT_NAME") == "workflow_run"
         and env.get("GITHUB_REPOSITORY", "").casefold() == REPO.casefold()
         and env.get("GITHUB_REF") == "refs/heads/main",
         "automatic source qualification requires the Tori main workflow_run context")
    need(type(event) is dict and event.get("action") == "completed"
         and same_repo(event.get("repository")),
         "completed Tori workflow event is required")
    run = event.get("workflow_run")
    need(type(run) is dict and bounded_integer(run.get("id"))
         and bounded_integer(run.get("workflow_id")),
         "workflow event run identity is missing")
    sha = run.get("head_sha")
    need(type(sha) is str and SHA.fullmatch(sha) and sha != "0" * 40
         and sha == env.get("GITHUB_SHA") == env.get("GITHUB_WORKFLOW_SHA"),
         "source commit differs from the trusted default-branch workflow commit")
    workflow = event.get("workflow")
    need(type(workflow) is dict and bounded_integer(workflow.get("id"))
         and workflow["id"] == run["workflow_id"]
         and workflow.get("name") == WORKFLOW_NAME
         and workflow.get("path") == WORKFLOW,
         "event workflow ID, name or path does not match")
    need(run.get("name") == WORKFLOW_NAME and same_repo(run.get("head_repository"))
         and run.get("event") == "push" and run.get("head_branch") == "main"
         and GATE["successful"](run)
         and ("path" not in run or run.get("path") == WORKFLOW)
         and bounded_integer(run.get("run_attempt")),
         "event source run or attempt does not match successful main source CI")
    # The webhook's workflow object provides its path; the independently
    # fetched REST run is also required to return the exact path.
    return {"source_commit": sha, "run_id": run["id"],
            "workflow_id": run["workflow_id"], "attempt": run["run_attempt"]}


def check_main(request, ref):
    need(type(ref) is dict and ref.get("ref") == "refs/heads/main"
         and type(ref.get("object")) is dict
         and ref["object"].get("type") == "commit"
         and ref["object"].get("sha") == request["source_commit"],
         "current main has moved or its commit cannot be verified")


def check_workflow(request, workflow):
    need(type(workflow) is dict and bounded_integer(workflow.get("id"))
         and workflow["id"] == request["workflow_id"]
         and workflow.get("name") == WORKFLOW_NAME
         and workflow.get("path") == WORKFLOW and workflow.get("state") == "active",
         "source workflow identity or active state does not match")


def check_run(request, run):
    attempt = GATE["check_ci_run"](request, run)
    need(attempt == request["attempt"]
         and bounded_integer(run.get("workflow_id"))
         and run["workflow_id"] == request["workflow_id"]
         and run.get("name") == WORKFLOW_NAME
         and same_repo(run.get("repository")),
         "source CI run is no longer the exact completed event attempt")


def named_steps(source):
    """Read only the repository's explicit literal job/step name shape.

    A different workflow layout must be reviewed, not guessed. Existing
    release-gate minimum steps are separately checked.
    """
    need(type(source) is str and len(source) <= MAX_RECEIPT,
         "checked-out workflow source is invalid")
    jobs, current, steps_seen = {}, None, set()
    in_jobs = False
    count = 0
    for line in source.splitlines():
        if line == "jobs:":
            count += 1
            in_jobs = True
            continue
        if not in_jobs:
            continue
        if line and not line[0].isspace() and not line.startswith("#"):
            in_jobs = False
            continue
        job = re.fullmatch(r"  ([A-Za-z0-9_-]+):", line)
        if job:
            current = job[1]
            need(current not in jobs, "duplicate workflow job")
            jobs[current] = set()
        elif line == "    steps:":
            need(current is not None and current not in steps_seen, "unexpected workflow steps layout")
            steps_seen.add(current)
        elif line.startswith("      - name:"):
            need(current in steps_seen, "named step outside declared workflow steps")
            name = line[len("      - name:"):].strip()
            need(name and name not in jobs[current], "invalid or duplicate workflow step name")
            jobs[current].add(name)
    required = GATE["REQUIRED_JOBS"]
    need(count == 1 and set(jobs) == set(required) == steps_seen,
         "unexpected source workflow job layout")
    need(all(required[job] <= names for job, names in jobs.items()),
         "source workflow omits an existing required named step")
    return jobs


def check_current_steps(request, jobs, workflow_source):
    GATE["check_ci_jobs"](request, request["attempt"], jobs)
    required = named_steps(workflow_source)
    for job in jobs["jobs"]:
        observed = {step["name"] for step in job["steps"]}
        need(required[job["name"]] <= observed,
             "source CI lacks a current named workflow step")


def checked_out_workflow(request):
    commit = request["source_commit"]
    git_read = GATE["git_read"]
    need(git_read(ROOT, "rev-parse", "--verify", "HEAD^{commit}").strip() == commit.encode(),
         "checked-out trusted workflow commit differs from source run")
    need(not git_read(ROOT, "status", "--porcelain", "--untracked-files=all"),
         "checked-out workflow source is not clean")
    return git_read(ROOT, "show", commit + ":" + WORKFLOW).decode("utf-8")


def qualify(event, env, read_api, read_workflow):
    request = event_request(event, env)
    ref_path = PREFIX + "/git/ref/heads/main"
    run_path = PREFIX + "/actions/runs/" + str(request["run_id"])
    workflow_path = PREFIX + "/actions/workflows/" + str(request["workflow_id"])
    jobs_path = run_path + "/attempts/" + str(request["attempt"]) + "/jobs?per_page=100"
    check_main(request, read_api(ref_path))
    source = read_workflow(request)
    check_workflow(request, read_api(workflow_path))
    check_run(request, read_api(run_path))
    jobs = read_api(jobs_path)
    check_current_steps(request, jobs, source)
    # A new push or rerun while receipts are read must not be qualified.
    check_run(request, read_api(run_path))
    check_main(request, read_api(ref_path))
    return {
        "status": "source-ci-qualified-publication-blocked",
        "source_commit": request["source_commit"],
        "source_ci_run_id": request["run_id"],
        "source_ci_attempt": request["attempt"],
        "source_jobs": sorted(GATE["REQUIRED_JOBS"]),
        "release_ready": False,
        "release_version_selected": False,
        "release_created": False,
        "deployment_artifacts_created": 0,
        "blocked_on": [
            "target-native build/package identity and runtime isolation",
            "final signed immutable asset digests and independent clean-install/upgrade receipts",
            "reviewed dependency and visual rights, protected publication and updater contract",
        ],
    }


class NoRedirect(HTTPRedirectHandler):
    def redirect_request(self, req, fp, code, msg, headers, newurl):
        return None


def read_api(path, token):
    need(type(path) is str and (path == PREFIX + "/git/ref/heads/main"
         or re.fullmatch(re.escape(PREFIX) + r"/actions/(?:workflows/[1-9][0-9]{0,18}|runs/[1-9][0-9]{0,18}(?:/attempts/[1-9][0-9]{0,18}/jobs\?per_page=100)?)", path)),
         "unexpected API route")
    # Only hardcoded GitHub REST paths and validated decimal IDs reach here.
    # Never follow redirects or print response bodies/headers/tokens.
    request = Request("https://api.github.com" + path, method="GET", headers={
        "Accept": "application/vnd.github+json",
        "X-GitHub-Api-Version": "2022-11-28",
        "Authorization": "Bearer " + token,
        "User-Agent": "tori-source-release-coordination",
    })
    with build_opener(NoRedirect()).open(request, timeout=15) as response:
        need(response.status == 200, "GitHub receipt unavailable")
        body = response.read(MAX_RECEIPT + 1)
    need(len(body) <= MAX_RECEIPT, "GitHub receipt exceeds size limit")
    return GATE["parse_json"](body)


def event_file(path):
    need(type(path) is str and bool(path), "GitHub event file unavailable")
    with Path(path).open("rb") as stream:
        raw = stream.read(MAX_RECEIPT + 1)
    need(len(raw) <= MAX_RECEIPT, "GitHub event exceeds size limit")
    return GATE["parse_json"](raw)


def summary(report, path):
    if not path:
        return
    if report["status"] == "source-ci-qualified-publication-blocked":
        body = (
            "## Exact main source CI qualified; publication HOLD\n\n"
            f"- Source: \x60{report['source_commit']}\x60\n"
            f"- Source CI run: {report['source_ci_run_id']}, attempt {report['source_ci_attempt']}\n"
            "- All three named source jobs and current required steps passed.\n"
            "- Native installers created: 0. Releases created: 0.\n"
            "- No version, tag, installer digest, update feed or release approval was created.\n"
            "- Native package/signing/clean-install evidence and protected publication remain required.\n"
        )
    else:
        body = "## Main source release coordination blocked\n\nNo candidate, installer, release or update was created.\n"
    with Path(path).open("a", encoding="utf-8") as stream:
        stream.write(body)


def main():
    env = os.environ
    try:
        need(type(env.get("GH_TOKEN")) is str and bool(env["GH_TOKEN"]),
             "read-only GitHub workflow token unavailable")
        event = event_file(env.get("GITHUB_EVENT_PATH"))
        report = qualify(event, env, lambda path: read_api(path, env["GH_TOKEN"]),
                         checked_out_workflow)
        summary(report, env.get("GITHUB_STEP_SUMMARY"))
    except (Blocked, OSError, URLError, UnicodeError, TypeError, KeyError, AttributeError, ValueError) as exc:
        # Blocked messages are fixed source-contract reasons; never echo
        # external response bodies, environment values or arbitrary exceptions.
        reason = str(exc) if isinstance(exc, Blocked) else "invalid or unavailable source receipt"
        report = {"status": "blocked", "reason": reason, "release_ready": False,
                  "release_created": False, "deployment_artifacts_created": 0}
        try:
            summary(report, env.get("GITHUB_STEP_SUMMARY"))
        except OSError:
            pass
        print(json.dumps(report, sort_keys=True))
        return 2
    print(json.dumps(report, sort_keys=True))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
