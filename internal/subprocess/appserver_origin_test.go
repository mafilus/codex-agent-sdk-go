package subprocess

import (
	"encoding/json"
	"log/slog"
	"testing"

	"github.com/mafilus/codex-agent-sdk-go/internal/message"
	"github.com/stretchr/testify/require"
)

func TestAppServerUnknownItemOriginSurvivesMessageParsing(t *testing.T) {
	adapter := &AppServerAdapter{log: slog.Default()}
	event := adapter.translateNotification(&RPCNotification{
		Method: "item/completed",
		Params: json.RawMessage(`{"item":{"type":"dynamicToolCall","id":"item-11","text":"existing text","arguments":{"private":"argument-canary"},"result":"result-canary"}}`),
	})
	msg, err := message.Parse(slog.Default(), event)
	require.NoError(t, err)
	assistant, ok := msg.(*message.AssistantMessage)
	require.True(t, ok)
	require.Equal(t, &message.MessageOrigin{
		EventType: "item.completed", ItemType: "dynamicToolCall", ItemID: "item-11",
	}, assistant.Origin)
	require.Len(t, assistant.Content, 1)
	_, text := assistant.Content[0].(*message.TextBlock)
	require.True(t, text, "preservation does not invent an SDK tool handler")
	encoded, err := json.Marshal(assistant.Origin)
	require.NoError(t, err)
	require.NotContains(t, string(encoded), "canary")
}

func TestAppServerNativeTerminalOriginSurvivesMessageParsing(t *testing.T) {
	for _, status := range []string{"completed", "failed", "interrupted"} {
		t.Run(status, func(t *testing.T) {
			adapter := &AppServerAdapter{log: slog.Default()}
			params, err := json.Marshal(map[string]any{
				"turn": map[string]any{
					"id": "turn-12", "status": status,
					"error": map[string]any{"message": "error-canary"},
				},
			})
			require.NoError(t, err)
			event := adapter.translateNotification(&RPCNotification{Method: "turn/completed", Params: params})
			msg, err := message.Parse(slog.Default(), event)
			require.NoError(t, err)
			result, ok := msg.(*message.ResultMessage)
			require.True(t, ok)
			require.Equal(t, &message.MessageOrigin{
				EventType: "turn.completed", TurnID: "turn-12", Status: status,
			}, result.Origin)
			require.Equal(t, status != "completed", result.IsError)
			encoded, err := json.Marshal(result.Origin)
			require.NoError(t, err)
			require.NotContains(t, string(encoded), "error-canary")
		})
	}
}
