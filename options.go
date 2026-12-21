package codexsdk

import (
	"log/slog"
	"slices"
	"time"

	"github.com/mafilus/codex-agent-sdk-go/internal/config"
)

// Option configures CodexAgentOptions using the functional options pattern.
type Option func(*CodexAgentOptions)

// applyAgentOptions applies functional options to a CodexAgentOptions struct.
func applyAgentOptions(opts []Option) *CodexAgentOptions {
	options := &CodexAgentOptions{}
	for _, opt := range opts {
		opt(options)
	}

	return options
}

// ===== Basic Configuration =====

// WithLogger sets the logger for debug output.
// If not set, logging is disabled (silent operation).
func WithLogger(logger *slog.Logger) Option {
	return func(o *CodexAgentOptions) {
		o.Logger = logger
	}
}

// WithAgentLogger is an alias for WithLogger.
//
// Deprecated: Use WithLogger instead.
var WithAgentLogger = WithLogger

// WithSystemPrompt sets the system message to send to the agent.
func WithSystemPrompt(prompt string) Option {
	return func(o *CodexAgentOptions) {
		o.SystemPrompt = prompt
	}
}

// WithSystemPromptPreset sets a preset system prompt configuration.
// If set, this takes precedence over WithSystemPrompt.
func WithSystemPromptPreset(preset *SystemPromptPreset) Option {
	return func(o *CodexAgentOptions) {
		o.SystemPromptPreset = preset
	}
}

// WithModel specifies which model to use.
func WithModel(model string) Option {
	return func(o *CodexAgentOptions) {
		o.Model = model
	}
}

// WithPermissionMode controls how permissions are handled.
// For Codex, maps to sandbox modes: "default" -> full-auto,
// "acceptEdits" -> workspace-write, "bypassPermissions" -> danger-full-access.
func WithPermissionMode(mode string) Option {
	return func(o *CodexAgentOptions) {
		o.PermissionMode = mode
	}
}

// WithCwd sets the working directory for the CLI process.
func WithCwd(cwd string) Option {
	return func(o *CodexAgentOptions) {
		o.Cwd = cwd
	}
}

// WithCliPath sets the explicit path to the codex CLI binary.
// If not set, the CLI will be searched in PATH.
func WithCliPath(path string) Option {
	return func(o *CodexAgentOptions) {
		o.CliPath = path
	}
}

// WithEnv provides additional environment variables for the CLI process.
func WithEnv(env map[string]string) Option {
	return func(o *CodexAgentOptions) {
		o.Env = env
	}
}

// ===== Hooks =====

// WithHooks configures event hooks for tool interception.
// Hooks are registered via protocol session and dispatched when Codex CLI sends
// hooks/callback requests.
func WithHooks(hooks map[HookEvent][]*HookMatcher) Option {
	return func(o *CodexAgentOptions) {
		o.Hooks = hooks
	}
}

// ===== Token/Budget =====

// WithEffort sets the thinking effort level.
// Passed to CLI via initialization; support depends on Codex CLI version.
func WithEffort(effort config.Effort) Option {
	return func(o *CodexAgentOptions) {
		o.Effort = &effort
	}
}

// ===== MCP =====

// WithMCPServers configures external MCP servers to connect to.
// Map key is the server name, value is the server configuration.
func WithMCPServers(servers map[string]MCPServerConfig) Option {
	return func(o *CodexAgentOptions) {
		o.MCPServers = servers
	}
}

// ===== Tools =====

// WithDisabledNativeTools disables named native tools using backend configuration.
// Names are exact and case-sensitive. Family switches also remove related tools:
// e.g. disabling exec_command removes write_stdin and other native shell aliases.
// Supported families include shell, view_image, web_search, update_plan,
// request_user_input, request_permissions, multi_agent, image_generation, sleep,
// request_plugin_install, new_context, wait_for_environment and goals.
// See README.md for aliases, configuration keys and remaining unsupported tools.
// An empty list does nothing. Requires Codex CLI 0.171.0+ and the built-in
// app-server transport; unsupported tools or versions return ErrUnsupportedOption.
// This does not disable SDK/MCP tools, and is not a global tool allowlist.
func WithDisabledNativeTools(names ...string) Option {
	names = slices.Clone(names)
	return func(o *CodexAgentOptions) {
		o.DisabledNativeTools = slices.Clone(names)
	}
}

// WithToolAllowlist requests an exact availability allowlist over ALL tools,
// including native Codex tools, SDK tools, MCP, plugins and hosted tools.
// Calling it without names permits no tools, including planning tools.
//
// The current CLI protocol does not expose the engine's global tool policy.
// Consequently, Query, QueryStream and Client.Start return ErrUnsupportedOption
// before starting any transport or process when this option is set. Custom
// transports, permission callbacks and sandbox settings cannot bypass this check.
// This option is a fail-closed guard, not a working tool-free inference mode.
func WithToolAllowlist(names ...string) Option {
	names = append([]string{}, names...)
	return func(o *CodexAgentOptions) {
		o.ToolAllowlist = append([]string{}, names...)
	}
}

