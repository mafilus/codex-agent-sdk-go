# Options: current tool controls and historical changes

## Current tool controls

The [tool-control documentation index](docs/README.md) separates the current
mechanisms and their scopes:

- [`WithDisabledNativeTools`](docs/native-tool-controls.md): implemented native
  disable switches, with names/families, required CLI version, combined SDK/MCP
  examples, initialization failures and qualification limits.
- [SDK and MCP availability allowlists](README.md#tool-and-mcp-options): restrict
  SDK tools and configured MCP servers/tools; their empty-list behavior differs
  from the native-disable option.
- [`WithToolAllowlist`](docs/global-tool-policy.md): the global policy request
  is currently rejected before startup, because the standard protocol does not
  expose the required global engine policy.

## Historical unsupported-option removal

Date context: February 20, 2026 (`codex-cli 0.103.0`)

The February 2026 cleanup removed options that were unsupported on both built-in
backends (`exec` and `app-server`). The sections below describe that historical
cleanup; they are not the current tool-control support matrix.

### Removed From Public API

The following constructors were removed from `options.go`:

- `WithThinking`
- `WithMaxBudgetUSD`
- `WithMCPConfig`
- `WithSandboxSettings`
- `WithFallbackModel`
- `WithBetas`
- `WithSettings`
- `WithMaxBufferSize`
- `WithUser`
- `WithAgents`
- `WithSettingSources`
- `WithPlugins`
- `WithEnableFileCheckpointing`

Their backing fields were also removed from `CodexAgentOptions` (`internal/config/options.go`).

### Example Cleanup

Examples that depended on removed options and no longer represented supported behavior were removed from test discovery by deleting their `main.go` entrypoints:

- `examples/agents/main.go`
- `examples/filesystem_agents/main.go`
- `examples/plugin_example/main.go`
- `examples/setting_sources/main.go`

### Rewritten Examples

These examples were kept but updated to use supported behavior:

- `examples/extended_thinking/main.go`
  - now demonstrates `WithEffort` (supported) instead of removed thinking controls.
- `examples/max_budget_usd/main.go`
  - now demonstrates client-side soft budget logic using `ResultMessage.Usage` token counts.
- `examples/stderr_callback/main.go`
  - removed unsupported startup flags and still demonstrates stderr callback capture.

### Remaining Important Caveat

`WithExtraArgs` remains available for `Query(...)` when it stays on the `exec` backend.
It is still unsupported on `app-server` paths (`Client.Start`, `QueryStream`, or `Query` when routed to app-server).
