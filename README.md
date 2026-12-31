# Codex Agent SDK Go

Go SDK for building agentic applications with the [Codex CLI](https://github.com/openai/codex).
It provides:

- `Query()` for one-shot requests
- `QueryStream()` for multi-message streaming input
- `Client` for stateful multi-turn sessions

## Requirements

- Go 1.26+
- [Codex CLI](https://github.com/openai/codex) v0.103.0+ in `PATH`

Individual native-tool disable controls require Codex CLI v0.171.0+.
`WithExclusiveSDKTools()` requires exactly the qualified CLI 0.179.0 and exposes
only registered SDK tools, with an acknowledged engine isolation policy. See
[exclusive SDK tools](docs/exclusive-sdk-tools.md) for restrictions and tests.

Codex CLI **0.179.0** is the current compatibility candidate. See the
[candidate qualification procedure](docs/compatibility-codex-0.179.0.md) for
the tested scope, executable pinning and separate local/live acceptance gates.
The minimum version is unchanged; a minimum-version check is not a qualification
of every newer CLI or model.

Compatibility constants are defined in `version.go`:

- `Version`
- `MinimumCLIVersion`

## Installation

This project is a fork with module path `github.com/mafilus/codex-agent-sdk-go`.

```bash
go get github.com/mafilus/codex-agent-sdk-go@v0.5.0
```

For local development, use a replacement in the consuming project's `go.mod`
(adjust the path):

```go
require github.com/mafilus/codex-agent-sdk-go v0.0.0

replace github.com/mafilus/codex-agent-sdk-go => ../codex-agent-sdk-go
```

Import it as `codexsdk "github.com/mafilus/codex-agent-sdk-go"`.
See [LOCAL-FORK.md](LOCAL-FORK.md) for provenance and local fixes.

Run `make test-offline` for the full default test suite with a synthetic Codex
process, Python 3 and the race detector. This does not use an external backend.

### SDK-owned app-server process

Stateful clients launch the effective `codex app-server --listen stdio://` process. The
SDK owns its protocol pipes and is the only caller of OS Wait, including on
spontaneous exit. There is no second supervisory Codex process.

Process observation is optional, leaving the `Client` interface and custom
transport implementations unchanged:

```go
provider, ok := client.(codexsdk.ProcessLifecycleProvider)
if !ok {
    return codexsdk.ErrProcessUnsupported
}
process, err := provider.ProcessLifecycle() // after client.Start
if err != nil {
    return err
}
result, err := process.Wait(ctx)
if err != nil { // this observer's context, not the process exit code
    return err
}
// Inspect result.ExitCode, Signaled, Signal, WaitErr and ContextErr.
// process.Stop(ctx) requests shutdown and joins the process/reader.
```

Before process creation, observation returns `ErrProcessNotStarted`, including
failed discovery/spawn. Failed initialization after spawn still exposes the
terminated process. Non-process custom transports return `ErrProcessUnsupported`.
`Done` signals OS termination; `ReaderDone` signals stdout decoding completion,
not delivery of all queued events or a successful model turn. Natural exit
preserves buffered terminal events. Explicit Stop/Close may discard pending
events and must not be substituted for consuming a successful turn result.

`Wait(ctx)` returns an immutable process result (including nonzero exit) without
changing the process. Canceling one waiter does not cancel other observers.
`Stop(ctx)` initiates one shared shutdown, then bounds that caller's join;
shutdown continues if the waiter cancels. Do not assume EOF alone stops Codex.
Concurrent `Close` calls join the same cleanup and return its stable error.
Close has no caller deadline; use the optional process Stop capability for a
bounded process/reader join, then Close the client to finish client resources.
`StopRequested` records an accepted explicit kill request, not proof that it
caused an earlier spontaneous exit. `ContextErr` is observed at OS Wait, not a
causal attribution. Results contain no argv, environment, stderr or credentials.

### SDK dynamic-tool response write receipt

SDK dynamic-tool handlers registered through `WithSDKTools` receive a context
implementing the optional `ToolResponseReceipt` interface:

```go
type ToolResponseReceipt interface {
    ToolResponseWritten() <-chan error
}
```

Discover it with `written, ok := codexsdk.ToolResponseWritten(ctx)`, or a
structural assertion on the handler context. The returned buffered channel
receives exactly one result and then closes. A `nil` result confirms that the
complete tool response finished `Transport.SendMessage`; a serialization,
cancellation or send failure produces an error. Read with `err, ok := <-written`:
a closed channel without a result must never be treated as successful delivery.
Tool business failures may still have a successful response write; this receipt
does not certify tool success, backend consumption, persistence or process exit.

The handler must return before awaiting its receipt: response serialization and
writing happen after handler return. Capture the channel and wait in a separate
goroutine or coordinator. Do not retain the handler context for later work, and
do not replace this receipt with handler return, `ctx.Done()` or transport EOF.
Decorating the handler context with a wrapper that exposes only `context.Context`
methods may hide this optional interface; discover it before wrapping.

Capability discovery leaves `Client` and transport interfaces unchanged:

```go
capability, ok := client.(interface { SupportsToolResponseReceipt() bool })
if !ok || !capability.SupportsToolResponseReceipt() {
    // Refuse operations that require the native response write boundary.
}
```

The concrete SDK client advertises this capability. With the SDK-owned app-server
transport, the receipt follows the full JSON-RPC response write to the native
pipe. An absent native request correlation or a partial frame is an error.
Cancellation during a native write retires that transport, as for outgoing RPCs.
With a custom transport, the receipt certifies its `SendMessage` result; that
transport is responsible for making success mean a complete write.

### Streaming input ownership

Use `MessagesFromChannelContext(ctx, input)` for input channels that may remain
open and idle, and cancel that context when leaving a query early. `QueryStream`
returns on cancellation or early exit without waiting for arbitrary input code.
A custom iterator that ignores cancellation remains responsible for releasing
its blocking operations; Go cannot forcibly stop that producer.

App-server events are queued in order instead of dropped when the delivery
channels fill. The queues drain on EOF and are discarded on explicit shutdown.
Their memory use grows with the backlog, so consume events continuously.

Cancelling an RPC while it waits for the writer leaves the transport open.
Cancelling during a write closes the transport and stops its owned process,
because a partially written JSON frame cannot safely be reused. Create a new
client after this kind of cancellation.

Native terminal turns preserve failure and interruption status in
`ResultMessage`: failed turns have subtype `error`, interrupted turns have
subtype `interrupted`, and both set `IsError` to true.

Startup logs omit command argument values. MCP headers and environment values
can still appear in the CLI process arguments; configure host access to process
information accordingly.

## Quick Start

### One-shot query

```go
package main

import (
	"context"
	"fmt"
	"time"

	codexsdk "github.com/mafilus/codex-agent-sdk-go"
)

func main() {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	for msg, err := range codexsdk.Query(ctx, "What is 2 + 2?") {
		if err != nil {
			fmt.Printf("query error: %v\n", err)
			return
		}

		switch m := msg.(type) {
		case *codexsdk.AssistantMessage:
			for _, block := range m.Content {
				if text, ok := block.(*codexsdk.TextBlock); ok {
					fmt.Println(text.Text)
				}
			}
		case *codexsdk.ResultMessage:
			if m.Usage != nil {
			fmt.Printf("done — %d input, %d output tokens\n", m.Usage.InputTokens, m.Usage.OutputTokens)
		}
		}
	}
}
```

### Multi-turn client

```go
client := codexsdk.NewClient()
defer func() {
	if err := client.Close(); err != nil {
		fmt.Fprintf(os.Stderr, "failed to close client: %v\n", err)
	}
}()

if err := client.Start(ctx,
	codexsdk.WithLogger(slog.Default()),
	codexsdk.WithPermissionMode("acceptEdits"),
); err != nil {
	return err
}

if err := client.Query(ctx, "What's the capital of France?"); err != nil {
	return err
}
for msg, err := range client.ReceiveResponse(ctx) {
	if err != nil {
		return err
	}
	_ = msg
}

if err := client.Query(ctx, "What's the population of that city?"); err != nil {
	return err
}
for msg, err := range client.ReceiveResponse(ctx) {
	if err != nil {
		return err
	}
	_ = msg
}
```

### WithClient helper

```go
err := codexsdk.WithClient(ctx, func(c codexsdk.Client) error {
	if err := c.Query(ctx, "Hello Codex"); err != nil {
		return err
	}

	for msg, err := range c.ReceiveResponse(ctx) {
		if err != nil {
			return err
		}
		_ = msg
	}

	return nil
},
	codexsdk.WithLogger(slog.Default()),
	codexsdk.WithPermissionMode("acceptEdits"),
)
if err != nil {
	return err
}
```

## API Overview

### Top-level entrypoints

| API | Description |
|---|---|
| `Query(ctx, prompt, opts...)` | One-shot query returning `iter.Seq2[Message, error]` |
| `QueryStream(ctx, messages, opts...)` | Streams `StreamingMessage` input and yields `Message` output |
| `NewClient()` | Creates a stateful client for interactive sessions |
| `WithClient(ctx, fn, opts...)` | Helper that runs `Start()` + callback + `Close()` |
| `StatSession(ctx, sessionID, opts...)` | Read session metadata from local SQLite database |

### `Client` methods

| Method | Description |
|---|---|
| `Start(ctx, opts...)` | Connect and initialize a session |
| `StartWithPrompt(ctx, prompt, opts...)` | Start and immediately send first prompt |
| `StartWithStream(ctx, messages, opts...)` | Start and immediately stream input messages |
| `Query(ctx, prompt, sessionID...)` | Send a user turn |
| `ReceiveResponse(ctx)` | Read messages until `ResultMessage` |
| `ReceiveMessages(ctx)` | Continuous message stream |
| `Interrupt(ctx)` | Stop in-flight generation |
| `SetPermissionMode(ctx, mode)` | Change permission mode during a session |
| `SetModel(ctx, model)` | Change model during a session |
| `GetMCPStatus(ctx)` | Fetch live MCP server connection status |
| `RewindFiles(ctx, userMessageID)` | Rewind tracked files to earlier turn |
| `Close()` | Close and release resources |

### Message and content types

- Message types: `AssistantMessage`, `UserMessage`, `SystemMessage`, `ResultMessage`, `StreamEvent`
- Content blocks: `TextBlock`, `ThinkingBlock`, `ToolUseBlock`, `ToolResultBlock`

`AssistantMessage.Origin` and `ResultMessage.Origin` optionally retain structural
Codex event metadata after normalization: `EventType`, `ItemType`, `ItemID`,
`TurnID`, and `Status`. Fields are copied only when present; legacy messages
without that provenance omit `origin` in JSON. An unknown item retains its
existing text content and its type/ID without becoming an invented tool call.

This origin describes the event at the SDK message-parser boundary, which may
already use a normalized event/type name. It contains no event payload,
arguments, result, or error text. Backend-provided identifiers must be validated
before publication. Origin is neither a delivery acknowledgement nor proof of
process closure, complete CLI coverage, or model-visible tool availability.

### Stream helpers

| Helper | Description |
|---|---|
| `SingleMessage(content)` | Single-message input stream |
| `MessagesFromSlice(msgs)` | Stream from `[]StreamingMessage` |
| `MessagesFromChannel(ch)` | Stream from channel |
| `NewUserMessage(content)` | Convenience `StreamingMessage` constructor |

## Options and Backend Behavior

Options are backend-dependent. Unsupported combinations fail fast with `ErrUnsupportedOption`.

### Backend selection

- `Query(...)` auto-selects backend:
  - Uses `exec` when all selected options are natively supported there.
  - Falls back to `app-server` when needed for selected options.
- `QueryStream(...)` uses app-server semantics unless you inject a custom `WithTransport(...)`.
- `Client.Start(...)` uses app-server transport semantics.

### Common options

| Option | Purpose |
|---|---|
| `WithLogger(logger)` | SDK logs (`*slog.Logger`) |
| `WithModel("o4-mini")` | Model selection |
| `WithCwd("/path")` / `WithCliPath("/path/codex")` / `WithEnv(...)` | Process/runtime setup |
| `WithPermissionMode("acceptEdits")` / `WithSandbox("workspace-write")` | Permission/sandbox behavior |
| `WithSystemPrompt("...")` / `WithSystemPromptPreset(...)` | System instructions |
| `WithImages(...)` / `WithConfig(...)` | Codex-native CLI inputs/config |
| `WithOutputSchema(json)` | Passes `--output-schema` |
| `WithOutputFormat(map[string]any{...})` | Structured output wrapper/schema for app-server flow |
| `WithSkipVersionCheck(true)` | Skip CLI version check |
| `WithInitializeTimeout(d)` | Initialize control request timeout |
| `WithStderr(func(string){...})` | Stderr callback |
| `WithTransport(customTransport)` | Custom transport injection |

### Tool and MCP options

| Option | Purpose |
|---|---|
| `WithHooks(hooks)` | Hook callbacks for tool/session events |
| `WithCanUseTool(callback)` | Per-tool permission callback |
| `WithOnUserInput(callback)` | Handle agent's `requestUserInput` questions (plan mode) |
| `WithTools(...)` / `WithAllowedTools(...)` / `WithDisallowedTools(...)` | Legacy SDK permission emulation; does not remove all native tools |
| `WithToolAllowlist(names...)` | Request a global policy over every tool; current CLI backends reject startup because they cannot enforce it |
| `WithDisabledNativeTools(names...)` | Disable named native tools/families using real Codex configuration switches (CLI 0.171.0+) |
| `WithExclusiveSDKTools()` | Only application-registered SDK tools; excludes all backend tools and inherited instructions/MCP; requires acknowledged isolation on exactly CLI 0.179.0 |
| `WithPermissionPromptToolName("stdio")` | Permission prompt tool name |
| `WithMCPServers(...)` | Register MCP servers |
| `WithSDKTools(tools...)` | Register SDK-defined tools via `NewTool` (uses `dynamicTools` API) |
| `WithSDKToolAllowlist(names...)` | Expose and dispatch only the named SDK dynamic tools; no arguments disables all |
| `WithMCPServerAllowlist(names...)` | Permit only the named configured MCP servers, including inherited configuration; no arguments disables all |
| `WithMCPToolAllowlist(map[string][]string{...})` | Permit only the named tools per MCP server; absent servers and empty lists disable that server |

**Global tool disablement is not available with the standard CLI protocol.**
`WithToolAllowlist()` requests zero tools of any kind, including shell,
`apply_patch`, `update_plan`, hosted search, MCP, SDK tools and plugins. The SDK
returns `ErrUnsupportedOption` before starting any transport or process. A
nonempty global list is rejected too: no native-tool exceptions or partial
fallback are accepted. This guard prevents unsafe startup; it does not provide
a usable tool-free inference mode. Supporting that mode requires an engine
protocol change described in [the global policy status](docs/global-tool-policy.md).

Individual native switches are available through `WithDisabledNativeTools`:

```go
codexsdk.WithDisabledNativeTools(
	"shell", "view_image", "web_search", "update_plan",
	"request_user_input", "request_permissions", "multi_agent",
	"image_generation", "sleep", "request_plugin_install",
	"new_context", "wait_for_environment", "goals",
)
```

Pass this option to `Query`, `QueryStream` or `Client.Start`. To also disable SDK
dynamic tools and configured MCP servers, add `WithSDKToolAllowlist()` and
`WithMCPServerAllowlist()`. The [combined example](docs/native-tool-controls.md#usage)
documents the exact scope: model-selected tools without a supported switch can
still remain available. `WithDisabledNativeTools()` with no names does nothing;
the SDK/MCP allowlists above use an empty list to disable their entire scope.

These are backend configuration controls that remove the corresponding native
handlers or hosted tool definitions. Some switches operate on entire families:
`exec_command` also disables `write_stdin`; `spawn_agent` disables the native
agent family. Unknown names, unavailable switches such as `apply_patch`, old
CLI versions and custom transports are rejected. The version check is mandatory,
including when ordinary version checks are skipped. Conflicting managed feature
requirements are rejected before creating a thread. No Codex patch is used.
See [the exact native controls and qualification](docs/native-tool-controls.md).
The [tool-control documentation index](docs/README.md) links the operational
guides and the separate global-policy limitation.

The three scoped availability allowlists below cover **SDK dynamic tools and configured MCP
servers**. Native Codex tools such as shell, `apply_patch`, `view_image` and
`update_plan`, and tools supplied independently by plugins/apps, remain under
the CLI's control. These options do not establish a native-tool allowlist or a
general execution sandbox. Use `WithSandbox` separately for filesystem policy.

```go
// Register tools/servers as usual, then restrict what is available.
opts := []codexsdk.Option{
	codexsdk.WithSDKToolAllowlist("lookup"),
	codexsdk.WithMCPServerAllowlist("catalog"),
	codexsdk.WithMCPToolAllowlist(map[string][]string{
		"catalog": {"search", "get"},
	}),
}

// Scoped only: disable SDK dynamic tools and configured MCP servers.
// Native tools remain available. This does not satisfy global disablement.
disabled := []codexsdk.Option{
	codexsdk.WithSDKToolAllowlist(),
	codexsdk.WithMCPServerAllowlist(),
}
```

Omitting an option preserves existing behavior. Calling it with an empty list
or map denies everything in its scope. Names are exact and case-sensitive;
there are no wildcard or prefix matches. MCP server names are configuration
map keys, and MCP tool names are raw names within that server. Server and tool
allowlists intersect. Registering tools later, `WithAllowedTools`, and allowing
permission callbacks cannot widen these availability policies. Existing
permission policies may further restrict permitted in-process tools.

Excluded SDK tools are neither advertised nor executable through SDK dispatch.
MCP policies apply to in-process servers and to external servers in the effective
`mcp_servers` configuration, including user/project configuration. The SDK reads
that configuration before thread creation and explicitly disables excluded
servers; permitted external tools use Codex's `enabled_tools` filter, intersected
with any inherited filter. Permitted MCP servers can still expose MCP resources.
An empty per-server tool intersection disables that server entirely.

MCP allowlists select the built-in app-server backend for `Query` and also apply
to `QueryStream` and `Client`. Configuration inspection failures abort startup.
Availability allowlists require a new session: resume, continue and fork are
rejected because Codex can restore tool definitions from persisted history.
Custom transports and raw `WithConfig` overrides of `mcp_servers`, `profile` or
`profiles` are rejected with MCP policies; configure servers with
`WithMCPServers`. Config inspection and thread creation use `WithCwd`, or the
current process directory when omitted. `GetMCPStatus` is unavailable under an
MCP policy because the CLI's global status snapshot can start servers outside
the thread configuration. SDK tool allowlists also work with custom transports.

A separate opt-in check uses a real CLI, an isolated temporary Codex home,
inherited MCP subprocess fixtures and a local Responses backend. It verifies
tool exposure and excluded-server startup without credentials or a real model:

```bash
CODEX_SDK_CLI_ALLOWLIST_PATH=/path/to/codex \
  go test -race -tags=codex_cli -run '^TestToolAllowlistsCLI$' ./integration
```

Unlike these availability policies, the older `WithAllowedTools`, `WithTools`
and `WithDisallowedTools` controls emulate permission decisions on requests
received by the SDK. They do not guarantee removal of native Codex tools.

MCP permission names currently use `mcp__<server>__<tool>`. Names containing
`__` can collide: server `a` with tool `b__c` and server `a__b` with tool `c`
both become `mcp__a__b__c`. Distinct wire aliases do not resolve this ambiguity
in permission callbacks or allow/block lists. Avoid `__` in registered server
and tool names when relying on per-tool permissions until this limitation is
resolved.

The structured `WithMCPToolAllowlist` policy compares server and tool names
separately, avoiding this concatenation ambiguity for availability filtering.

### Session and advanced options

| Option | Purpose |
|---|---|
| `WithResume("session-id")` / `WithForkSession(true)` | Resume/fork sessions |
| `WithContinueConversation(true)` | Continue prior conversation |
| `WithEffort(codexsdk.EffortHigh)` | Extended thinking effort |
| `WithIncludePartialMessages(true)` | Emit streaming deltas as `StreamEvent` |
| `WithAddDirs("/extra/path")` | Additional accessible directories |
| `WithExtraArgs(map[string]*string{...})` | Raw CLI flags |
| `WithCodexHome("/path/.codex")` | Override Codex home directory for `StatSession` |

### Important caveats

- `WithContinueConversation(true)` requires `WithResume(...)` on app-server paths.
- `WithPermissionPromptToolName(...)` only supports `"stdio"` on app-server paths.
- `WithAddDirs(...)` and `WithExtraArgs(...)` are unsupported on app-server paths.
- `WithOutputSchema(...)` and `WithOutputFormat(...)` serve different integration styles; choose one based on how you want structured output surfaced.

## Session Metadata

Read metadata from a local Codex session using `StatSession`:

```go
stat, err := codexsdk.StatSession(ctx, "550e8400-e29b-41d4-a716-446655440000",
	codexsdk.WithCodexHome("/custom/.codex"), // optional
	codexsdk.WithCwd("/home/user/project"),   // optional: filter by project
)
if err != nil {
	if errors.Is(err, codexsdk.ErrSessionNotFound) {
		log.Fatal("session not found")
	}
	log.Fatal(err)
}
fmt.Printf("Session: %s (tokens: %d)\n", stat.Title, stat.TokensUsed)
```

`StatSession` reads from the Codex CLI's local SQLite database (`~/.codex/state_5.sqlite`).
No running CLI instance is required. To use it, your application must register a
SQLite driver under the `database/sql` driver name `sqlite`, for example:

```go
import _ "modernc.org/sqlite"
```

The SDK does not register a SQLite driver automatically. It imports
`modernc.org/sqlite` only in its tests to create and query fixture databases.
SQLite is needed only for `StatSession`; model queries and MCP tools do not
require it. Applications that do not import the driver do not include it in their
binaries merely by importing the SDK.

## Error Handling

```go
for msg, err := range codexsdk.Query(ctx, prompt) {
	if err != nil {
		var cliErr *codexsdk.CLINotFoundError
		if errors.As(err, &cliErr) {
			log.Fatalf("codex CLI not found: %v", cliErr.SearchedPaths)
		}

		var procErr *codexsdk.ProcessError
		if errors.As(err, &procErr) {
			log.Fatalf("codex failed (exit %d): %s", procErr.ExitCode, procErr.Stderr)
		}

		if errors.Is(err, codexsdk.ErrUnsupportedOption) {
			log.Fatalf("unsupported option combination: %v", err)
		}

		log.Fatal(err)
	}

	_ = msg
}
```

| Error | Description |
|---|---|
| `CLINotFoundError` | Codex CLI binary not found |
| `CLIConnectionError` | Connection/init failure |
| `ProcessError` | CLI process exited with error |
| `MessageParseError` | Failed to parse SDK message payload |
| `CLIJSONDecodeError` | JSON decode failure from CLI output |
| `ErrUnsupportedOption` | Option/backend combination is unsupported |
| `ErrSessionNotFound` | Session not found in local database |

## Examples

| Example | Description |
|---|---|
| [`quick_start`](./examples/quick_start) | Basic `Query()` usage |
| [`client_multi_turn`](./examples/client_multi_turn) | Stateful multi-turn client patterns |
| [`query_stream`](./examples/query_stream) | `QueryStream()` with streaming inputs |
| [`mcp_calculator`](./examples/mcp_calculator) | In-process MCP server tools |
| [`mcp_status`](./examples/mcp_status) | Querying MCP server status |
| [`tool_permission_callback`](./examples/tool_permission_callback) | `WithCanUseTool` permission callback |
| [`user_input_callback`](./examples/user_input_callback) | `WithOnUserInput` user input callback (plan mode) |
| [`tools_option`](./examples/tools_option) | Tool allow/block configuration |
| [`structured_output`](./examples/structured_output) | Structured output patterns |
| [`extended_thinking`](./examples/extended_thinking) | `WithEffort(...)` usage |
| [`sessions`](./examples/sessions) | Resume/fork session behavior |
| [`parallel_queries`](./examples/parallel_queries) | Concurrent one-shot queries |
| [`pipeline`](./examples/pipeline) | Multi-step orchestration flow |
| [`sdk_tools`](./examples/sdk_tools) | SDK-defined tools with `WithSDKTools` |
| [`include_partial_messages`](./examples/include_partial_messages) | Real-time streaming deltas with `WithIncludePartialMessages` |
| [`error_handling`](./examples/error_handling) | Typed error handling |

Run examples:

```bash
go run ./examples/quick_start
go run ./examples/client_multi_turn basic_streaming
go run ./examples/query_stream
```

## Build and Test

Use `make test-offline` for the default suite when a real Codex installation is
present. Some historical tests discover `codex` from `PATH`; the offline target
selects the repository's synthetic process so they need no account or backend.

```bash
go build ./...
go test ./...
go test -race ./...
go test -tags=integration ./... # requires Codex CLI + working runtime environment
golangci-lint run
```

### Opt-in live backend tests

Status (2026-11-05): live qualification and independent final review passed
for the tested Linux configuration (`PASS_GEL_BORNE`). The integrated Linux
harness passed all eight live scenarios (including both denied-tool cases), all
22 legacy integration tests, and its offline checks with the race detector:
50 tests and subtests passed, with no failures or skips. The campaign used Codex
CLI 0.166.0 and `gpt-5.6-luna`, with the checkout mounted read-only and the personal
home hidden. Reasoning effort was not overridden or independently observed.
Both lint configurations passed. The independent review verified the candidate
and received execution evidence; it did not rerun the live tests. Qualification
is limited to this tested Linux configuration.

Live tests require an explicitly supplied ChatGPT `auth.json` outside the
checkout and an explicitly chosen model accessible to that account. They consume
the account's Codex allowance; a model API key is not required.

```bash
CODEX_SDK_LIVE_AUTH_FILE=/private/path/auth.json \
CODEX_SDK_LIVE_MODEL=your-accessible-model \
go test -tags=integration -count=1 -race -timeout=20m -json ./integration/...
```

Use an installed native Linux Codex CLI in `PATH`. The harness rejects script
fixtures, records the CLI version and binary SHA-256, and pins the resolved
executable for each test. This identifies the selected binary; it does not
verify a publisher signature. For the eight release scenarios alone, add
`-run '^TestLiveBackendS0[1-8]'`. Other existing integration tests remain gated
and are reported separately.

| Condition | Outcome |
|---|---|
| `CODEX_SDK_LIVE_AUTH_FILE` absent | Live tests skip before credential access or CLI startup |
| Variable present but empty, or model missing | Fail |
| Auth file missing, invalid, inside the checkout, or not ChatGPT credentials | Fail |
| CLI missing, script fixture selected, or platform unsupported | Fail |
| Authentication, model, quota, network, timeout or assertion failure | Fail, never converted to skip |

Tests use private temporary working and Codex home directories, a private copy
of the supplied credentials, an OpenAI-only configuration, and an explicit
read-only sandbox. Inherited API keys, provider overrides and proxy settings are
removed for the test process and restored afterwards. Tests are sequential;
`t.Parallel` is incompatible with their process-wide environment isolation.

The source auth file is checked for changes and is never rewritten. A working
copy still represents the same remote credentials: a CLI token refresh can
affect the account session even though the source file stays unchanged. Repeated
refresh behavior has not been qualified. Do not put credentials in the checkout,
logs or public CI secrets. Backend errors and stderr contents are withheld from
test diagnostics rather than copied into artifacts.

Public CI is configured to run the harness checks and integration suite with both opt-in
variables explicitly removed. It requires no Codex account and produces skips
for the live scenarios. Verify this locally with:

```bash
env -u CODEX_SDK_LIVE_AUTH_FILE -u CODEX_SDK_LIVE_MODEL \
  go test -tags=integration -count=1 -race -timeout=2m ./integration/...
```

The release scenarios cover exec, app-server, streaming input, two turns in a
persistent client, actual SDK and embedded MCP tool execution, cancellation and
bounded cleanup, and denied tools whose handlers must not execute. Registration
or a text event alone does not satisfy a successful turn. Existing legacy tests
retain their assertions, use the same opt-in and model, and no longer request a
global permission bypass. The permission-mode test switches to `askAll`, changing
approval behavior while retaining the thread's read-only sandbox. The model-setting
test reapplies the explicitly chosen model rather than switching to a hard-coded
model.

A live qualification requires all eight scenarios, including both denied-tool
cases, to execute and pass on an identified candidate. A successful command with
skipped or unselected scenarios is not full qualification. Record the source
commit/diff, CLI and Go versions, requested and observed model information,
commands, exit codes, per-scenario outcomes and sanitized artifact hashes.
Offline synthetic-CLI results remain a separate level of evidence.

Sources: [Codex authentication](https://developers.openai.com/codex/auth),
[configuration reference](https://developers.openai.com/codex/config-reference)
and [account authentication in CI](https://developers.openai.com/codex/noninteractive).