// WithExclusiveSDKTools exposes only tools registered with WithSDKTools, using
// an engine-enforced isolated session on qualified Codex CLI 0.179.0. No native
// tools (including exec, wait, apply_patch or clock), inherited MCP, plugins or
// discovery wrappers are exposed. An empty SDK set permits tool-free inference.
// Requires a fresh ephemeral session and the built-in app-server transport.
// Direct WithMCPServers is unsupported; callers can retain their own MCP bridge
// behind SDK tools. Missing backend acknowledgment aborts initialization.
func WithExclusiveSDKTools() Option {
	return func(o *CodexAgentOptions) { o.ExclusiveSDKTools = true }
}

// WithSDKToolAllowlist restricts SDK dynamic tools to exact names. Calling it
// without names disables all SDK tools. Omit it to preserve existing behavior.
// Requires a new session. This filters advertisement and dispatch, independently
// of permission callbacks and WithAllowedTools. It does not control native Codex
// tools or MCP tools.
func WithSDKToolAllowlist(names ...string) Option {
	names = append([]string{}, names...)
	return func(o *CodexAgentOptions) {
		o.SDKToolAllowlist = append([]string{}, names...)
	}
}

// WithMCPServerAllowlist restricts configured MCP servers to exact configuration
// keys, including servers inherited from Codex configuration. Calling it without
// names disables all configured MCP servers. Applies to in-process and external
// servers. Requires a new session and the built-in app-server transport; native
// tools and plugins that independently supply tools are outside this policy.
func WithMCPServerAllowlist(names ...string) Option {
	names = append([]string{}, names...)
	return func(o *CodexAgentOptions) {
		o.MCPServerAllowlist = append([]string{}, names...)
	}
}

// WithMCPToolAllowlist restricts MCP tools by exact server configuration key and
// exact tool name. An empty map disables all configured MCP servers; absent
// servers or empty lists disable that server. Intersects WithMCPServerAllowlist
// when both are set. Permitted servers may still expose MCP resources.
// Requires a new session and the built-in app-server transport.
// The input map is copied.
func WithMCPToolAllowlist(tools map[string][]string) Option {
	snapshot := make(map[string][]string, len(tools))
	for server, names := range tools {
		snapshot[server] = slices.Clone(names)
	}
	return func(o *CodexAgentOptions) {
		o.MCPToolAllowlist = make(map[string][]string, len(snapshot))
		for server, names := range snapshot {
			o.MCPToolAllowlist[server] = slices.Clone(names)
		}
	}
}

// WithTools configures legacy permission emulation. It does not remove native
// Codex tools or guarantee that they cannot execute. Accepts ToolsList (tool
// names) or *ToolsPreset. Use WithToolAllowlist to request a global availability
// guarantee; unsupported backends then refuse startup.
func WithTools(tools config.ToolsConfig) Option {
	return func(o *CodexAgentOptions) {
		o.Tools = tools
	}
}

// WithAllowedTools sets pre-approved tools that can be used without prompting.
func WithAllowedTools(tools ...string) Option {
	return func(o *CodexAgentOptions) {
		o.AllowedTools = tools
	}
}

// WithSDKTools registers high-level Tool instances as dynamic tools.
// Tools are serialized in the thread/start payload as dynamicTools and
// called back via item/tool/call RPC using plain tool names.
// Each tool is automatically added to AllowedTools.
func WithSDKTools(tools ...Tool) Option {
	return func(o *CodexAgentOptions) {
		if len(tools) == 0 {
			return
		}

		for _, t := range tools {
			o.SDKTools = append(o.SDKTools, &config.DynamicTool{
				Name:        t.Name(),
				Description: t.Description(),
				InputSchema: t.InputSchema(),
				Handler:     t.Execute,
			})
			o.AllowedTools = append(o.AllowedTools, t.Name())
		}
	}
}

// WithDisallowedTools sets tools that are explicitly blocked.
func WithDisallowedTools(tools ...string) Option {
	return func(o *CodexAgentOptions) {
		o.DisallowedTools = tools
	}
}

// WithCanUseTool sets a callback for permission checking before each tool use.
// Permission callback invoked when CLI sends can_use_tool requests via protocol.
func WithCanUseTool(callback ToolPermissionCallback) Option {
	return func(o *CodexAgentOptions) {
		o.CanUseTool = callback
	}
}

