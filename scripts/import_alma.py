#!/usr/bin/env python3
"""Reconstruct or verify the small, pinned, text-only Alma import.

Reads only five reviewed text paths. Offline verification is the default workflow;
online retrieval is an explicit opt-in and each blob is size/hash checked before
any output is written. Never executes upstream code or downloads media.
"""
import argparse
import hashlib
import json
from pathlib import Path
import urllib.request

UPSTREAM = "https://github.com/yetone/alma"
REVISION = "4d1aee9d12f1e716472a132b5aed1176fd628243"
# path: (size, Git blob SHA-1, file SHA-256)
INPUTS = {
    "LICENSE": (1068, "f5a50156ae763f959f5ade367cc5fc746f9b2631", "749938219373286d16763a4a163c53dbbd0b90e8f4cba56857c965cef337671a"),
    "server-go/internal/bots/mentions.go": (6167, "709640cb3455005c1f35055c08112d4363915a2d", "16177e5f6b0f2f7fa962f297803233ca504d96d03b3b9344f07a05025c22e16a"),
    "server-go/internal/bots/mentions_test.go": (5136, "cd8127f4c6604c52f648b02a7ea388248158113e", "42b43c95f3ff4ab3189111ae4db78e7e418449f22d745883a9a4d12505a59a8a"),
    "server-go/internal/bots/registry.go": (55815, "c734aadabd327a91e0802e4700db0d7cc9d1b5b4", "f3508cbc8977afdc717b20e78c33c6b396eff51e7cf1d3bf0a8432635341bb4e"),
    "server-go/internal/bots/orchestrator.go": (47912, "101358e2a973090745720d7f7e70940dce13f76b", "7af271b707564be52ab6c540ab91f17ec5209a6caf9d268e53f16675f0b064a3"),
}


def hashes(data: bytes) -> tuple[str, str]:
    return (
        hashlib.sha1(b"blob " + str(len(data)).encode("ascii") + b"\0" + data).hexdigest(),
        hashlib.sha256(data).hexdigest(),
    )


class NoRedirect(urllib.request.HTTPRedirectHandler):
    def redirect_request(self, req, fp, code, msg, headers, newurl):
        raise ValueError("Unexpected redirect in pinned source retrieval")


def read_input(path: str, source_dir: Path | None) -> bytes:
    size, blob_id, sha256 = INPUTS[path]
    if source_dir is None:
        url = f"https://raw.githubusercontent.com/yetone/alma/{REVISION}/{path}"
        req = urllib.request.Request(url, headers={"User-Agent": "Tori-pinned-source-import/1"})
        with urllib.request.build_opener(NoRedirect).open(req, timeout=30) as response:
            if response.geturl() != url:
                raise ValueError(f"Unexpected redirect for {path}")
            data = response.read(size + 1)
    else:
        candidate = (source_dir / path).resolve()
        if not candidate.is_relative_to(source_dir.resolve()):
            raise ValueError(f"Source outside checkout: {path}")
        with candidate.open("rb") as f:
            data = f.read(size + 1)
    if len(data) != size or hashes(data) != (blob_id, sha256):
        raise ValueError(f"Pinned source does not match: {path}")
    data.decode("utf-8", errors="strict")
    return data


def lines(data: bytes, start: int, end: int) -> bytes:
    return b"".join(data.splitlines(keepends=True)[start - 1:end])


def formatted_test_excerpt(data: bytes) -> bytes:
    excerpt = lines(data, 1, 110)
    # Go 1.26 gofmt aligns these East Asian map keys differently than the
    # pinned upstream file. The only changes are three extra space bytes.
    pairs = [
        ('"磐石在吗":      {', '"磐石在吗":       {'),
        ('"@磐石二号 在吗":  {', '"@磐石二号 在吗":   {'),
        ('"@磐石二号 和磐石": {', '"@磐石二号 和磐石":  {'),
    ]
    for before, after in pairs:
        if excerpt.count(before.encode()) != 1:
            raise ValueError("Unexpected upstream test alignment")
        excerpt = excerpt.replace(before.encode(), after.encode())
    return excerpt


