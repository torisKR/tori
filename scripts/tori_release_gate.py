"""Read-only, intentionally blocked Tori native-release CD preflight.

This checks source selection and GitHub CI receipt consistency, NOT native
package safety or the authenticity of arbitrary local receipt files. No
command, flag, receipt, or environment value can approve a release.
"""
import argparse
import json
import os
from pathlib import Path
import re
import subprocess
import sys

ROOT = Path(__file__).resolve().parents[1]
REPO = "torisKR/tori"
TAG = re.compile(r"v(?:0|[1-9][0-9]{0,4})(?:\.(?:0|[1-9][0-9]{0,4})){2}\Z")
SHA = re.compile(r"[0-9a-f]{40}\Z")
RUN_ID = re.compile(r"[1-9][0-9]{0,18}\Z")
REQUIRED_JOBS = {
    "source": {
        "Verify exact checked out commit",
        "Format, vet and race tests",
        "Build and run offline first-user demo",
        "Verify tracked import hashes without remote fetch",
        "Verify reviewed Alma application source inventory",
        "Verify original palette sources and generated catalogs offline",
        "Held import report synthetic tests",
        "Verify actual Node startup guard fragments offline",
        "Verify actual Node credential HTTP preview middleware offline",
        "Verify selected credential-bearing Node startup denial offline",
        "Test selected Node credential stores with synthetic fixtures",
        "Test Node preview data-root selection before server imports",
        "Test source-only Node speech and background execution boundaries",
        "Test private Go component stage builder and independent verifier",
        "Test private Node split component and stage-v2 receipt checks",
        "Test offline blocked distribution drafts",
        "Test the exclusive source-preview packager guard without executing it",
        "Linux resource sampler synthetic tests",
    },
    "actual-go-backend": {
        "Verify exact checked out commit",
        "Download and verify pinned Go modules",
        "Test actual shared theme catalog parity without launching backend",
        "Run actual backend room and preview-policy tests",
        "Test refused SSH askpass, secure-store environment and pre-listener schema entrypoint without launching the server",
        "Test Go preview data root and entrypoint without launching server",
        "Test preview background scheduler and legacy-path refusals with synthetic state",
        "Test selected backend credential stores with synthetic fixtures",
        "Test backend legacy startup guards with synthetic home",
        "Test preview schema refusal and fresh database migration against synthetic files",
        "Test cached quota freshness using synthetic observations",
        "Test gateway quota window validation with synthetic cards",
        "Test ACP idle-reaper index using synthetic process snapshots",
        "Build actual Go backend without running it",
        "Build and verify exact private Go-only component (not a launchable package)",
    },
    "native-linux-compile": {
        "Verify exact checked out commit",
        "Download and verify pinned desktop Go modules",
        "Test desktop locale catalogs and resource labels offline",
        "Test preview profile defaults without launching app",
        "Test preview shell and launch refusal using synthetic fixtures",
        "Test native preview data root and legacy bundle refusal with synthetic files",
        "Test selected app preference path fallbacks without loading the app",
        "Test blocked independent packaging identity draft",
        "Test legacy host and log migration refusal without loading the app",
        "Test read-only desktop preflight without loading the app",
        "Test legacy installer identity refusal with synthetic files only",
        "Test desktop room queue, quota cockpit, Kiro scope and tray recorder without launching app",
        "Test metadata and pure desktop account guards without GUI",
        "Test first-send draft and account retry guard using extracted synthetic fixture",
        "Test selected Kiro terminal scope and denied quota route without connecting",
        "Test actual infographic parser with synthetic DSL without GUI",
        "Test static room goal progress with in-memory renderer only",
        "Test responsive Usage summary with in-memory renderer only",
        "Test exact selected Usage cache with synthetic renderer controls",
        "Compile native Linux desktop without launching or packaging",
        "Cross-compile desktop source for macOS ARM64 and Windows x64 without packaging",
    },
}


class Blocked(ValueError):
    pass


def need(ok, message):
    if not ok:
        raise Blocked(message)


