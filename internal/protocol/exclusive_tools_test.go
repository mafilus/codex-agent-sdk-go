package protocol

import (
	"context"
	"log/slog"
	"testing"

	"github.com/mafilus/codex-agent-sdk-go/internal/config"
	"github.com/mafilus/codex-agent-sdk-go/internal/permission"
	"github.com/mafilus/codex-agent-sdk-go/internal/userinput"
	"github.com/stretchr/testify/require"
)

func TestExclusiveSDKToolsGuardDispatchAndNativeInteractions(t *testing.T) {
	var calls, approvals, questions int
	opts := &config.Options{
		ExclusiveSDKTools: true,
		SDKTools: []*config.DynamicTool{{Name: "runtime_read", Handler: func(context.Context, map[string]any) (map[string]any, error) {
			calls++
			return map[string]any{"ok": true}, nil
		}}},
		CanUseTool: func(context.Context, string, map[string]any, *permission.Context) (permission.Result, error) {
			approvals++
			return &permission.ResultAllow{}, nil
		},
		OnUserInput: func(context.Context, *userinput.Request) (*userinput.Response, error) {
			questions++
			return &userinput.Response{}, nil
		},
	}
	session := NewSession(slog.Default(), nil, opts)
	session.RegisterDynamicTools()
	request := &ControlRequest{Request: map[string]any{"tool": "runtime_read"}}
	result, err := session.HandleDynamicToolCall(t.Context(), request)
	require.NoError(t, err)
	require.Equal(t, false, result["success"], "even registered tools cannot execute before initialization")
	require.Zero(t, calls)
	session.exclusiveReady = true
	result, err = session.HandleDynamicToolCall(t.Context(), request)
	require.NoError(t, err)
	require.Equal(t, true, result["success"])
	require.Equal(t, 1, calls)
	require.Equal(t, 1, approvals, "SDK authorization remains active")
	for _, name := range []string{"exec", "wait", "apply_patch", "mcp__inherited__read", "unknown_future"} {
		result, err = session.HandleDynamicToolCall(t.Context(), &ControlRequest{Request: map[string]any{"tool": name}})
		require.NoError(t, err)
		require.Equal(t, false, result["success"])
	}
	result, err = session.HandleCanUseTool(t.Context(), &ControlRequest{Request: map[string]any{"command": "must-not-run"}})
	require.NoError(t, err)
	require.Equal(t, "decline", result["decision"])
	_, err = session.HandleRequestUserInput(t.Context(), &ControlRequest{Request: map[string]any{}})
	require.ErrorContains(t, err, "disabled")
	require.Equal(t, 1, approvals, "native requests must not reach the application's authorization callback")
	require.Zero(t, questions)
	require.Equal(t, 1, calls)
}
