# Option Changes (Unsupported Options Removed)

Date context: February 20, 2026 (`codex-cli 0.103.0`)

This SDK removed options that were unsupported on both built-in backends (`exec` and `app-server`).

## Removed From Public API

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

## Example Cleanup

Examples that depended on removed options and no longer represented supported behavior were removed from test discovery by deleting their `main.go` entrypoints:

- `examples/agents/main.go`
- `examples/filesystem_agents/main.go`
- `examples/plugin_example/main.go`
- `examples/setting_sources/main.go`

## Rewritten Examples

These examples were kept but updated to use supported behavior:

- `examples/extended_thinking/main.go`
  - now demonstrates `WithEffort` (supported) instead of removed thinking controls.
- `examples/max_budget_usd/main.go`
  - now demonstrates client-side soft budget logic using `ResultMessage.Usage` token counts.
- `examples/stderr_callback/main.go`
  - removed unsupported startup flags and still demonstrates stderr callback capture.

## Remaining Important Caveat

`WithExtraArgs` remains available for `Query(...)` when it stays on the `exec` backend.
It is still unsupported on `app-server` paths (`Client.Start`, `QueryStream`, or `Query` when routed to app-server).

## Exclusive SDK tools

`WithExclusiveSDKTools()` exposes only tools registered with `WithSDKTools`.
It removes native execution tools, utility tools, skills tools and inherited
external MCP servers from the model catalog. Empty tool lists remain empty.
The SDK initializes the thread and every turn with `environments: []`, disables
independent tool sources, and disables each effective inherited MCP server
before starting the thread. Explicit `WithMCPServers` is incompatible.

This mode is qualified on **Codex CLI 0.146.1** and rejects other CLI versions,
even when ordinary version checking is skipped. Codex 0.171.0 exposes native
tools independently of an empty environment list. Additional versions require
separate implementation and inventory qualification. Custom transports remain
responsible for enforcing their own tool catalog.