def check_intent(*, event, repository, ref, event_sha, source_commit, tag, source_ci_run_id):
    need(event == "workflow_dispatch" and repository == REPO and ref == "refs/heads/main",
         "native preflight requires manual dispatch on torisKR/tori main")
    need(isinstance(tag, str) and TAG.fullmatch(tag) and tag != "v0.0.0",
         "native preflight requires a stable vX.Y.Z tag (preview tags are not installers)")
    need(all(int(n) <= 65535 for n in tag[1:].split(".")), "version component exceeds 65535")
    need(isinstance(source_commit, str) and SHA.fullmatch(source_commit)
         and source_commit != "0" * 40 and source_commit == event_sha,
         "dispatch commit must equal the exact requested source commit")
    need(isinstance(source_ci_run_id, str) and RUN_ID.fullmatch(source_ci_run_id),
         "source CI run ID must be a positive decimal integer")
    return {"version": tag[1:], "tag": tag, "source_commit": source_commit,
            "run_id": int(source_ci_run_id)}


def git_read(root, *args):
    env = {key: os.environ[key] for key in ("PATH", "SystemRoot", "PATHEXT") if key in os.environ}
    env.update(GIT_CONFIG_GLOBAL=os.devnull, GIT_CONFIG_NOSYSTEM="1",
               GIT_NO_REPLACE_OBJECTS="1", GIT_NO_LAZY_FETCH="1",
               GIT_ALLOW_PROTOCOL="", GIT_PROTOCOL_FROM_USER="0", GIT_OPTIONAL_LOCKS="0",
               GIT_TERMINAL_PROMPT="0", LC_ALL="C")
    try:
        result = subprocess.run(
            ["git", "-C", str(root), *args], stdin=subprocess.DEVNULL,
            stdout=subprocess.PIPE, stderr=subprocess.DEVNULL, timeout=20,
            check=True, env=env)
    except (OSError, subprocess.SubprocessError) as exc:
        raise Blocked("exact local Git metadata could not be verified") from exc
    need(len(result.stdout) <= 1024 * 1024, "Git metadata too large")
    return result.stdout


def parse_json(raw):
    def unique(pairs):
        result = {}
        for key, value in pairs:
            need(key not in result, "duplicate JSON key")
            result[key] = value
        return result

    def invalid_constant(_):
        raise Blocked("invalid JSON constant")

    try:
        value = json.loads(raw, object_pairs_hook=unique, parse_constant=invalid_constant)
    except (ValueError, UnicodeError, RecursionError) as exc:
        raise Blocked("invalid JSON receipt") from exc
    need(type(value) is dict, "JSON receipt must be an object")
    return value


def check_checkout(root, request):
    commit = request["source_commit"]
    need(git_read(root, "rev-parse", "--verify", "HEAD^{commit}").strip() == commit.encode(),
         "checked out commit differs from release intent")
    need(git_read(root, "rev-parse", "--verify", f"refs/tags/{request['tag']}^{{commit}}").strip()
         == commit.encode(), "tag does not point to the exact dispatch commit")
    # Local origin/main is fetched by the pinned checkout action, not proof
    # of remotely enforced branch protection. No network occurs here.
    git_read(root, "merge-base", "--is-ancestor", commit, "refs/remotes/origin/main")
    package = parse_json(git_read(root, "show", f"{commit}:package.json"))
    need(package.get("name") == "tori" and package.get("version") == request["version"],
         "committed Tori package version does not match stable tag")
    need(not git_read(root, "status", "--porcelain", "--untracked-files=all"),
         "source checkout is not clean")


def successful(record):
    return type(record) is dict and record.get("status") == "completed" and record.get("conclusion") == "success"


def positive_integer(value):
    return type(value) is int and 0 < value <= 9999999999999999999


def check_ci_run(request, run):
    need(successful(run), "source CI run is not completed successfully")
    need(positive_integer(run.get("id")) and run["id"] == request["run_id"]
         and run.get("head_sha") == request["source_commit"]
         and run.get("path") == ".github/workflows/check.yml"
         and run.get("head_branch") == "main" and run.get("event") == "push",
         "source CI run does not match exact main-push source workflow")
    head_repo = run.get("head_repository")
    need(type(head_repo) is dict and head_repo.get("full_name", "").casefold() == REPO.casefold(),
         "source CI run repository mismatch")
    attempt = run.get("run_attempt")
    need(positive_integer(attempt), "source CI attempt is missing or invalid")
    return attempt


