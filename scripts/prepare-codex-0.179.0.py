#!/usr/bin/env python3
"""Prepare an isolated Linux x86_64 Codex 0.179.0 CLI and Code Mode host.

No global installation or PATH/configuration changes. Release archive hashes are
pinned below. --archive-dir optionally reuses already downloaded archives.
"""

import argparse
import hashlib
import json
from pathlib import Path
import platform
import shutil
import tarfile
import tempfile
import urllib.request

ASSETS = (
    ("codex-x86_64-unknown-linux-musl", "codex", "8b465d21c85547983e2b4c789f5c05075b746fcff7cd67455b65481c78c93e74"),
    ("codex-code-mode-host-x86_64-unknown-linux-musl", "codex-code-mode-host", "38d6eed0a9bd7c7aad9d038c9a9c3bad36edf669b9523aec4723abef11b3763a"),
)
BASE_URL = "https://github.com/openai/codex/releases/download/rust-v0.179.0/"


def sha256(path):
    with path.open("rb") as stream:
        return hashlib.file_digest(stream, "sha256").hexdigest()


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--output", type=Path, required=True, help="new isolated installation directory")
    parser.add_argument("--archive-dir", type=Path, help="optional cache of the exact official archive names")
    args = parser.parse_args()
    if platform.system() != "Linux" or platform.machine() != "x86_64":
        parser.error("this preparation recipe is pinned to Linux x86_64")
    output = args.output.resolve()
    output.mkdir(parents=True, exist_ok=False, mode=0o700)
    receipts = []
    # A failed preparation retains its partial directory for inspection. The
    # qualifier checks both executables and verifies the manifest when present.
    with tempfile.TemporaryDirectory(prefix="codex-179-download-") as temp:
        for member, target, expected in ASSETS:
            name = member + ".tar.gz"
            cached = args.archive_dir / name if args.archive_dir else None
            archive = cached if cached and cached.is_file() else Path(temp) / name
            url = BASE_URL + name
            if archive != cached:
                print(f"Downloading {name}", flush=True)
                urllib.request.urlretrieve(url, archive)
            if sha256(archive) != expected:
                raise SystemExit(f"archive SHA-256 mismatch: {name}")
            destination = output / target
            with tarfile.open(archive) as source:
                entry = source.getmember(member)
                if not entry.isfile():
                    raise SystemExit(f"expected regular executable in {name}")
                with source.extractfile(entry) as stream, destination.open("xb") as result:
                    shutil.copyfileobj(stream, result)
            destination.chmod(0o755)
            receipts.append(dict(archive=name, url=url, archive_sha256=expected,
                                 executable=target, executable_sha256=sha256(destination)))
    manifest = dict(version="0.179.0", target="x86_64-unknown-linux-musl", assets=receipts)
    (output / "candidate-manifest.json").write_text(json.dumps(manifest, indent=2) + "\n")
    print(output / "codex", flush=True)


if __name__ == "__main__":
    main()
