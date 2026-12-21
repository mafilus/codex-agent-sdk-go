package message

import (
	"encoding/json"
	"log/slog"
	"testing"

	"github.com/stretchr/testify/require"
)

// Payload shapes follow rust-v0.179.0/codex-rs/exec/src/exec_events.rs.
func TestCodex179GenericToolAttempt(t *testing.T) {
	for _, event := range []string{"item.started", "item.completed"} {
		t.Run(event, func(t *testing.T) {
			msg, err := Parse(slog.Default(), map[string]any{
				"type": event, "turn_id": "turn-1",
				"item": map[string]any{"type": "tool_call", "id": "call-1", "tool": "view_image"},
			})
			require.NoError(t, err)
			assistant, ok := msg.(*AssistantMessage)
			require.True(t, ok)
			require.Nil(t, assistant.Error)
			require.Len(t, assistant.Content, 1, "no output exists from which to synthesize a tool result")
			call, ok := assistant.Content[0].(*ToolUseBlock)
			require.True(t, ok)
			require.Equal(t, "view_image", call.Name)
			require.Equal(t, "call-1", call.ID)
			require.Empty(t, call.Input)
			require.Equal(t, &MessageOrigin{EventType: event, ItemType: "tool_call", ItemID: "call-1", TurnID: "turn-1"}, assistant.Origin)
		})
	}
}

func TestCodex179LifecycleItems(t *testing.T) {
	items := []map[string]any{
		{"type": "function_call_output", "name": "probe"},
		{"type": "hook_prompt"},
		{"type": "sub_agent_activity", "kind": "completed"},
		{"type": "collab_tool_call", "tool": "interrupt_agent", "status": "interrupted",
			"sender_thread_id": "sender", "receiver_thread_ids": []any{"receiver"},
			"agents_states": map[string]any{"receiver": map[string]any{"status": "completed", "message": "done"}}},
	}
	for _, item := range items {
		itemType, ok := item["type"].(string)
		require.True(t, ok)
		for _, event := range []string{"item.started", "item.completed"} {
			t.Run(itemType+"/"+event, func(t *testing.T) {
				item["id"] = "item-1"
				data := map[string]any{"type": event, "turn_id": "turn-1", "item": item}
				msg, err := Parse(slog.Default(), data)
				require.NoError(t, err)
				system, ok := msg.(*SystemMessage)
				require.True(t, ok, "a lifecycle fact must not become empty assistant text or a new tool invocation")
				require.Equal(t, event+"."+itemType, system.Subtype)
				require.Equal(t, data, system.Data, "retain identifiers and lifecycle fields")
			})
		}
	}
}

func TestCodex179WarningSeverity(t *testing.T) {
	for _, severity := range []string{"warning", "", "future-severity"} {
		t.Run("severity="+severity, func(t *testing.T) {
			item := map[string]any{"type": "error", "id": "warning-1", "message": "fixture diagnostic"}
			if severity != "" {
				item["severity"] = severity
			}
			data := map[string]any{"type": "item.completed", "item": item}
			msg, err := Parse(slog.Default(), data)
			require.NoError(t, err)
			if severity == "warning" {
				system, ok := msg.(*SystemMessage)
				require.True(t, ok)
				require.Equal(t, "warning", system.Subtype)
				require.Equal(t, data, system.Data)
				return
			}
			assistant, ok := msg.(*AssistantMessage)
			require.True(t, ok)
			require.NotNil(t, assistant.Error, "legacy and unrecognized severities retain error behavior")
		})
	}
}

func TestCodex179TerminalUsage(t *testing.T) {
	var data map[string]any
	require.NoError(t, json.Unmarshal([]byte(`{"type":"turn.completed","usage":{"input_tokens":21,"cached_input_tokens":8,"cache_write_input_tokens":3,"output_tokens":5,"reasoning_output_tokens":2}}`), &data))
	msg, err := Parse(slog.Default(), data)
	require.NoError(t, err)
	result, ok := msg.(*ResultMessage)
	require.True(t, ok)
	require.False(t, result.IsError)
	require.Equal(t, &Usage{InputTokens: 21, CachedInputTokens: 8, OutputTokens: 5, ReasoningOutputTokens: 2}, result.Usage)
}
