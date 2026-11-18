package message

import (
	"encoding/json"
	"log/slog"
	"testing"

	"github.com/stretchr/testify/require"
)

func originJSON(t *testing.T, msg Message) map[string]any {
	t.Helper()
	encoded, err := json.Marshal(msg)
	require.NoError(t, err)
	var record map[string]any
	require.NoError(t, json.Unmarshal(encoded, &record))
	origin, ok := record["origin"].(map[string]any)
	require.True(t, ok, "normalized message must preserve structural origin")
	return origin
}

func TestUnknownItemPreservesOriginWithoutToolSemantics(t *testing.T) {
	msg, err := Parse(slog.Default(), map[string]any{
		"type": "item.completed",
		"item": map[string]any{
			"type": "dynamicToolCall", "id": "item-7", "text": "unchanged text",
			"arguments": "private-argument-canary", "result": "private-result-canary",
		},
	})
	require.NoError(t, err)
	assistant, ok := msg.(*AssistantMessage)
	require.True(t, ok)
	require.Len(t, assistant.Content, 1)
	text, ok := assistant.Content[0].(*TextBlock)
	require.True(t, ok, "unknown item must not become an invented tool call")
	require.Equal(t, "unchanged text", text.Text)
	require.Equal(t, map[string]any{
		"event_type": "item.completed", "item_type": "dynamicToolCall", "item_id": "item-7",
	}, originJSON(t, msg))
}

func TestNativeTurnPreservesOriginAndErrorProjection(t *testing.T) {
	msg, err := Parse(slog.Default(), map[string]any{
		"type": "turn.completed", "turn_id": "turn-8", "status": "failed",
		"error": map[string]any{"message": "private-error-canary"},
	})
	require.NoError(t, err)
	result, ok := msg.(*ResultMessage)
	require.True(t, ok)
	require.True(t, result.IsError, "v0.2.3 native error projection must remain intact")
	require.Equal(t, map[string]any{
		"event_type": "turn.completed", "turn_id": "turn-8", "status": "failed",
	}, originJSON(t, msg))
}

func TestKnownToolItemKeepsMappingAndOrigin(t *testing.T) {
	msg, err := Parse(slog.Default(), map[string]any{
		"type": "item.completed", "turn_id": "turn-9",
		"item": map[string]any{
			"type": "command_execution", "id": "item-9", "command": "true", "status": "completed",
		},
	})
	require.NoError(t, err)
	assistant, ok := msg.(*AssistantMessage)
	require.True(t, ok)
	require.Len(t, assistant.Content, 2)
	call, ok := assistant.Content[0].(*ToolUseBlock)
	require.True(t, ok)
	require.Equal(t, "Bash", call.Name)
	result, ok := assistant.Content[1].(*ToolResultBlock)
	require.True(t, ok)
	require.Equal(t, call.ID, result.ToolUseID)
	require.False(t, result.IsError)
	require.Equal(t, map[string]any{
		"event_type": "item.completed", "item_type": "command_execution", "item_id": "item-9",
		"turn_id": "turn-9", "status": "completed",
	}, originJSON(t, msg))
}

func TestLegacyMessagesOmitOrigin(t *testing.T) {
	for _, msg := range []Message{
		&AssistantMessage{Type: "assistant"},
		&ResultMessage{Type: "result"},
	} {
		encoded, err := json.Marshal(msg)
		require.NoError(t, err)
		var record map[string]any
		require.NoError(t, json.Unmarshal(encoded, &record))
		require.NotContains(t, record, "origin", "absent origin must not acquire invented metadata")
	}
}
