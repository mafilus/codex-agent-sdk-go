# Codex CLI 0.179.0 compatibility candidate

SDK v0.4.0 includes the compatibility changes described here. Codex **0.179.0** is a candidate for an application pin. The
general CLI minimum remains 0.103.0; native disable controls still require
0.171.0+. Neither minimum establishes compatibility with every newer release.

## Runtime behavior

`Query` normally uses `codex exec --json`. Options needing a persistent protocol
select app-server; `QueryStream` and `Client` also use app-server. The candidate
uses the existing `initialize`, `thread/start`, `thread/resume`, `thread/fork`,
`turn/start` and `turn/interrupt` contracts.

Codex 0.178.0 added exec events retained by 0.179.0. Their SDK projections are:

| Exec item | SDK projection |
| --- | --- |
| `tool_call` | `AssistantMessage` with one `ToolUseBlock`, the original tool name and ID, empty input, and `MessageOrigin` |
| `function_call_output` | `SystemMessage`, subtype `<event>.function_call_output` |
| `hook_prompt` | `SystemMessage`, subtype `<event>.hook_prompt` |
| `sub_agent_activity` | `SystemMessage`, subtype `<event>.sub_agent_activity` |
| `collab_tool_call` | `SystemMessage`, subtype `<event>.collab_tool_call` |
| `error` with `severity="warning"` | `SystemMessage`, subtype `warning` |
| Legacy `error`, or an unrecognized severity | Existing assistant error projection |

For system lifecycle messages, `Data` retains the normalized event envelope,
including `item`, event type, identifiers and any agent states. Data may contain
backend text; it is not sanitized for publication. These messages are observable
facts, not SDK tool dispatch requests. A named function output is not a new
invocation. Generic tool attempts contain no raw arguments or outputs in Codex;
the SDK does not manufacture a `ToolResultBlock` on their completion. Use the
event type in `MessageOrigin` to distinguish start from completion.

An interrupted tool or subagent can report activity without a successful
terminal result. Consumers must await `ResultMessage` and inspect `IsError`;
neither an item completion nor a warning establishes successful generation.
Existing handling of assistant text, supported tool results and unknown future
items is retained.

`WithOnUserInput` registers a handler; the model must still invoke a structured
user-input tool. Recent CLIs expose the synchronous tool as
`message_user.request_user_input`. Plan-mode qualification explicitly asks for
tool discovery/invocation rather than an ordinary text question, and still
requires the real callback and a successful terminal response. Registration or
a text question alone does not satisfy those tests.

## Select an exact executable

Keep the candidate separate from the installed CLI and provide its absolute path
to every newly created SDK query/client:

```go
opts := []codexsdk.Option{
    codexsdk.WithCliPath("/opt/codex/0.179.0/codex"),
    codexsdk.WithModel("gpt-6-luna"),
}
```

`WithCliPath` selects a file, not a version constraint. Keep that file immutable
and verify its version and SHA-256 when preparing the application. This does not
change the model or executable of already running clients.

For Linux x86_64, use the preparation script to download the official CLI and
Code Mode host from the exact 0.179.0 release. Both archive SHA-256 values are
pinned in the script. It writes canonical sibling executables `codex` and
`codex-code-mode-host`, plus their identities in `candidate-manifest.json`.
It requires a new output directory and changes no global configuration or PATH.

```sh
python3 scripts/prepare-codex-0.179.0.py --output /path/to/candidates/codex-0.179.0
```

`--archive-dir /path/to/cache` can reuse downloaded archives under their official
names; their hashes are checked in either case. Archive hashes are distinct from
executable hashes. Digest verification establishes byte identity against pinned
release metadata, not a publisher-signature verification. Preparation requires
Python 3.11+ and network access unless both archives are already cached.

**Luna 6 requires the companion host for tool use.** Its model catalog selects
`code_mode_only`. With only the main CLI executable, plain text turns can pass
while SDK/MCP handlers never run. On this candidate, adding the matching host
made the previously failing live SDK-tool scenario pass. Keep the two executables
together when copying or deploying the candidate. The qualifier checks the
companion before starting, records its hash, and checks both executable hashes
again after the campaign. When present, it also verifies and copies the
preparation manifest. A bare main executable is not a complete Luna 6 test setup.

## Reproduce the qualification

Prerequisites: native Linux, Python 3.11+, Go 1.26+, `golangci-lint`, the SDK
checkout and a native Codex 0.179.0 executable. Go dependencies may require
network access. The evidence output must be a new directory outside the checkout.

Local checks use isolated temporary Codex homes and a loopback Responses fixture;
they require no credentials or real model. Inherited live opt-in variables are
removed. The general race suite runs against the repository's synthetic CLI.

