#!/usr/bin/env python3
"""Qualify an explicit Codex 0.179.0 executable and retain bounded evidence.

Default: offline race suite, live opt-in boundaries, controlled CLI tests, lint.
Live tests require both explicit --live-auth-file and --live-model arguments.
"""

import argparse
import datetime
import hashlib
import json
import os
from pathlib import Path
import platform
import re
import shutil
import subprocess
import sys
import tempfile
import time

ROOT = Path(__file__).resolve().parents[1]
VERSION = "codex-cli 0.179.0"
LIVE_TESTS = [
    "TestLiveBackendS01Exec", "TestLiveBackendS02AppServer",
    "TestLiveBackendS03QueryStream", "TestLiveBackendS04TwoTurns",
    "TestLiveBackendS05SDKTool", "TestLiveBackendS06MCPTool",
    "TestLiveBackendS07Cancellation", "TestLiveBackendS08DeniedTools",
    "TestLiveBackendS08DeniedTools/sdk", "TestLiveBackendS08DeniedTools/mcp",
]
CLI_TESTS = ["TestExecEventsCLI", "TestTwoTurnsCLI", "TestDisabledNativeToolsCLI", "TestToolAllowlistsCLI", "TestExclusiveSDKToolsCLI"]
LEGACY_OFFLINE_SKIPS = ("TestWithClient_CallbackError", "TestWithClient_OptionsPassedToStart")


def sha256(path):
    with path.open("rb") as stream:
        return hashlib.file_digest(stream, "sha256").hexdigest()


def capture(args):
    return subprocess.check_output(args, cwd=ROOT, text=True, timeout=30).strip()


def source_manifest():
    names = subprocess.check_output(
        ["git", "ls-files", "--cached", "--others", "--exclude-standard", "-z"], cwd=ROOT
    ).decode().split("\0")
    return {name: sha256(ROOT / name) if (ROOT / name).is_file() else None
            for name in sorted(set(names)) if name}


