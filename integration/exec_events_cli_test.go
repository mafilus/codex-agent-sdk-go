//go:build codex_cli

package integration

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	codexsdk "github.com/mafilus/codex-agent-sdk-go"
	"github.com/stretchr/testify/require"
)

// TestExecEventsCLI exercises the real exec JSONL encoder against a loopback
// model. The image attempt deliberately fails on a missing file; its completed
// generic tool_call has no result payload, and must not become empty text.
func TestExecEventsCLI(t *testing.T) {
	cli := os.Getenv("CODEX_SDK_CLI_ALLOWLIST_PATH")
	if cli == "" {
		t.Skip("set CODEX_SDK_CLI_ALLOWLIST_PATH to a real Codex CLI 0.179.0 executable")
	}
	home, workspace := t.TempDir(), t.TempDir()
	var requests atomic.Int32
	var observedToolOutput atomic.Bool
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer r.Body.Close()
		var request struct {
			Input []struct {
				Type   string `json:"type"`
				CallID string `json:"call_id"` //nolint:tagliatelle // Responses API wire field.
			} `json:"input"`
		}
		if json.NewDecoder(r.Body).Decode(&request) != nil {
			http.Error(w, "invalid fixture request", http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		if requests.Add(1) == 1 {
			arguments, err := json.Marshal(map[string]string{"path": filepath.Join(workspace, "missing-fixture.png")})
			if err != nil {
				t.Error(err)
				return
			}
			item := map[string]any{"type": "function_call", "id": "fixture-tool", "call_id": "fixture-image-call", "name": "view_image", "arguments": string(arguments)}
			writeNativeFixtureEvent(t, w, "response.output_item.added", map[string]any{"output_index": 0, "item": item})
			writeNativeFixtureEvent(t, w, "response.output_item.done", map[string]any{"output_index": 0, "item": item})
			writeNativeFixtureEvent(t, w, "response.completed", map[string]any{"response": map[string]any{"id": "fixture-first", "status": "completed", "output": []any{item}, "usage": map[string]any{"input_tokens": 1, "output_tokens": 1, "total_tokens": 2}}})
			return
		}
		for _, input := range request.Input {
			if input.Type == "function_call_output" && input.CallID == "fixture-image-call" {
				observedToolOutput.Store(true)
			}
		}
		item := map[string]any{"type": "message", "id": "fixture-message", "role": "assistant", "status": "completed",
			"content": []any{map[string]any{"type": "output_text", "text": "candidate-ready", "annotations": []any{}}}}
		writeNativeFixtureEvent(t, w, "response.output_item.added", map[string]any{"output_index": 0, "item": item})
		writeNativeFixtureEvent(t, w, "response.output_text.delta", map[string]any{"item_id": "fixture-message", "output_index": 0, "content_index": 0, "delta": "candidate-ready"})
		writeNativeFixtureEvent(t, w, "response.output_item.done", map[string]any{"output_index": 0, "item": item})
		writeNativeFixtureEvent(t, w, "response.completed", map[string]any{"response": map[string]any{"id": "fixture-final", "status": "completed", "output": []any{item}, "usage": map[string]any{"input_tokens": 3, "output_tokens": 2, "total_tokens": 5}}})
	}))
	defer backend.Close()
	config := fmt.Sprintf("model = %q\nmodel_provider = %q\n[features]\nview_image = true\n[model_providers.fixture]\nname = %q\nbase_url = %q\nwire_api = %q\nrequires_openai_auth = false\n", "sdk-exec-fixture", "fixture", "fixture", backend.URL, "responses")
	require.NoError(t, os.WriteFile(filepath.Join(home, "config.toml"), []byte(config), 0o600))
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	var text strings.Builder
	var attempts, terminals int
	for message, err := range codexsdk.Query(ctx, "Return the fixture response.",
		codexsdk.WithCliPath(cli), codexsdk.WithCwd(workspace), codexsdk.WithSandbox("read-only"),
		codexsdk.WithEnv(map[string]string{"HOME": home, "CODEX_HOME": home, "OPENAI_API_KEY": "", "CODEX_API_KEY": ""}),
	) {
		require.NoError(t, err)
		switch msg := message.(type) {
		case *codexsdk.AssistantMessage:
			for _, block := range msg.Content {
				switch content := block.(type) {
				case *codexsdk.ToolUseBlock:
					if content.Name == "view_image" {
						attempts++
						require.NotNil(t, msg.Origin)
						require.Equal(t, "tool_call", msg.Origin.ItemType)
						require.Len(t, msg.Content, 1, "generic attempt must not invent a result")
						require.Empty(t, content.Input)
					}
				case *codexsdk.TextBlock:
					text.WriteString(content.Text)
				}
			}
		case *codexsdk.ResultMessage:
			terminals++
			if msg.Result != nil {
				require.False(t, msg.IsError, "fixture terminal error: %s", *msg.Result)
			}
			require.False(t, msg.IsError)
		}
	}
	require.Positive(t, attempts, "the real exec encoder must expose the generic attempt")
	require.True(t, observedToolOutput.Load(), "the engine must execute the attempt and feed back its result")
	require.Contains(t, text.String(), "candidate-ready")
	require.Equal(t, 1, terminals)
}
