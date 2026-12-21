# Global tool policy

Status: **WithToolAllowlist remains blocked for the general global policy below.**
Verified against the SDK sources and upstream Codex `rust-v0.171.0` sources on
2026-12-01. The SDK's scoped availability filters do not satisfy global tool
disablement.

CLI 0.179.0 also supplies a narrower isolated dynamic-only mode. The restored
[WithExclusiveSDKTools](exclusive-sdk-tools.md) uses it for application-owned SDK
tools, including usable inference with an empty SDK set. It excludes every
native/backend tool rather than selecting arbitrary native tools. This does not
change the `WithToolAllowlist` API or its startup guard described below.

Individual stock-backend switches are implemented separately as
`WithDisabledNativeTools`; see [native controls](native-tool-controls.md).
They permit useful conversations with selected native tools removed, without
changing Codex. They do not turn the global `WithToolAllowlist` guard into a
working universal policy: model-selected tools without a disable switch remain
outside those individual controls.

## Required behavior

An explicit global allowlist must control every tool: native function and
freeform tools, planning, user interaction, code execution, filesystem access,
agents, hosted search, SDK tools, MCP tools/resources and independently supplied
plugin/app tools. An empty list means no exceptions. Excluded MCP servers must
not start. Changes to approval or sandbox modes cannot widen the list.

The model must receive no excluded tool definitions, and an unsolicited call
to an excluded tool must fail before any handler or side effect. Filtering tool
definitions alone is insufficient.

## Engine blocker

Codex 0.171.0 has an internal startup ceiling:

- [`ToolPolicy`](https://github.com/openai/codex/blob/rust-v0.171.0/codex-rs/ext/extension-api/src/tool_policy.rs)
  accepts `allowed_tools: Some(vec![])` to permit no tools. The Rust host supplies
  it through `ExtensionDataInit` before thread startup.
- [`build_tool_router`](https://github.com/openai/codex/blob/rust-v0.171.0/codex-rs/core/src/tools/spec_plan.rs)
  uses `session.tool_policy` for native and external tool construction and
  filters hosted tools through that policy.
- [`ToolRegistry`](https://github.com/openai/codex/blob/rust-v0.171.0/codex-rs/core/src/tools/registry.rs)
  refuses registrations outside the policy.
- [`ThreadStartParams`](https://github.com/openai/codex/blob/rust-v0.171.0/codex-rs/app-server-protocol/src/protocol/v2/thread.rs)
  does not expose this global policy to JSON-RPC clients. `dynamicTools` adds
  tools; it does not replace the native inventory.

The Go SDK communicates over this JSON-RPC protocol. An unknown `allowedTools`
or `tools` field can be ignored by the CLI and cannot establish enforcement.
SDK callbacks are not a mandatory execution boundary for native/hosted tools.
Per-feature flags and hooks are also not a universal policy: hook payloads may
be absent for some tool types, and hosted tools need their own construction
filter. These mechanisms cannot substitute for the engine ceiling.

## Current SDK guard

`WithToolAllowlist()` requests zero tools. A nonempty list requests exact global
availability. Either request returns `ErrUnsupportedOption` before any transport
or process starts, on `Query`, `QueryStream` and `Client.Start`. Custom transports
are rejected too. SDK registration, permission callbacks and bypass modes cannot
override this check. There is no fallback to the scoped filters.

This is a safety guard, **not an implementation of usable tool-free inference**.
Omitting the global policy does not activate this guard. Existing scoped filters
remain explicitly limited to their named categories.

## Missing backend capability for global support

The current work is SDK-only. No Codex patch/fork is authorized or implemented.

Expose an immutable, versioned global policy through the engine startup
protocol; apply it before tool construction, hosted-tool selection and MCP
startup; and acknowledge the exact policy actually applied. The SDK must reject
missing, incompatible or mismatched acknowledgments before creating a thread
or sending a prompt. A version string or an ignored request field is not proof
of support. Resuming/forking must not restore a broader policy.

Qualification must use the actual supporting engine with a controlled model
backend: assert an empty tool inventory for the empty list, then send unsolicited
native/function/freeform/tool-namespace calls and check that no handler runs,
no server starts and no effect occurs. Include unknown future tool names,
permission-mode changes, SDK registration, inherited MCP configuration,
plugins/apps, streaming and multi-turn sessions. Synthetic transport tests and
the existing scoped-filter campaign cannot establish this engine guarantee.