def material(sources: dict[str, bytes]) -> dict[str, bytes]:
    # The only integration test in mentions_test.go (lines 112-133) depends
    # on a complete server room fixture, deliberately outside this import.
    return {
        "LICENSE": sources["LICENSE"],
        "internal/bots/mentions.go": sources["server-go/internal/bots/mentions.go"],
        "internal/bots/mentions_upstream_test.go": formatted_test_excerpt(sources["server-go/internal/bots/mentions_test.go"]),
        "internal/bots/mention_helpers.go": (
            b"package bots\n\n"
            b"import (\n\t\"strings\"\n\t\"unicode\"\n)\n\n"
            + lines(sources["server-go/internal/bots/registry.go"], 1604, 1654)
        ),
        "internal/bots/mention_test_helpers_test.go": (
            b"package bots\n\n"
            + lines(sources["server-go/internal/bots/orchestrator.go"], 890, 896)
        ),
    }


def build_manifest(outputs: dict[str, bytes]) -> bytes:
    transformations = {
        "LICENSE": {"source": "LICENSE", "selection": "full byte-for-byte"},
        "internal/bots/mentions.go": {"source": "server-go/internal/bots/mentions.go", "selection": "full byte-for-byte"},
        "internal/bots/mentions_upstream_test.go": {"source": "server-go/internal/bots/mentions_test.go", "selection": "lines 1-110 inclusive; full-server integration test (112-133) omitted; three spaces added to match Go 1.26 gofmt"},
        "internal/bots/mention_helpers.go": {"source": "server-go/internal/bots/registry.go", "selection": "lines 1604-1654 inclusive, stdlib package/import header added"},
        "internal/bots/mention_test_helpers_test.go": {"source": "server-go/internal/bots/orchestrator.go", "selection": "lines 890-896 inclusive, package header added"},
    }
    manifest = {
        "upstream": UPSTREAM, "commit": REVISION,
        "license": "MIT", "license_scope": "selected imported source, not full Alma distribution",
        "inputs": {p: {"bytes": t[0], "git_blob_sha1": t[1], "sha256": t[2]} for p, t in INPUTS.items()},
        "outputs": {p: {**transformations[p], "bytes": len(d), "sha256": hashes(d)[1]} for p, d in outputs.items()},
    }
    return (json.dumps(manifest, indent=2, ensure_ascii=False) + "\n").encode("utf-8")


def main() -> None:
    parser = argparse.ArgumentParser(description=__doc__)
    source = parser.add_mutually_exclusive_group(required=True)
    source.add_argument("--source-dir", type=Path, help="Offline directory containing the five pinned source paths")
    source.add_argument("--fetch", action="store_true", help="Explicitly retrieve only the five pinned text files")
    parser.add_argument("--materialize", action="store_true",
                        help="Create missing imported output files; never overwrite a different file")
    args = parser.parse_args()
    output_root = Path(__file__).resolve().parent.parent
    data = {p: read_input(p, args.source_dir) for p in INPUTS}
    outputs = material(data)
    outputs["docs/UPSTREAM-IMPORT.json"] = build_manifest(outputs)
    # Validate every output before writing any, to avoid silently replacing edits.
    for path, expected in outputs.items():
        target = output_root / path
        if target.resolve() != target:
            raise ValueError(f"Symlink destination rejected: {path}")
        if target.exists():
            if target.read_bytes() != expected:
                raise ValueError(f"Output differs from pinned import: {path}")
        elif not args.materialize:
            raise ValueError(f"Missing imported output: {path}")
    if args.materialize:
        for path, expected in outputs.items():
            target = output_root / path
            if not target.exists():
                target.parent.mkdir(parents=True, exist_ok=True)
                with target.open("xb") as f:
                    f.write(expected)
    print(f"Verified {len(INPUTS)} pinned text inputs and {len(outputs)} output files for {REVISION}")


if __name__ == "__main__":
    main()
