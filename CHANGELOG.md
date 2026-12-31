# Changelog

## Unreleased

## v0.5.0 - 2026-12-31

- Add optional per-call write receipts for dynamic SDK tools via
  `ToolResponseWritten(ctx)`. Return from the handler before waiting.
  A successful native write confirms the complete response frame was written
  to the pipe. It does not confirm backend processing or task completion.
- Preserve the exclusive SDK tool boundary for Codex 0.179.0 and verify the
  receipt alongside tool authorization and model-visible output.

## v0.4.0 - 2026-12-21

- Restore `WithExclusiveSDKTools`, used by Strix's SDK-tool bridge, for exactly
  qualified Codex 0.179.0. Require an acknowledged isolated ephemeral thread with
  empty environments and explicit instructions. Exclude all backend tools,
  discovery/Code Mode wrappers, inherited instructions and backend MCP startup.
  Preserve application SDK tools and their existing authorization callbacks.
- Reject unqualified versions, custom transports, restored sessions, direct MCP
  server configuration and native plan mode under exclusive SDK tools. Block
  process-wide MCP status and unsolicited native approval/user-input requests;
  do not dispatch SDK calls before initialization. The global whitelist mode is
  unchanged. Add real-engine catalogue and forced-call regression checks.

- Prepare Codex CLI 0.179.0 as a compatibility candidate, with a reproducible
  qualification runner recording exact source/binary hashes, race checks,
  controlled real-CLI tests, lint and optional live model tests. Keep the
  general CLI minimum at 0.103.0 and the Go minimum at 1.26.0.
- Add an isolated Linux x86_64 preparation recipe with pinned archive hashes
  for both the CLI and its Code Mode host. Check the companion before
  qualification and record its identity; Luna 6 needs it for tool execution.
- Project generic exec `tool_call` items as tool attempts with their tool name
  and provenance, without inventing arguments or a result. Preserve supplied
  function outputs, hooks, subagent activity and collaboration state as system
  lifecycle messages instead of empty assistant text.
- Preserve exec diagnostics marked `severity="warning"` as system warnings;
  legacy and unrecognized error severities retain their error behavior.
- Clarify live plan-mode prompts for namespaced structured user-input tools;
  retain the actual callback, selected-answer and terminal-response assertions.
- Check distinct terminal turn IDs in live two-turn qualification, retain safe
  synthetic-token mismatch diagnostics and independently verify CLI context
  transport with a local Responses fixture.

- Validation: the offline race suite, controlled Codex 0.179.0 isolation and
  transport checks, opt-in boundaries and both lint configurations passed.
  The latest complete live-model campaign remains failed on exact token recall
  across two turns, despite later focused passes and verified context transport.
  The cause remains unresolved; this release does not claim complete live-model
  qualification or compatibility with untested newer CLI versions.

## v0.3.1 - 2026-12-04

- Update the MCP Go SDK to v1.9.0, `golang.org/x/sync` to v0.25.0 and SQLite
  to v1.64.0, together with the runtime/test dependency refresh.
- Keep `modernc.org/libc` at v1.80.1, the exact version required by SQLite
  v1.64.0, following SQLite's documented compatibility constraint.
- Preserve the Go 1.26.0 minimum.
- Clarify that only `StatSession` needs SQLite and that applications must
  explicitly register a driver; ordinary SDK imports do not include the driver
  in application binaries.

## v0.3.0 - 2026-12-01

### Tool controls

- Add `WithDisabledNativeTools` for individual backend-native disable switches,
  including shell, image viewing, web search, planning, user input, permissions,
  agents, image generation, sleep, plugin suggestions, context windows, deferred
  environment waiting and goals. Enforce CLI 0.171.0+, reject unsupported names
  and conflicting managed requirements, and clamp process/thread configuration
  overrides. No engine patch or permission-callback substitute is used.

- Add `WithToolAllowlist` as a fail-closed global policy request: all current
  backends and custom transports reject it with `ErrUnsupportedOption` before
  startup. An empty list means no tools, including native and planning tools;
  there are no exceptions or partial fallbacks. Tool-free inference remains
  blocked on exposing the engine's immutable global policy through app-server.
  Correct the documentation to distinguish this blocker from scoped filtering.

- Add exact availability allowlists for SDK dynamic tools, configured MCP
  servers and per-server MCP tools. Empty policies disable their entire scope;
  filters apply to advertisement and dispatch, and excluded inherited external
  servers are disabled before thread creation. MCP policies fail closed on
  configuration inspection errors and reject custom transports, late
  server/profile overrides and the global MCP status RPC. Native Codex tools
  and independently supplied plugin/app tools are outside these policies.
  Restored sessions are rejected because the CLI may reload persisted tools.
- Use `app-server --listen stdio://`, supported by the minimum CLI version,
  instead of the newer `--stdio` alias.

### Message provenance

- Preserve structural item and turn provenance in optional `MessageOrigin`
  fields on assistant and result messages, including unknown item type/ID and
  native terminal status. Keep existing content, tool mapping and error
  projection unchanged; do not copy raw event payloads into this metadata.

### Validation and compatibility

- The general CLI minimum remains 0.103.0. Individual native-tool disable
  controls require 0.171.0+ and enforce that check even when ordinary version
  checks are skipped. The global `WithToolAllowlist` policy remains unsupported
  and rejects startup; this release does not claim universal tool disablement.
