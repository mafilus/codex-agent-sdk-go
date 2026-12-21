package subprocess

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/mafilus/codex-agent-sdk-go/internal/config"
	"github.com/stretchr/testify/require"
)

func TestExclusiveSDKToolsRequireAcknowledgment(t *testing.T) {
	for _, ack := range []any{nil, false, "true", float64(1), true} {
		t.Run(string(mustJSON(t, ack)), func(t *testing.T) {
			rpc := newMockAppServerRPC()
			rpc.sendRequestFunc = func(_ context.Context, method string, params any) (*RPCResponse, error) {
				require.Equal(t, "thread/start", method)
				payload, ok := params.(map[string]any)
				require.True(t, ok)
				require.Equal(t, true, payload["isolatedDynamicTools"])
				require.Equal(t, true, payload["ephemeral"])
				require.Equal(t, []any{}, payload["environments"])
				require.Equal(t, "", payload["baseInstructions"])
				require.Equal(t, "runtime instructions", payload["developerInstructions"])
				require.NotContains(t, payload, "allowedTools")
				result := map[string]any{"thread": map[string]any{"id": "isolated-thread"}}
				if ack != nil {
					result["isolatedDynamicTools"] = ack
				}
				return &RPCResponse{Result: mustJSON(t, result)}, nil
			}
			adapter := newTestAdapter(rpc)
			adapter.options = &config.Options{ExclusiveSDKTools: true}
			require.NoError(t, adapter.handleInitialize(t.Context(), "init", map[string]any{
				"systemPrompt": "runtime instructions", "allowedTools": []string{"exec"},
			}))
			response := <-adapter.messages
			control, ok := response["response"].(map[string]any)
			require.True(t, ok)
			if ack == true {
				require.Equal(t, "success", control["subtype"])
			} else {
				require.Equal(t, "error", control["subtype"])
				require.Contains(t, control["error"], "not acknowledged")
			}
			require.Len(t, rpc.getSentRequests(), 1, "no turn may be started during acknowledgment")
		})
	}
}

func mustJSON(t *testing.T, value any) json.RawMessage {
	t.Helper()
	data, err := json.Marshal(value)
	require.NoError(t, err)
	return data
}

func TestExclusiveSDKToolsBlocksMCPStatusAndPlanMode(t *testing.T) {
	rpc := newMockAppServerRPC()
	adapter := newTestAdapter(rpc)
	adapter.options = &config.Options{ExclusiveSDKTools: true}
	require.NoError(t, adapter.handleMCPStatus(t.Context(), "status"))
	require.NoError(t, adapter.handleSetPermissionMode("plan", map[string]any{"mode": "plan"}))
	require.Empty(t, rpc.getSentRequests(), "excluded MCP processes must not be started by status inspection")
	for range 2 {
		event := <-adapter.messages
		response, ok := event["response"].(map[string]any)
		require.True(t, ok)
		require.Equal(t, "error", response["subtype"])
	}
}
