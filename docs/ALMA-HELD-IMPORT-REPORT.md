# Held import inventory report

This optional report checks **known held original Git objects and held paths**
from Tori's pinned Alma source import. It is an additive metadata diagnostic,
not a copyright scan, source-import approval, removal tool or merge/deploy gate.
The existing positive source-import verifier and CI are unchanged.

Run in a local Tori checkout with Python 3 and Git, selecting the full current
HEAD commit explicitly:

```sh
python3 tools/report_held_import.py --head "$(git rev-parse --verify HEAD)"
python3 -m unittest discover -s tools -p test_report_held_import.py
```

The report checks committed HEAD only, not untracked, unstaged or staged
worktree changes. It rejects a mismatched/invalid HEAD and unavailable metadata.
It reads Git tree metadata (including directory objects) and only the fixed
held-manifest, receipt and policy text blobs from that exact commit. The policy, held parts and supplement
receipts have expected Git object IDs checked before text is read; changed
metadata is reported incomplete, not opened. The report code does not open
held source, media, audio, file payloads or user configuration. Use only an
explicitly trusted local Tori repository. Metadata subprocess stdout is
bounded at 8 MiB plus one detection byte,
with a 30-second deadline and child cleanup; stderr is discarded. If output
is oversized, times out, fails to reach normal EOF or cannot be verified,
report incomplete. The report
performs no file writes, intended network fetches, app/tool execution or
content reconstruction. The Git invocation disables lazy
fetches and transport protocols and ignores inherited global/system Git config
and routing environment. The pipe reader uses a bounded raw reader thread,
not selectors. Child-group termination is POSIX-only: actual Linux was tested,
macOS is unverified, and non-POSIX invocation reports platform_unverified before
starting Git. Git itself may read repository-local configuration,
includes and alternates; this is a trusted-local-repository boundary, not a
syscall/network isolation guarantee. The report neither opens those config
files itself nor exposes their contents or Git stderr. A malformed or unavailable
repository reports incomplete.

A held path with an unreviewed object (including a directory at the exact
held path), or an original held blob appearing at another tracked path, is
reported for review. The tracked-entry count excludes directory objects; a
separate directory count describes the metadata coverage. The initial
exception ledger pins only the 76 existing supplemental objects (3 non-audio data, 73 Lucide source)
via their specific receipts, and 15 existing brand replacement paths and exact
Git object IDs/modes, independently checked on merge #4 at
`1890f7bce11030fb59e3fd58708b7a458b848c8e`. These are provenance observations,
not a new right or authorization. An exception is matched only by the specific
path, mode and blob ID. Moving a supplemental original blob to a new path,
changing a replacement or changing its mode requires review. Removing an
exception is counted but is not itself a held reintroduction. No broad
allowlist applies to future Tori additions; unrelated new files are not denied
by this specific report. Any future exception change needs separate review and
accurate provenance documentation.

Output is deterministic JSON with counts only, no individual paths or payloads:
- `clean`: no known held-path/blob reintroduction was detected.
- `review`: one or more known held-path/blob findings need independent review.
- `incomplete`: metadata could not be verified (exit 2).

Both complete statuses use exit 0 because the check is report-only. Exit 0 or
"clean" does **not** establish licensing, privacy, attribution, original creation
or safety. A differently encoded, modified, new or embedded artifact may not
match a known held path/blob. This is not a broad inventory of all future files,
a malware scanner, or a worktree check. Do not use this result to authorize
releases, live services, or unreviewed content. Keep the independent held-source
review and theme provenance/rights limitations in place.

The policy itself and held-part/supplement receipt Git IDs, digests and
counts are fixed for the reviewed snapshot. Changing these records cannot by
itself prove an upstream grant. Keep
the original upstream pin, notices, existing positive verifier and source-only
boundaries intact.
