# Exclusive SDK tools on Codex 0.179.0

## Contract and integration

`WithExclusiveSDKTools()` preserves the API consumed by Strix's kernel. Codex
may advertise and dispatch only tools registered with `WithSDKTools`, intersected
with any existing SDK-tool availability filter. No backend tool or discovery
wrapper may be advertised or executed: this includes `exec`, `wait`,
`apply_patch`, shell, environment information, settings, agents, native user
interaction, hosted search, MCP resource helpers and plugin/app tools. Clock
tools are also excluded; the caller can register a clock SDK tool if needed.
An empty SDK tool set is usable inference with no tools.

Strix keeps ownership of its mixed catalogue, configuration and MCP bridge. Its
`buildCodexSDKTools` presents that catalogue as SDK dynamic tools. Those bindings
remain available; inherited backend MCP servers must never start. This change
does not modify Strix, its dependency pin, or `WithToolAllowlist`.

## Backend boundary and feasibility

The older Strix-consumed SDK pin implemented this API for exactly CLI 0.146.1
using an empty environment list and feature switches. That technique is not
carried forward to newer engines: native tools can exist without an environment.

CLI 0.179.0 supplies `thread/start.isolatedDynamicTools`. Its implementation
requires explicit base and developer instructions, applies explicit session
isolation and a dynamic-only tool policy, and returns `isolatedDynamicTools=true`
only when both were applied. The registry then constructs only the supplied
dynamic tools, in direct mode even for a Code Mode model.

The SDK requires exactly the qualified 0.179.0 CLI for this option, requests a
fresh ephemeral isolated thread with an explicit empty environment list and
explicit instructions, and rejects a missing,
false or malformed acknowledgment before a prompt is sent. No version-check skip
or raw configuration override may bypass the policy. There is no fallback to
feature flags or permission callbacks. Approximate implementation scope is the
option/capability contract, CLI validation, initialization and control-request
guards, plus tests of the real engine boundary; no backend fork is needed.

Custom transports, resume/continue/fork, native plan mode and direct SDK MCP server configuration
are rejected, matching the prior exclusive-tools API's MCP restriction. External
MCP remains available through the caller's own SDK-tool bridge, as in Strix.
The process-wide MCP status RPC is blocked under this mode. Native approval and
user-input callbacks must not run for unsolicited backend control requests.
SDK dynamic-tool authorization callbacks retain their ordinary behavior.

## Usage

```go
err := client.Start(ctx,
    codexsdk.WithCliPath("/path/to/qualified/codex-0.179.0"),
    codexsdk.WithExclusiveSDKTools(),
    codexsdk.WithSDKTools(runtimeTools...),
    codexsdk.WithSystemPrompt("Instructions owned by the application."),
)
```

`WithSystemPrompt` remains optional. The SDK supplies an empty explicit base
instruction and the caller's explicit developer instruction (empty when absent).
Model/provider/effort configuration remains usable. Inherited project, model and
configuration instructions are excluded. The caller's tool descriptions and
turn input remain available. Native plan mode is also rejected when requested
later through `SetPermissionMode`; other supported approval modes do not widen
the catalogue.

This changes no whitelist mode. `WithToolAllowlist` retains its existing startup
guard. `WithSDKToolAllowlist`, when used, still intersects the registered SDK set.

## Acceptance gates

1. Empty and nonempty SDK sets initialize only on the qualified CLI; old/newer
   versions and version-skip attempts fail before app-server startup.
2. The initialization includes explicit instructions, an ephemeral session and
   the isolation request. Missing/false/malformed acknowledgments fail before any
   turn or streaming producer is consumed.
3. The actual model request has exactly the registered SDK definitions (or no
   tool definitions), with no native tools, discovery wrappers or Code Mode.
4. Hosted and native features enabled in inherited configuration, project
   instructions and an inherited MCP subprocess cannot add tools, instructions
   or side effects. Preserve model/provider configuration needed for inference.
5. Forced calls to excluded function, freeform and namespaced tool identities
   are rejected by the real engine before handlers or file writes occur.
6. A permitted SDK handler actually executes, and its result reaches the model.
7. Client, Query and QueryStream use the same boundary. A second turn and changes
   of permission mode cannot widen it.
8. A Code Mode model catalogue still receives direct SDK tools only, with no
   `exec`/`wait` wrapper. Tests use controlled HTTP inference without credentials.
9. Default offline race tests, tagged controls and lint pass. Keep exact source
   and CLI identities and distinguish synthetic tests from real-engine evidence.

The executable acceptance test calibrates an unisolated Code Mode catalogue
first: it observes `exec`, inherited instruction canaries and an inherited MCP
startup marker. Under isolation, it checks both direct and Code Mode catalogues,
all three SDK entrypoints, empty and nonempty SDK sets, actual allowed handler
execution, two turns, permission-mode changes and forced excluded calls. No
account credentials or remote model are used.

Contract tests also cover the absent/malformed acknowledgment, no prompt or
stream-producer consumption before acknowledgment, exact-version enforcement
despite skip flags, native control-request rejection and pre-initialization SDK
dispatch refusal. Existing global whitelist rejection tests remain applicable.

```sh
CODEX_SDK_CLI_ALLOWLIST_PATH=/path/to/qualified/codex-0.179.0 \
  go test -race -count=1 -tags=codex_cli -run '^TestExclusiveSDKToolsCLI$' ./integration
```

The candidate runner includes this test. Qualification applies to the recorded
source and exact CLI executable; it does not qualify every backend version or
an already deployed Strix runtime. Keep the executable identity with the result.

## Sources

- [Thread protocol at 0.179.0](https://github.com/openai/codex/blob/rust-v0.179.0/codex-rs/app-server-protocol/src/protocol/v2/thread.rs).
- [Isolation setup and acknowledgment](https://github.com/openai/codex/blob/rust-v0.179.0/codex-rs/app-server/src/request_processors/thread_processor.rs).
- [Dynamic-only router construction](https://github.com/openai/codex/blob/rust-v0.179.0/codex-rs/core/src/tools/spec_plan.rs).