def check_ci_jobs(request, attempt, body):
    need(type(body) is dict and type(body.get("jobs")) is list
         and type(body.get("total_count")) is int
         and body["total_count"] == len(body["jobs"]) == len(REQUIRED_JOBS),
         "source CI jobs missing, extra, or incomplete page")
    observed = set()
    for job in body["jobs"]:
        need(successful(job), "source CI job did not complete successfully")
        name = job.get("name")
        need(type(name) is str and name in REQUIRED_JOBS and name not in observed,
             "unexpected or duplicate source CI job name")
        need(positive_integer(job.get("run_id")) and job["run_id"] == request["run_id"]
             and positive_integer(job.get("run_attempt")) and job["run_attempt"] == attempt
             and job.get("head_sha") == request["source_commit"],
             "source CI job does not match exact run, attempt and commit")
        steps = job.get("steps")
        need(type(steps) is list and all(successful(step) for step in steps),
             "source CI step failed, skipped, or incomplete")
        names = [step.get("name") for step in steps]
        need(all(type(name) is str for name in names), "source CI step name invalid")
        need(len(names) == len(set(names)) and REQUIRED_JOBS[name] <= set(names),
             "source CI lacks required distinct steps")
        observed.add(name)


def check_held_report(report):
    expected = {
        "held_original_blob": 0, "held_path_unreviewed": 0, "exceptions_not_exactly_present": 0,
        "held_paths": 2809, "matched_supplements": 76, "matched_replacements": 15,
        "occupied_held_paths": 91, "absent_held_paths": 2718,
    }
    counts = report.get("counts") if type(report) is dict else None
    need(type(counts) is dict and report.get("status") == "clean"
         and all(type(counts.get(key)) is int and counts[key] == value for key, value in expected.items()),
         "held source asset review did not return the exact reviewed inventory")


def require_reviewed_native_pipeline():
    # Intentionally no alternate branch, env toggle, --force, or attestation
    # placeholder. The complete two-sided runtime, native build+sign+install
    # evidence producer and independent artifact promotion policy do not exist.
    # Replace this stop only with separately reviewed implementation.
    raise Blocked("native release remains unavailable: full two-sided backend, native signed install/launch evidence and final artifact provenance are unverified")


def context():
    return check_intent(
        event=os.environ.get("GITHUB_EVENT_NAME"), repository=os.environ.get("GITHUB_REPOSITORY"),
        ref=os.environ.get("GITHUB_REF"), event_sha=os.environ.get("GITHUB_SHA"),
        source_commit=os.environ.get("EXPECTED_SOURCE"), tag=os.environ.get("RELEASE_TAG"),
        source_ci_run_id=os.environ.get("SOURCE_CI_RUN_ID"))


def receipt(path):
    # Runner-owned temporary output from read-only GitHub API/source steps.
    # This is never a verifier of arbitrary downloaded receipt authority.
    with path.open("rb") as stream:
        raw = stream.read(1024 * 1024 + 1)
    need(len(raw) <= 1024 * 1024, "receipt exceeds size limit")
    return parse_json(raw)


def main(argv=None):
    parser = argparse.ArgumentParser(description=__doc__)
    sub = parser.add_subparsers(dest="command", required=True)
    sub.add_parser("intent")
    attempt = sub.add_parser("ci-attempt")
    attempt.add_argument("--run", required=True, type=Path)
    final = sub.add_parser("final")
    final.add_argument("--run", required=True, type=Path)
    final.add_argument("--jobs", required=True, type=Path)
    final.add_argument("--held", required=True, type=Path)
    args = parser.parse_args(argv)
    try:
        request = context()
        check_checkout(ROOT, request)
        if args.command == "intent":
            print(json.dumps({"status": "source-intent-only", "release_ready": False}))
            return 0
        number = check_ci_run(request, receipt(args.run))
        if args.command == "ci-attempt":
            print(number)
            return 0
        check_ci_jobs(request, number, receipt(args.jobs))
        check_held_report(receipt(args.held))
        require_reviewed_native_pipeline()
    except (Blocked, OSError, AttributeError, TypeError, KeyError) as exc:
        reason = str(exc) if isinstance(exc, Blocked) else "invalid or unavailable preflight input"
        print(json.dumps({"status": "blocked", "release_ready": False, "reason": reason}))
        return 2
    # Defensive independent denial even if the gate above later returns.
    print(json.dumps({"status": "blocked", "release_ready": False}))
    return 2


if __name__ == "__main__":
    raise SystemExit(main())