def run_stage(output, name, args, env, required=(), allow_skips=False, timeout=600):
    print(f"Starting {name}", flush=True)
    started = time.monotonic()
    log = output / f"{name}.log"
    with log.open("x") as stream:
        try:
            code = subprocess.run(args, cwd=ROOT, env=env, stdout=stream,
                                  stderr=subprocess.STDOUT, timeout=timeout, check=False).returncode
        except subprocess.TimeoutExpired:
            code = 124
    outcomes = {}
    identified_outcomes = {}
    for line in log.read_text().splitlines():
        try:
            event = json.loads(line)
        except json.JSONDecodeError:
            continue
        if event.get("Test") and event.get("Action") in ("pass", "fail", "skip"):
            outcomes[event["Test"]] = event["Action"]
            identified_outcomes[(event.get("Package", ""), event["Test"])] = event["Action"]
    missing = [test for test in required if outcomes.get(test) != "pass"]
    skipped = [test for (_, test), action in identified_outcomes.items() if action == "skip"]
    unexpected_skips = [test for test in skipped
                        if allow_skips is not True and test not in (allow_skips or ())]
    passed = code == 0 and not missing and not unexpected_skips
    result = dict(name=name, command=args, exit_code=code, passed=passed,
                  elapsed_seconds=round(time.monotonic() - started, 3),
                  log=log.name, log_sha256=sha256(log), outcomes=outcomes,
                  test_results=[dict(package=package, test=test, action=action)
                                for (package, test), action in sorted(identified_outcomes.items())],
                  required_not_passed=missing, unexpected_skips=unexpected_skips)
    print(f"{name}: {'PASS' if passed else 'FAIL'} ({result['elapsed_seconds']}s)", flush=True)
    return result


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--cli", required=True, type=Path, help="explicit native Linux Codex executable")
    parser.add_argument("--output", required=True, type=Path, help="new evidence directory outside the checkout")
    parser.add_argument("--live-auth-file", type=Path, help="external ChatGPT auth.json; consumes account allowance")
    parser.add_argument("--live-model", help="explicit model identifier accessible to the account")
    args = parser.parse_args()
    if bool(args.live_auth_file) != bool(args.live_model):
        parser.error("--live-auth-file and --live-model must be supplied together")
    if args.live_model and not re.fullmatch(r"[A-Za-z0-9][A-Za-z0-9._:/-]*", args.live_model):
        parser.error("invalid live model identifier")
    if platform.system() != "Linux":
        parser.error("this qualification currently supports native Linux only")
    try:
        cli, output = args.cli.resolve(strict=True), args.output.resolve()
    except OSError:
        parser.error("candidate executable is unavailable")
    if output == ROOT or ROOT in output.parents:
        parser.error("evidence must be outside the SDK checkout")
    with cli.open("rb") as stream:
        if stream.read(4) != b"\x7fELF":
            parser.error("--cli must be a native executable, not a wrapper or fixture")
    try:
        version = capture([str(cli), "--version"])
    except (OSError, subprocess.SubprocessError):
        parser.error("candidate version check failed")
    if version != VERSION:
        parser.error(f"candidate requires exactly {VERSION}")
    host = cli.parent / "codex-code-mode-host"
    if not host.is_file() or not os.access(host, os.X_OK):
        parser.error("candidate requires executable sibling codex-code-mode-host; use the preparation script")
    host = host.resolve(strict=True)
    with host.open("rb") as stream:
        if stream.read(4) != b"\x7fELF":
            parser.error("the Code Mode host must be a native executable")
    install_manifest = cli.parent / "candidate-manifest.json"
    if install_manifest.is_file():
        manifest_data = json.loads(install_manifest.read_text())
        if manifest_data.get("version") != "0.179.0":
            parser.error("candidate installation manifest has a different version")
        identities = {entry["executable"]: entry["executable_sha256"] for entry in manifest_data["assets"]}
        if identities.get("codex") != sha256(cli) or identities.get("codex-code-mode-host") != sha256(host):
            parser.error("candidate executable identity differs from its installation manifest")
    if not shutil.which("golangci-lint"):
        parser.error("golangci-lint must be installed")
    auth = None
    if args.live_auth_file:
        auth = args.live_auth_file.resolve(strict=True)
        if auth == ROOT or ROOT in auth.parents:
            parser.error("live auth file must be outside the SDK checkout")
    output.mkdir(parents=True, exist_ok=False, mode=0o700)
    if install_manifest.is_file():
        shutil.copyfile(install_manifest, output / "candidate-manifest.json")
    manifest = source_manifest()
    manifest_file = output / "source-manifest.json"
    manifest_file.write_text(json.dumps(manifest, indent=2, sort_keys=True) + "\n")
    report = dict(candidate="0.179.0", started_at=datetime.datetime.now(datetime.timezone.utc).isoformat(),
                  source_commit=capture(["git", "rev-parse", "HEAD"]),
                  source_manifest_sha256=sha256(manifest_file),
                  source_status=capture(["git", "status", "--short"]),
                  cli_path=str(cli), cli_sha256=sha256(cli), cli_version=VERSION,
                  code_mode_host_path=str(host), code_mode_host_sha256=sha256(host),
                  go_version=capture(["go", "version"]), platform=platform.platform(),
                  requested_model=args.live_model, stages=[])
    # Never inherit an accidental opt-in. The offline fixture also shields the
    # default suite, whose historical tests otherwise discover the installed CLI.
    base = dict(os.environ)
    for key in ("CODEX_SDK_LIVE_AUTH_FILE", "CODEX_SDK_LIVE_MODEL", "CODEX_SDK_CLI_ALLOWLIST_PATH"):
        base.pop(key, None)
    offline = dict(base, PATH=str(ROOT / "scripts/test-fixtures") + os.pathsep + base.get("PATH", ""))
    native = dict(base, CODEX_SDK_CLI_ALLOWLIST_PATH=str(cli))
    stages = [
        ("offline", ["go", "test", "-json", "-race", "-count=1", "-timeout=3m", "./..."], offline, (), LEGACY_OFFLINE_SKIPS, 600),
        ("opt-in-boundaries", ["go", "test", "-json", "-race", "-count=1", "-tags=integration", "-timeout=2m", "./integration/..."], offline, ("TestLiveOptInBoundaries", "TestAllLiveEntryPointsAreGated"), True, 600),
        ("controlled-cli", ["go", "test", "-json", "-race", "-count=1", "-tags=codex_cli", "-timeout=3m", "-run", "^(" + "|".join(CLI_TESTS) + ")$", "./integration/..."], native, CLI_TESTS, False, 600),
        ("lint", ["golangci-lint", "run", "--timeout=10m"], base, (), False, 660),
        ("lint-tagged", ["golangci-lint", "run", "--build-tags=codex_cli,integration", "--timeout=10m"], base, (), False, 660),
    ]
    with tempfile.TemporaryDirectory(prefix="codex-179-pin-") as temp:
        if auth:
            Path(temp, "codex").symlink_to(cli)
            live = dict(base, PATH=temp + os.pathsep + base.get("PATH", ""),
                        CODEX_SDK_LIVE_AUTH_FILE=str(auth), CODEX_SDK_LIVE_MODEL=args.live_model)
            stages.append(("live", ["go", "test", "-json", "-race", "-count=1", "-tags=integration", "-timeout=20m", "./integration/..."], live, LIVE_TESTS, False, 1260))
        for name, command, env, required, skips, timeout in stages:
            report["stages"].append(run_stage(output, name, command, env, required, skips, timeout))
            (output / "report.json").write_text(json.dumps(report, indent=2) + "\n")
            if not report["stages"][-1]["passed"]:
                break
    report["source_unchanged"] = manifest == source_manifest()
    report["cli_unchanged"] = report["cli_sha256"] == sha256(cli)
    report["code_mode_host_unchanged"] = report["code_mode_host_sha256"] == sha256(host)
    passed = (len(report["stages"]) == len(stages) and all(s["passed"] for s in report["stages"])
              and report["source_unchanged"] and report["cli_unchanged"] and report["code_mode_host_unchanged"])
    report["status"] = ("PASS_LIVE_CANDIDATE" if auth else "PASS_LOCAL_CANDIDATE") if passed else "FAIL"
    report["live_qualification"] = "executed" if any(s["name"] == "live" for s in report["stages"]) else "not_executed"
    report["finished_at"] = datetime.datetime.now(datetime.timezone.utc).isoformat()
    (output / "report.json").write_text(json.dumps(report, indent=2) + "\n")
    print(f"{report['status']}: {output / 'report.json'}", flush=True)
    return 0 if passed else 1


if __name__ == "__main__":
    sys.exit(main())
