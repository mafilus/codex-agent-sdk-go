# Individual native tool controls

Implemented in the SDK using the standard Codex CLI/API, without engine changes.
Verified on 2026-12-01 against Codex CLI **0.171.0** and its tagged sources.

For a catalogue containing only the application's registered SDK tools, use
[WithExclusiveSDKTools](exclusive-sdk-tools.md) on qualified CLI 0.179.0. That
separate engine isolation mode does not depend on enumerating native disables.

## Usage

Disable selected native tools when starting a client:

```go
err := client.Start(ctx,
	codexsdk.WithDisabledNativeTools("exec_command", "view_image", "update_plan"),
)
if err != nil {
	return fmt.Errorf("start client with native tool controls: %w", err)
}
```

The same options work with `Query(ctx, prompt, opts...)` and
`QueryStream(ctx, messages, opts...)`. The caller closes a successfully started
client using the usual client lifecycle.

Names are exact and case-sensitive. An empty list does nothing. A family switch
removes the entire family, even when requested through one member's name. These
controls do not disable SDK tools or MCP tools that happen to share a name.
Pass the requested names in one call: repeated `WithDisabledNativeTools` options
replace the list, so the last call wins rather than appending to previous calls.

To combine every supported native switch with SDK-tool and configured-MCP
disablement, pass the following options to one of those APIs:

```go
opts := []codexsdk.Option{
	codexsdk.WithDisabledNativeTools(
		"shell", "view_image", "web_search", "update_plan",
		"request_user_input", "request_permissions", "multi_agent",
		"image_generation", "sleep", "request_plugin_install",
		"new_context", "wait_for_environment", "goals",
	),
	codexsdk.WithSDKToolAllowlist(),
	codexsdk.WithMCPServerAllowlist(),
}
```

