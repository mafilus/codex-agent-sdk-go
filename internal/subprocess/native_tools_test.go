package subprocess

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/mafilus/codex-agent-sdk-go/internal/config"
	"github.com/stretchr/testify/require"
)

func TestNativeToolControlsOverrideRawLeaves(t *testing.T) {
	mock := newMockAppServerRPC()
	adapter := newTestAdapter(mock)
	adapter.options = &config.Options{
		DisabledNativeTools: []string{"exec_command", "update_plan"},
		Config:              map[string]string{"features.shell_tool": "true", "model_reasoning_effort": "high"},
	}
	mock.sendRequestFunc = func(_ context.Context, method string, params any) (*RPCResponse, error) {
		if method == "configRequirements/read" {
			return &RPCResponse{Result: json.RawMessage(`{"requirements":null}`)}, nil
		}
		require.Equal(t, "config/read", method)
		request, ok := params.(map[string]any)
		require.True(t, ok)
		require.Equal(t, "/native-cwd", request["cwd"])
		return &RPCResponse{Result: json.RawMessage(`{"config":{"features":{"shell_tool":true},"tools":{"update_plan":{"enabled":true}}}}`)}, nil
	}
	params := map[string]any{"cwd": "/native-cwd", "config": map[string]any{
		"features.shell_tool": "true", "model_reasoning_effort": "high",
		"mcp_servers": map[string]any{"excluded": map[string]any{"enabled": false}},
	}}
	require.NoError(t, adapter.applyNativeToolControls(t.Context(), params))
	cfg, ok := params["config"].(map[string]any)
	require.True(t, ok)
	require.Equal(t, false, cfg["features.shell_tool"])
	require.Equal(t, false, cfg["tools.update_plan.enabled"])
	require.Equal(t, "high", cfg["model_reasoning_effort"])
	require.Equal(t, map[string]any{"excluded": map[string]any{"enabled": false}}, cfg["mcp_servers"])
	require.NotContains(t, cfg, "profiles")
}

func TestNativeToolControlsFailBeforeThreadCreation(t *testing.T) {
	for _, data := range []string{"rpc-error", "nil-response", `{}`, `{"config":{"profile":42}}`, `{"config":{"profile":"legacy"}}`, `{"config":[]}`} {
		t.Run(data, func(t *testing.T) {
			mock := newMockAppServerRPC()
			adapter := newTestAdapter(mock)
			adapter.options = &config.Options{DisabledNativeTools: []string{"shell"}}
			mock.sendRequestFunc = func(_ context.Context, method string, _ any) (*RPCResponse, error) {
				require.Equal(t, "config/read", method, "failure must prevent thread creation")
				if data == "rpc-error" {
					return nil, errors.New("synthetic failure")
				}
				if data == "nil-response" {
					return nil, nil //nolint:nilnil // Deliberately malformed response tests fail-closed behavior.
				}
				return &RPCResponse{Result: json.RawMessage(data)}, nil
			}
			require.NoError(t, adapter.handleInitialize(t.Context(), "init", map[string]any{}))
			require.Len(t, mock.getSentRequests(), 1)
			require.Empty(t, adapter.threadID)
			response := <-adapter.messages
			body, ok := response["response"].(map[string]any)
			require.True(t, ok)
			require.Equal(t, "error", body["subtype"])
		})
	}
}

func TestNativeAndMCPControlsCompose(t *testing.T) {
	mock := newMockAppServerRPC()
	adapter := newTestAdapter(mock)
	adapter.options = &config.Options{DisabledNativeTools: []string{"view_image"}, MCPServerAllowlist: []string{}}
	mock.sendRequestFunc = func(_ context.Context, method string, params any) (*RPCResponse, error) {
		if method == "configRequirements/read" {
			return &RPCResponse{Result: json.RawMessage(`{"requirements":null}`)}, nil
		}
		if method == "config/read" {
			return &RPCResponse{Result: json.RawMessage(`{"config":{"mcp_servers":{"denied":{"command":"never-start"}}}}`)}, nil
		}
		require.Equal(t, "thread/start", method)
		request, ok := params.(map[string]any)
		require.True(t, ok)
		cfg, ok := request["config"].(map[string]any)
		require.True(t, ok)
		require.Equal(t, false, cfg["features.view_image"])
		require.Equal(t, map[string]any{"denied": map[string]any{"enabled": false}}, cfg["mcp_servers"])
		require.NotContains(t, cfg, "profiles")
		return &RPCResponse{Result: json.RawMessage(`{"thread":{"id":"composed"}}`)}, nil
	}
	require.NoError(t, adapter.handleInitialize(t.Context(), "init", map[string]any{}))
	require.Equal(t, "composed", adapter.threadID)
}

func TestNativeToolRequirementsCannotForceToolsBackOn(t *testing.T) {
	for _, data := range []string{
		`{"requirements":{"featureRequirements":{"shell_tool":true}}}`,
		`{"requirements":{"allowedWebSearchModes":["live","cached"]}}`,
		`{"requirements":{"allowedWebSearchModes":[]}}`,
		`{}`, `{"requirements":42}`, `{"requirements":{"featureRequirements":[]}}`,
	} {
		t.Run(data, func(t *testing.T) {
			mock := newMockAppServerRPC()
			adapter := newTestAdapter(mock)
			adapter.options = &config.Options{DisabledNativeTools: []string{"shell", "web_search"}}
			mock.sendRequestFunc = func(_ context.Context, method string, _ any) (*RPCResponse, error) {
				if method == "config/read" {
					return &RPCResponse{Result: json.RawMessage(`{"config":{}}`)}, nil
				}
				require.Equal(t, "configRequirements/read", method, "requirements must block thread creation")
				return &RPCResponse{Result: json.RawMessage(data)}, nil
			}
			require.NoError(t, adapter.handleInitialize(t.Context(), "init", map[string]any{}))
			require.Empty(t, adapter.threadID)
			require.Len(t, mock.getSentRequests(), 2)
			response := <-adapter.messages
			body, ok := response["response"].(map[string]any)
			require.True(t, ok)
			require.Equal(t, "error", body["subtype"])
		})
	}
}
