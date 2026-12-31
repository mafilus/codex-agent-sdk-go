# CLAUDE.md

Shared repository instructions for coding agents.

## Universal Summary (Codex + Claude)

### Repository Facts

- Module: `github.com/mafilus/codex-agent-sdk-go`
- Primary package: `codexsdk`
- Go: `1.26+`
- Minimum Codex CLI: `0.103.0+` (see `version.go`)

### Core APIs

- One-shot: `Query(ctx, prompt, opts...)`
- Streaming input: `QueryStream(ctx, messages, opts...)`
- Stateful sessions: `NewClient()` + `Client`
- Lifecycle helper: `WithClient(ctx, fn, opts...)`
- Session metadata: `StatSession(ctx, sessionID, opts...)`
- Optional process lifecycle: `Client.(ProcessLifecycleProvider)` after Start;
  SDK owns one app-server --listen stdio:// process and one OS Wait. See README.md and
  the public ProcessLifecycle API documentation.
- Optional dynamic-tool response write boundary: handler context implements
  `ToolResponseReceipt`; discover with `ToolResponseWritten(ctx)` before wrapping
  the context. Await the receipt only after returning from the handler.
  Concrete clients advertise `SupportsToolResponseReceipt()` without extending Client.
- Cancellable channel input: `MessagesFromChannelContext(ctx, input)`; cancel
  the producer context when leaving a query early.

### Canonical Commands

```bash
go build ./...
go test ./...
go test -race ./...
make test-offline
go test -v -run TestQuery ./...
go test -tags=integration ./integration/...
golangci-lint run
```

### Architecture Facts

- `Query(...)` auto-selects backend (`exec` vs `app-server`) based on enabled option support.
- `QueryStream(...)` uses app-server semantics unless a custom transport is injected with `WithTransport(...)`.
- `Client.Start(...)` uses app-server transport semantics.
- Backend option capability policy lives in `internal/config/capability.go`.
- Individual native controls (`WithDisabledNativeTools`) use only exposed stock
  CLI switches. Do not patch/fork Codex for this task. Check CLI 0.171.0+ even if
  ordinary version checks are skipped; reject unknown switches, conflicting
  managed requirements and custom transports. Source mapping and bounded runtime
  qualification are in `docs/native-tool-controls.md`.
- Global availability (`WithToolAllowlist`) is unsupported by the current CLI
  protocol and MUST reject before any transport/process starts, even with custom
  transports or bypass permissions. Never substitute scoped filters, callbacks,
  prompts or sandbox settings for a global guarantee. See
  `docs/global-tool-policy.md` for the engine blocker and acceptance criteria.
- Availability allowlists (`WithSDKToolAllowlist`, `WithMCPServerAllowlist`,
  `WithMCPToolAllowlist`) cover SDK tools and configured MCP servers/tools, not
  native Codex tools. Empty policies deny everything in their scope. Availability
  policies require a new session. MCP policies inspect effective configuration
  before thread creation and reject custom transports, late server/profile
  overrides and global MCP status snapshots.

### Boundaries

Always:

- Follow nearby code patterns before introducing new patterns.
- Keep behavior changes covered by tests in the same PR.
- Keep docs aligned when public behavior changes (`README.md`, `doc.go`, and agent guidance docs).

Ask first:

- Adding exported API surface.
- Changing transport/protocol interfaces.
- Adding new third-party dependencies.

Never:

- Ignore returned errors.
- Store `context.Context` in structs.
- Bypass backend capability checks for options.

## Claude Modules

For Claude Code, load and follow these detailed modules:

@.claude/rules/project-overview.md
@.claude/rules/build-and-test.md
@.claude/rules/architecture.md
@.claude/rules/coding-conventions.md
@.claude/rules/boundaries.md

If guidance appears to conflict, prioritize:
1. `boundaries.md`
2. `coding-conventions.md`
3. the remaining modules