This recipe covers the switches in the table below, SDK dynamic tools and
configured MCP servers, including inherited server configuration. **It does not
guarantee that every native tool is disabled for every model.** In particular,
`apply_patch` and model-selected Code Mode can remain available. See
[unsupported names](#unsupported-native-names) before relying on this recipe.
Independently supplied plugin/app tools are also outside this combination's
global guarantee.

### Empty-option behavior

The options intentionally have different empty-list semantics:

| Option call | Effect |
| --- | --- |
| `WithDisabledNativeTools()` | No native disable switches requested |
| `WithSDKToolAllowlist()` | Disable every SDK dynamic tool |
| `WithMCPServerAllowlist()` | Disable every configured MCP server, including inherited servers |
| `WithMCPToolAllowlist(nil)` or an empty map | Disable every configured MCP server through the per-server tool policy |
| `WithToolAllowlist()` or a nonempty global list | Reject startup; the standard backend protocol cannot enforce that global policy |

SDK/MCP availability allowlists require a new session and reject resume,
continue and fork. MCP allowlists also make `GetMCPStatus` unavailable because
the backend's global status snapshot may start excluded servers. Those are
constraints of the SDK/MCP options in the combined recipe; see the
[README's tool and MCP reference](../README.md#tool-and-mcp-options).

## Switch mapping

| Accepted names / family | Backend configuration |
| --- | --- |
| `shell`, `exec_command`, `write_stdin`, `shell_command`, `local_shell`, `container.exec` | `features.shell_tool=false` |
| `view_image` | `features.view_image=false` |
| `web_search`, `web.run` | `web_search="disabled"` (hosted and native search) |
| `update_plan` | `tools.update_plan.enabled=false` |
| `request_user_input`, `request_user_input_async`, `send_user_message_async` | `tools.experimental_request_user_input.enabled=false` |
| `request_permissions` | `features.request_permissions_tool=false` |
| `multi_agent`, `spawn_agent`, `send_input`, `resume_agent`, `wait_agent`, `close_agent`, `send_message`, `followup_task`, `interrupt_agent`, `list_agents` | `agents.enabled=false` and `features.multi_agent_v2=false` |
| `image_generation`, `imagegen`, `image_gen.imagegen` | `features.image_generation=false` |
| `sleep`, `clock.sleep` | `features.sleep_tool=false` |
| `request_plugin_install`, `list_available_plugins_to_install` | `features.tool_suggest=false` |
| `new_context`, `new_context_window`, `get_context_remaining` | `features.token_budget=false` |
| `wait_for_environment` | `features.deferred_executor=false` |
| `goals`, `get_goal`, `create_goal`, `update_goal` | `features.goals=false` |

The SDK forces `Query` onto app-server for these controls; `QueryStream` and
`Client` share the same implementation. It passes real TOML values to process
startup and typed values to thread configuration. A later raw leaf override
cannot re-enable a disabled native tool. Conflicting parent-table overrides and
legacy embedded profiles are rejected. Current Codex rejects legacy `profile =`
configuration; this SDK does not implement a profile-selection API.

The minimum native-control version check (0.171.0+) cannot be bypassed through
`WithSkipVersionCheck` or `CODEX_CLI_SKIP_VERSION_CHECK`. Custom transports are
rejected. Effective configuration and managed requirements are inspected before
thread creation. Requirements forcing a controlled feature on, or forbidding
the disabled web-search mode, abort startup. Inspection failures also abort.
Sandbox and approval modes are independent of these registration controls.

## Errors and precedence

For supported names, the selected native disable wins over an exact raw leaf
override regardless of functional-option order. For example,
`WithConfig(map[string]string{"features.view_image": "true"})` cannot re-enable
native image viewing when `WithDisabledNativeTools("view_image")` is also set.
Registration of a separate SDK tool remains governed by SDK tool policies.

| Condition | Failure point |
| --- | --- |
| Unknown name, unsupported name, custom transport, conflicting parent-table or legacy profile override | Option validation, before transport startup; `ErrUnsupportedOption` |
| CLI version is unknown or below 0.171.0 | Mandatory `codex --version` check, before launching app-server; `ErrUnsupportedOption` |
| Effective configuration cannot be read, or exposes an unsupported legacy embedded profile | Initialization, before thread creation |
| Managed requirements force a disabled feature on, disallow disabling web search, or cannot be inspected | Initialization, before thread creation |

Check errors returned by all startup/query APIs. Do not retry by dropping the
native controls, and do not treat a failed initialization as an active policy.
`errors.Is(err, codexsdk.ErrUnsupportedOption)` identifies local option/version
rejections; callers must also handle initialization errors returned through the
backend control protocol. An initialization error is not guaranteed to preserve
that sentinel through its wire representation.

## Unsupported native names

These requests return `ErrUnsupportedOption`; they are not silently ignored:

- `apply_patch`: registration depends on `model_info.apply_patch_tool_type`.
  `features.apply_patch_freeform=false` is not a universal disable switch.
- `code_mode`, `exec`, `wait`: the model's `tool_mode` can override Code Mode
  feature flags.
- Clock/current-time and asynchronous user-message tools selected through model
  metadata: their feature flags do not provide a universal off switch.
- `tool_search` and native MCP resource helpers: these are constructed according
  to the effective tool inventory/mode; this option has no universal off switch
  for them. MCP server policy remains available separately.
- The old `js_repl`/`js_repl_reset` tool names: the JS REPL flags are marked
  removed in 0.171.0; they do not establish control over Code Mode.
- Unknown or future names.

Consequently this is not a global allowlist. `WithToolAllowlist` continues to
reject all startup because the standard protocol does not expose a global
engine-enforced policy.

## Verification

The opt-in test `TestDisabledNativeToolsCLI` uses the real Codex 0.171.0 process,
an isolated temporary home/workspace, and a loopback Responses fixture. It uses
no credentials or real model. It first proves the native tools are exposed with
their switches enabled, then disables each of these 14 tools individually:

`exec_command`, `write_stdin`, `view_image`, `update_plan`, `request_user_input`,
`request_permissions`, `spawn_agent`, `web_search`, `sleep`, `new_context`,
`get_context_remaining`, `get_goal`, `create_goal`, `update_goal`.

For each disabled tool, its definition must be absent and an unsolicited
function call must return the engine's `unsupported call` response. The shell
attempt must not write its marker and the user-input callback must not run.
The fixture uses danger-full-access/bypass permissions, so an approval or
sandbox denial cannot satisfy the oracle. Hosted web search is checked through
outgoing tool definitions; the injected local function call does not simulate
execution by a hosted search provider.

Combined controls are also exercised through `Query` and `QueryStream`; both
complete successfully with an empty inventory for this fixture's model. This
does not prove an empty inventory for other model catalogs, particularly models
that supply `apply_patch` or Code Mode. Image-generation providers, populated
plugin suggestions, deferred environments, V2 agent runtimes and async input
metadata are covered by source mapping/configuration tests, not by instantiated
runtime fixtures in this campaign. No production or real-model qualification is
claimed.

```bash
CODEX_SDK_CLI_ALLOWLIST_PATH=/path/to/codex \
  go test -race -tags=codex_cli -run '^TestDisabledNativeToolsCLI$' -v ./integration
```

This test skips when `CODEX_SDK_CLI_ALLOWLIST_PATH` is absent. A skip is not a
qualification result. Use a stock Codex executable, not the SDK's synthetic
offline fixture. To check the SDK and synthetic transport regressions separately:

```bash
make test-offline
```

The complete default offline suite with the race detector and the lint check
also passed during the 2026-12-01 implementation. This documentation update does
not constitute a new runtime qualification.

## Backend sources

- [Native registry construction and hosted selection](https://github.com/openai/codex/blob/rust-v0.171.0/codex-rs/core/src/tools/spec_plan.rs)
- [Model-selected tool mode](https://github.com/openai/codex/blob/rust-v0.171.0/codex-rs/core/src/tools/mod.rs)
- [Feature definitions and removed flags](https://github.com/openai/codex/blob/rust-v0.171.0/codex-rs/features/src/lib.rs)
- [Agent-version resolution and configuration](https://github.com/openai/codex/blob/rust-v0.171.0/codex-rs/core/src/config/mod.rs)
- [Managed features override configured values](https://github.com/openai/codex/blob/rust-v0.171.0/codex-rs/core/src/config/managed_features.rs)
- [Goal tool visibility](https://github.com/openai/codex/blob/rust-v0.171.0/codex-rs/ext/goal/src/runtime.rs)
