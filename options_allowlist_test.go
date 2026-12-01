package codexsdk

import (
	"context"
	"testing"

	"github.com/mafilus/codex-agent-sdk-go/internal/config"
	"github.com/stretchr/testify/require"
)

func TestGlobalToolAllowlistRejectsEveryBackend(t *testing.T) {
	for _, names := range [][]string{{}, {"update_plan"}, {"exec_command"}, {"mcp__probe__read"}, {"sdk_probe"}} {
		opts := applyAgentOptions([]Option{WithToolAllowlist(names...)})
		require.NotNil(t, opts.ToolAllowlist, "an empty explicit list must remain active")
		for _, backend := range []config.QueryBackend{config.QueryBackendExec, config.QueryBackendAppServer} {
			require.ErrorIs(t, config.ValidateOptionsForBackend(opts, backend), ErrUnsupportedOption)
		}
	}
}

func TestNativeToolDisablesValidateBeforeStartup(t *testing.T) {
	for _, options := range [][]Option{
		{WithDisabledNativeTools("apply_patch")},
		{WithDisabledNativeTools("shell", "unknown_future_tool")},
		{WithDisabledNativeTools("code_mode")},
		{WithDisabledNativeTools("view_image"), WithTransport(&struct{ Transport }{})},
		{WithDisabledNativeTools("shell"), WithConfig(map[string]string{"features": "{}"})},
		{WithDisabledNativeTools("update_plan"), WithConfig(map[string]string{"tools.update_plan": "{}"})},
		{WithDisabledNativeTools("shell"), WithConfig(map[string]string{"profile": "other"})},
	} {
		opts := applyAgentOptions(options)
		require.ErrorIs(t, validateAndConfigureOptions(opts), ErrUnsupportedOption)
	}
	options := []Option{WithDisabledNativeTools("shell", "view_image", "web_search")}
	opts := applyAgentOptions(options)
	require.NoError(t, validateAndConfigureOptions(opts))
	require.Equal(t, config.QueryBackendAppServer, config.SelectQueryBackend(opts))
	require.ErrorIs(t, config.ValidateOptionsForBackend(opts, config.QueryBackendExec), ErrUnsupportedOption)
	require.NoError(t, config.ValidateOptionsForBackend(opts, config.QueryBackendAppServer))
}

func TestNativeToolDisablesSnapshotInputs(t *testing.T) {
	names := []string{"view_image"}
	option := WithDisabledNativeTools(names...)
	names[0] = "shell"
	first := applyAgentOptions([]Option{option})
	require.Equal(t, []string{"view_image"}, first.DisabledNativeTools)
	first.DisabledNativeTools[0] = "shell"
	require.Equal(t, []string{"view_image"}, applyAgentOptions([]Option{option}).DisabledNativeTools)
}

func TestGlobalToolAllowlistRejectsBeforeAnyTransportAccess(t *testing.T) {
	for _, custom := range []bool{false, true} {
		// The embedded interface panics on any call. For the built-in path, the
		// invalid executable must never be reached either: the error is the
		// policy rejection, not executable discovery or subprocess startup.
		options := []Option{
			WithToolAllowlist(),
			WithCliPath("/must-not-start-codex"),
			WithPermissionMode("bypassPermissions"),
			WithSandbox("danger-full-access"),
			WithAllowedTools("exec_command", "apply_patch", "update_plan"),
			WithSDKTools(NewTool("sdk_probe", "Must not run", nil,
				func(context.Context, map[string]any) (map[string]any, error) {
					t.Fatal("global policy must prevent SDK handler execution")
					return map[string]any{}, nil
				})),
			WithCanUseTool(func(context.Context, string, map[string]any, *ToolPermissionContext) (PermissionResult, error) {
				t.Fatal("global policy must not delegate enforcement to callbacks")
				return nil, nil //nolint:nilnil // Unreachable callback must never be invoked.
			}),
		}
		if custom {
			options = append(options, WithTransport(&struct{ Transport }{}))
		}
		queryErrors := 0
		for msg, err := range Query(t.Context(), "unused", options...) {
			require.Nil(t, msg)
			require.ErrorIs(t, err, ErrUnsupportedOption)
			require.ErrorContains(t, err, "global tool policy")
			queryErrors++
		}
		require.Equal(t, 1, queryErrors)
		input := func(func(StreamingMessage) bool) { t.Fatal("input must not be consumed") }
		streamErrors := 0
		for msg, err := range QueryStream(t.Context(), input, options...) {
			require.Nil(t, msg)
			require.ErrorIs(t, err, ErrUnsupportedOption)
			streamErrors++
		}
		require.Equal(t, 1, streamErrors)
		client := NewClient()
		require.ErrorIs(t, client.Start(t.Context(), options...), ErrUnsupportedOption)
		require.NoError(t, client.Close())
	}
}

