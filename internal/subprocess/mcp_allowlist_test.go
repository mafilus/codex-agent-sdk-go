package subprocess

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/mafilus/codex-agent-sdk-go/internal/config"
	"github.com/mafilus/codex-agent-sdk-go/internal/mcp"
	"github.com/stretchr/testify/require"
)

func TestMCPAllowlistsInspectEffectiveConfigBeforeThread(t *testing.T) {
	for _, method := range []string{"thread/start", "thread/resume", "thread/fork"} {
		t.Run(method, func(t *testing.T) {
			mock := newMockAppServerRPC()
			adapter := newTestAdapter(mock)
			adapter.options = &config.Options{
				MCPServerAllowlist: []string{"allowed.with.dot", "sdk", "already-disabled", "intersection"},
				MCPToolAllowlist: map[string][]string{
					"allowed.with.dot": {"read", "write"}, "sdk": {"read"},
					"already-disabled": {"read"}, "intersection": {"write"},
				},
				MCPServers: map[string]mcp.ServerConfig{"sdk": &mcp.SdkServerConfig{}},
			}
			mock.sendRequestFunc = func(_ context.Context, gotMethod string, rawParams any) (*RPCResponse, error) {
				params, ok := rawParams.(map[string]any)
				require.True(t, ok)
				if gotMethod == "config/read" {
					require.Equal(t, "/policy-cwd", params["cwd"])
					return &RPCResponse{Result: json.RawMessage(`{"config":{"mcp_servers":{
						"inherited-denied":{"command":"never-start"},
						"allowed.with.dot":{"command":"probe","enabled_tools":["read"]},
						"sdk":{"command":"shadowed-server"},
						"already-disabled":{"enabled":false},
						"intersection":{"enabled_tools":["read"]}
					}}}`)}, nil
				}
				require.Equal(t, method, gotMethod)
				cfg, ok := params["config"].(map[string]any)
				require.True(t, ok)
				require.Equal(t, "high", cfg["model_reasoning_effort"])
				overrides, ok := cfg["mcp_servers"].(map[string]any)
				require.True(t, ok)
				require.Equal(t, map[string]any{"enabled": false}, overrides["inherited-denied"])
				require.Equal(t, map[string]any{"enabled": false}, overrides["sdk"])
				require.Equal(t, map[string]any{"enabled_tools": []string{"read"}}, overrides["allowed.with.dot"])
				require.Equal(t, map[string]any{"enabled_tools": []string{"read"}}, overrides["already-disabled"], "must not set enabled=true")
				require.Equal(t, map[string]any{"enabled": false}, overrides["intersection"])
				return &RPCResponse{Result: json.RawMessage(`{"thread":{"id":"policy-thread"}}`)}, nil
			}
			request := map[string]any{"cwd": "/policy-cwd", "config": map[string]any{"model_reasoning_effort": "high"}}
			if method != "thread/start" {
				request["resume"] = "old-thread"
				request["forkSession"] = method == "thread/fork"
			}
			require.NoError(t, adapter.handleInitialize(t.Context(), "init", request))
			calls := mock.getSentRequests()
			require.Len(t, calls, 2)
			require.Equal(t, "config/read", calls[0].Method)
			require.Equal(t, method, calls[1].Method)
		})
	}
}

func TestMCPAllowlistsFailClosed(t *testing.T) {
	for _, result := range []string{"rpc-error", "nil-response", `{}`, `null`, `{"config":[]}`, `{"config":{"mcp_servers":null}}`, `{"config":{"mcp_servers":[]}}`, `{"config":{"mcp_servers":{"probe":{"enabled_tools":42}}}}`} {
		t.Run(result, func(t *testing.T) {
			mock := newMockAppServerRPC()
			adapter := newTestAdapter(mock)
			adapter.options = &config.Options{MCPToolAllowlist: map[string][]string{"probe": {"read"}}}
			mock.sendRequestFunc = func(_ context.Context, method string, _ any) (*RPCResponse, error) {
				require.Equal(t, "config/read", method, "failure must prevent thread creation")
				if result == "rpc-error" {
					return nil, errors.New("synthetic failure")
				}
				if result == "nil-response" {
					return nil, nil //nolint:nilnil // Deliberately malformed RPC response exercises fail-closed behavior.
				}
				return &RPCResponse{Result: json.RawMessage(result)}, nil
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

func TestMCPAllowlistsRejectLateConfigOverrides(t *testing.T) {
	for _, key := range []string{"mcp_servers", "mcp_servers.new.command", "profile", "profiles", "profiles.other.mcp_servers"} {
		t.Run(key, func(t *testing.T) {
			mock := newMockAppServerRPC()
			adapter := newTestAdapter(mock)
			adapter.options = &config.Options{MCPServerAllowlist: []string{}}
			err := adapter.applyMCPAllowlists(t.Context(), map[string]any{"config": map[string]any{key: "override"}})
			require.ErrorContains(t, err, "cannot be combined")
			require.Empty(t, mock.getSentRequests())
		})
	}
}

func TestMCPAllowlistsBlockGlobalStatusSnapshot(t *testing.T) {
	mock := newMockAppServerRPC()
	adapter := newTestAdapter(mock)
	adapter.options = &config.Options{MCPServerAllowlist: []string{"allowed"}}
	require.NoError(t, adapter.handleMCPStatus(t.Context(), "status"))
	require.Empty(t, mock.getSentRequests(), "status RPC must not start excluded servers")
	response := <-adapter.messages
	body, ok := response["response"].(map[string]any)
	require.True(t, ok)
	require.Equal(t, "error", body["subtype"])
}