// WithOnUserInput sets a callback for handling user input requests from the CLI.
// The callback is invoked when the agent sends item/tool/requestUserInput requests,
// allowing the SDK consumer to answer multiple-choice or free-text questions
// (e.g., in plan mode).
func WithOnUserInput(callback UserInputCallback) Option {
	return func(o *CodexAgentOptions) {
		o.OnUserInput = callback
	}
}

// ===== Session =====

// WithContinueConversation indicates whether to continue an existing conversation.
func WithContinueConversation(cont bool) Option {
	return func(o *CodexAgentOptions) {
		o.ContinueConversation = cont
	}
}

// WithResume sets a session ID to resume from.
func WithResume(sessionID string) Option {
	return func(o *CodexAgentOptions) {
		o.Resume = sessionID
	}
}

// WithForkSession indicates whether to fork the resumed session to a new ID.
func WithForkSession(fork bool) Option {
	return func(o *CodexAgentOptions) {
		o.ForkSession = fork
	}
}

// ===== Advanced =====

// WithPermissionPromptToolName specifies the tool name to use for permission prompts.
func WithPermissionPromptToolName(name string) Option {
	return func(o *CodexAgentOptions) {
		o.PermissionPromptToolName = name
	}
}

// WithAddDirs adds additional directories to make accessible.
func WithAddDirs(dirs ...string) Option {
	return func(o *CodexAgentOptions) {
		o.AddDirs = dirs
	}
}

// WithExtraArgs provides arbitrary CLI flags to pass to the CLI.
// If the value is nil, the flag is passed without a value (boolean flag).
func WithExtraArgs(args map[string]*string) Option {
	return func(o *CodexAgentOptions) {
		o.ExtraArgs = args
	}
}

// WithStderr sets a callback function for handling stderr output.
func WithStderr(handler func(string)) Option {
	return func(o *CodexAgentOptions) {
		o.Stderr = handler
	}
}

// WithOutputFormat specifies a JSON schema for structured output.
//
// The canonical format uses a wrapper object:
//
//	codexsdk.WithOutputFormat(map[string]any{
//	    "type": "json_schema",
//	    "schema": map[string]any{
//	        "type":       "object",
//	        "properties": map[string]any{...},
//	        "required":   []string{...},
//	    },
//	})
//
// Raw JSON schemas (without the wrapper) are also accepted and auto-wrapped:
//
//	codexsdk.WithOutputFormat(map[string]any{
//	    "type":       "object",
//	    "properties": map[string]any{...},
//	    "required":   []string{...},
//	})
func WithOutputFormat(format map[string]any) Option {
	return func(o *CodexAgentOptions) {
		o.OutputFormat = format
	}
}

// WithInitializeTimeout sets the timeout for the initialize control request.
func WithInitializeTimeout(timeout time.Duration) Option {
	return func(o *CodexAgentOptions) {
		o.InitializeTimeout = &timeout
	}
}

// WithTransport injects a custom transport implementation.
// The transport must implement the Transport interface.
func WithTransport(transport config.Transport) Option {
	return func(o *CodexAgentOptions) {
		o.Transport = transport
	}
}

// ===== Codex-Native Options =====

// WithSandbox sets the Codex sandbox mode directly.
// Valid values: "read-only", "workspace-write", "danger-full-access".
func WithSandbox(sandbox string) Option {
	return func(o *CodexAgentOptions) {
		o.Sandbox = sandbox
	}
}

// WithImages provides file paths for image inputs (passed via -i flags).
func WithImages(images ...string) Option {
	return func(o *CodexAgentOptions) {
		o.Images = images
	}
}

// WithConfig provides key=value pairs for Codex CLI configuration (passed via -c flags).
func WithConfig(cfg map[string]string) Option {
	return func(o *CodexAgentOptions) {
		o.Config = cfg
	}
}

// WithOutputSchema sets the --output-schema flag for structured Codex output.
func WithOutputSchema(schema string) Option {
	return func(o *CodexAgentOptions) {
		o.OutputSchema = schema
	}
}

// WithSkipVersionCheck disables CLI version validation during discovery.
func WithSkipVersionCheck(skip bool) Option {
	return func(o *CodexAgentOptions) {
		o.SkipVersionCheck = skip
	}
}

// ===== Streaming =====

// WithIncludePartialMessages controls whether streaming deltas are emitted as
// StreamEvent messages. When false (default), only completed AssistantMessage
// and ResultMessage are emitted. When true, token-by-token deltas are emitted
// as StreamEvent with content_block_delta/text_delta shape, followed by the
// completed AssistantMessage.
func WithIncludePartialMessages(include bool) Option {
	return func(o *CodexAgentOptions) {
		o.IncludePartialMessages = include
	}
}

// ===== Session Metadata =====

// WithCodexHome overrides the Codex home directory (default ~/.codex).
// Used by StatSession to locate the session database.
func WithCodexHome(path string) Option {
	return func(o *CodexAgentOptions) {
		o.CodexHome = path
	}
}