func TestGlobalToolAllowlistCopiesInputs(t *testing.T) {
	names := []string{"update_plan"}
	option := WithToolAllowlist(names...)
	names[0] = "exec_command"
	first := applyAgentOptions([]Option{option})
	require.Equal(t, []string{"update_plan"}, first.ToolAllowlist)
	first.ToolAllowlist[0] = "apply_patch"
	second := applyAgentOptions([]Option{option})
	require.Equal(t, []string{"update_plan"}, second.ToolAllowlist)
	require.Nil(t, applyAgentOptions(nil).ToolAllowlist)
}

func TestAllowlistsEmptySelectAppServer(t *testing.T) {
	for _, option := range []Option{WithSDKToolAllowlist(), WithMCPServerAllowlist(), WithMCPToolAllowlist(nil)} {
		opts := applyAgentOptions([]Option{option})
		require.Equal(t, config.QueryBackendAppServer, config.SelectQueryBackend(opts))
		require.ErrorIs(t, config.ValidateOptionsForBackend(opts, config.QueryBackendExec), ErrUnsupportedOption)
		require.NoError(t, config.ValidateOptionsForBackend(opts, config.QueryBackendAppServer))
	}
}

func TestAllowlistOptionsSnapshotInputs(t *testing.T) {
	names := []string{"read"}
	servers := []string{"probe"}
	tools := map[string][]string{"probe": {"read"}}
	options := []Option{WithSDKToolAllowlist(names...), WithMCPServerAllowlist(servers...), WithMCPToolAllowlist(tools)}
	names[0], servers[0], tools["probe"][0] = "write", "other", "write"
	tools["other"] = []string{"write"}
	first := applyAgentOptions(options)
	require.Equal(t, []string{"read"}, first.SDKToolAllowlist)
	require.Equal(t, []string{"probe"}, first.MCPServerAllowlist)
	require.Equal(t, map[string][]string{"probe": {"read"}}, first.MCPToolAllowlist)
	first.SDKToolAllowlist[0], first.MCPServerAllowlist[0], first.MCPToolAllowlist["probe"][0] = "write", "other", "write"
	second := applyAgentOptions(options)
	require.Equal(t, []string{"read"}, second.SDKToolAllowlist)
	require.Equal(t, []string{"probe"}, second.MCPServerAllowlist)
	require.Equal(t, map[string][]string{"probe": {"read"}}, second.MCPToolAllowlist)
}

func TestSDKRegistrationDoesNotWidenAllowlist(t *testing.T) {
	for _, reverse := range []bool{false, true} {
		options := []Option{WithSDKTools(NewTool("write", "Write", nil, nil)), WithSDKToolAllowlist()}
		if reverse {
			options[0], options[1] = options[1], options[0]
		}
		opts := applyAgentOptions(options)
		require.Empty(t, config.FilterSDKTools(opts))
		require.Len(t, opts.SDKTools, 1, "registration stays intact")
	}
}

func TestAllowlistsRejectRestoredSessions(t *testing.T) {
	for _, policy := range []Option{WithSDKToolAllowlist(), WithMCPServerAllowlist(), WithMCPToolAllowlist(nil)} {
		for _, restore := range []Option{WithResume("thread"), WithContinueConversation(true), WithForkSession(true)} {
			opts := applyAgentOptions([]Option{policy, restore})
			require.ErrorIs(t, validateAndConfigureOptions(opts), ErrUnsupportedOption)
		}
	}
}

func TestMCPAllowlistsRejectCustomTransportsBeforeStartup(t *testing.T) {
	for _, option := range []Option{WithMCPServerAllowlist(), WithMCPToolAllowlist(nil)} {
		// An embedded interface satisfies Transport, but panics if any method is
		// called. The policy must reject it before any transport operation.
		transport := &struct{ Transport }{}
		options := []Option{WithTransport(transport), option}
		for _, err := range Query(t.Context(), "unused", options...) {
			require.ErrorIs(t, err, ErrUnsupportedOption)
		}
		for _, err := range QueryStream(t.Context(), MessagesFromChannelContext(t.Context(), make(chan StreamingMessage)), options...) {
			require.ErrorIs(t, err, ErrUnsupportedOption)
		}
		client := NewClient()
		require.ErrorIs(t, client.Start(t.Context(), options...), ErrUnsupportedOption)
		require.NoError(t, client.Close())
	}
}