```sh
python3 scripts/qualify-codex-0.179.0.py \
  --cli /opt/codex/0.179.0/codex \
  --output /path/to/evidence/codex-0.179.0-local
```

To additionally exercise a real ChatGPT account and model, explicitly supply an
auth file outside the checkout and an accessible model. This consumes the
account's Codex allowance. The harness copies credentials into private temporary
homes, checks that the original file is unchanged, and withholds raw backend
errors from test diagnostics. Token refresh in a working copy may still affect
the account session. No credentials or credential hashes belong in evidence.

```sh
python3 scripts/qualify-codex-0.179.0.py \
  --cli /opt/codex/0.179.0/codex \
  --output /path/to/evidence/codex-0.179.0-live \
  --live-auth-file /private/path/auth.json \
  --live-model gpt-6-luna
```

The runner records `report.json`, source-file hashes in `source-manifest.json`,
and a log for every executed gate. It pins the native executable for both
controlled and live tests. The receipt includes source commit plus dirty source
hashes, CLI version/hash and companion-host hash, Go version, requested model,
command exit codes,
individual test outcomes and log hashes. Source and binary hashes are compared
again after the run. The live harness also records observed models where
available; requested model and observed model are separate evidence.

| Gate | Required outcome |
| --- | --- |
| Default suite | Race detector, no failures or unexpected skips; synthetic CLI |
| Live opt-in boundaries | Boundary checks pass; live cases skip without credentials |
| Controlled native CLI | Real exec tool attempt/final text, two-turn context transport and distinct terminals, SDK/MCP filtering, 14 native disables, Query/QueryStream; no skips |
| Lint | Default and `codex_cli,integration` build-tag configurations pass |
| Optional live suite | All eight release scenarios, both denied-tool cases and all selected legacy integration tests pass; no skips |

`PASS_LOCAL_CANDIDATE` covers local gates only. `PASS_LIVE_CANDIDATE` additionally
requires the live gate, including actual SDK/MCP handler execution, two turns,
streaming input and bounded cancellation. A missing, skipped or failed required
scenario cannot yield a passing receipt. A failure stops subsequent gates and
leaves the executed logs for diagnosis. Keep earlier failed receipts when rerunning
into a new output directory.

Two pre-existing default-suite placeholders always skip:
`TestWithClient_CallbackError` and `TestWithClient_OptionsPassedToStart`. The runner
records these exact exceptions; it does not count them as coverage. Any other
default-suite skip fails the gate. The opt-in boundary gate intentionally skips
the live tests, while controlled CLI and opted-in live gates permit no skips.

## Limits and acceptance

Qualification applies to the recorded SDK source, CLI binary, Linux platform,
account and requested/observed model. The live suite exercises exec, app-server,
streaming input, two turns, SDK/MCP execution, cancellation and permission denial.
It does not establish exhaustive coverage of every configuration or protocol API.
In particular, resume/fork, all structured-output shapes, every model, external
hosted MCP startup/reconnection, managed human checkpoints and every sandbox
deployment remain outside the eight-scenario live gate.

The CLI's `isolatedDynamicTools` mode is exposed through
[WithExclusiveSDKTools](exclusive-sdk-tools.md), separately from the native
disable switches. This mode permits only application-registered SDK tools and
requires its own acknowledgment and controlled-engine qualification.
`WithToolAllowlist` continues to reject startup as documented.

A failed exact-token recall remains a failed live scenario even when both turns
complete successfully. The live test checks distinct turn identifiers and logs
only structural fields and synthetic probe tokens on mismatch. The controlled
two-turn test independently checks transport of the first input (or its server
response reference) and delivery of distinct terminal responses. A passing local
transport check does not establish reliable recall by a remote model.

A passing receipt prepares this version for an application-specific adoption
decision. It does not publish an SDK release, update downstream dependencies or
replace a deployed executable. Preserve receipts in durable storage. The runner's
temporary symlink and test homes clean themselves up; remove the separately
downloaded archive/binary only after preserving their version and hashes.

## Protocol references

- [Codex 0.179.0 release](https://github.com/openai/codex/releases/tag/rust-v0.179.0).
- [Exec event definitions at rust-v0.179.0](https://github.com/openai/codex/blob/rust-v0.179.0/codex-rs/exec/src/exec_events.rs).
- [Thread protocol at rust-v0.179.0](https://github.com/openai/codex/blob/rust-v0.179.0/codex-rs/app-server-protocol/src/protocol/v2/thread.rs).
- [Live harness and its boundaries](../README.md#opt-in-live-backend-tests).