- The implementation passed the complete default offline suite with the race
  detector and lint. Controlled CLI checks exercised SDK/MCP filtering with
  Codex 0.103.0 and 0.171.0, and native disablement with Codex 0.171.0. Fourteen
  native tools were disabled individually and unsolicited calls rejected;
  combined controls also completed through Query and QueryStream.
- CLI qualification used isolated homes/workspaces and a loopback Responses
  fixture, without credentials or a real model. It does not qualify every model
  catalog, hosted provider, plugin or native runtime. See
  [native control verification](docs/native-tool-controls.md#verification).

Update with:

```sh
go get github.com/mafilus/codex-agent-sdk-go@v0.3.0
```

## v0.2.3 - 2026-11-05

### Integration tests and CI

- Add explicit opt-in live tests using an externally supplied ChatGPT auth file
  and model; skip all live integration tests when credentials are not supplied.
- Add isolated Linux live scenarios for both query backends, streaming, multi-turn
  clients, SDK/MCP tools, cancellation and denied tools, plus offline gate checks.
- Run the integration opt-in boundary checks without credentials in public CI.
- Preserve the read-only sandbox when the live permission-mode test switches to
  `askAll`, with an offline regression check of the emitted RPC options.

### Internal lifecycle

- Remove the unused app-server mode from the exec-only `CLITransport`.
- Share transport/controller/session startup and cleanup across `Query`,
  `QueryStream` and `Client`, preserving their backend and completion rules.
- Release connection resources on startup failure, joining cleanup errors with
  the startup error while preserving optional process lifecycle observation.
- Align the reported SDK and app-server client versions with this release.

### Validation and limits

- The pre-release implementation passed all eight live scenarios, including
  both denied-tool cases, all 22 legacy integration tests, and the harness checks:
  50 tests and subtests passed, with no failures or skips, using the race detector.
- Independent final review accepted the tested candidate and received evidence
  with a bounded freeze verdict (`PASS_GEL_BORNE`).
- Live qualification is limited to Linux, Codex CLI 0.166.0 and `gpt-5.6-luna`,
  with a read-only checkout and hidden personal home. Reasoning effort was not
  overridden or independently observed. The release version metadata update
  follows that campaign; it does not represent another live execution.
- Token refresh behavior, other CLI/model/OS combinations and hosts without the
  external isolation guard are outside that qualification.

Update with:

```sh
go get github.com/mafilus/codex-agent-sdk-go@v0.2.3
```

## v0.2.2 - 2026-10-27

### Fixed

- Enforce tool permission policies before executing SDK dynamic tools, including
  explicit denials, callback failures, and updated input.
- Preserve native failed and interrupted turn status instead of reporting success.
- Make waiting RPC writes cancellable; cancellation during a write stops the
  transport to avoid reusing a partially written JSON frame.
- Preserve buffered RPC responses when the reader reaches EOF.
- Release pending control requests after serialization and send failures.
- Confine all memory-example operations and its final display to a pinned
  filesystem root, preserving exact file names and rejecting external symlinks.
- Omit command argument values from startup logs to avoid logging MCP secrets.
- Align the reported SDK and app-server client versions with this release.

### CI and documentation

- Run tests, lint, and typo checks on pushes to main with the latest stable Go.
- Keep correctness-focused lint checks and document the remaining ambiguity of
  MCP permission names containing `__`.
- Publish GitHub releases from version tags using the matching changelog entry.

### Validation and limits

- Offline tests with the race detector, randomized test order, targeted regression
  tests, build, lint, and scope-specific independent reviews passed.
- No live model backend qualification is claimed. MCP secret values can still
  appear in process arguments; only their startup logging is removed.
- MCP names containing `__` can still collide in permission callbacks and lists;
  avoid these names when relying on per-tool permissions.

Update with:

```sh
go get github.com/mafilus/codex-agent-sdk-go@v0.2.2
```

## v0.2.1 - 2026-10-26

### Dependencies

- Update the MCP Go SDK from `v1.3.0` to `v1.8.0`, including upstream
  security fixes and transport hardening.
- Update JSON Schema, Logrus, Testify, SQLite, and their transitive dependencies.
- Update `golang.org/x` dependencies while retaining the Go `1.26.0` minimum.

### Fixed

- Replace the removed Codex CLI `--full-auto` flag with explicit approval and
  sandbox settings, preserving the default workspace-write sandbox.
- Advertise in-process MCP server tools through the app-server dynamic-tool API
  so Codex can discover and call their SDK handlers.
- Fix Windows compilation of process lifecycle observation by using a portable
  zero value for `syscall.WaitStatus`.

Update with:

```sh
go get github.com/mafilus/codex-agent-sdk-go@v0.2.1
```

## v0.2.0 - 2026-10-26

### Fixed

- Completed `file_change` events now emit a `ToolResultBlock` matching the
  `Edit` or `Write` tool-use identifier. Previously, they emitted only a
  `ToolUseBlock`, leaving consumers without a tool completion result.
- File changes with status `failed` or `declined` now produce an error result.
  Started and updated events do not emit a completion result.

Regression tests cover Edit/Write lifecycle events, string and object change
kinds, failure statuses, and payloads without a status.

Update with:

```sh
go get github.com/mafilus/codex-agent-sdk-go@v0.2.0
```
