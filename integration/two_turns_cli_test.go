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

// TestTwoTurnsCLI checks the context sent by the real CLI and the SDK's terminal
// routing. The fixture verifies history transport; it does not test model recall.
func TestTwoTurnsCLI(t *testing.T) {
	cli := os.Getenv("CODEX_SDK_CLI_ALLOWLIST_PATH")
	if cli == "" {
		t.Skip("set CODEX_SDK_CLI_ALLOWLIST_PATH to a real Codex CLI executable")
	}
	const token = "sdkprobecontrolledtwoturns"
	home, workspace := t.TempDir(), t.TempDir()
	var requests atomic.Int32
	var retained atomic.Bool
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer r.Body.Close()
		var request struct {
			Input              json.RawMessage `json:"input"`
			PreviousResponseID string          `json:"previous_response_id"` //nolint:tagliatelle // Responses API wire field.
		}
		if json.NewDecoder(r.Body).Decode(&request) != nil {
			http.Error(w, "invalid fixture request", http.StatusBadRequest)
			return
		}
		n := requests.Add(1)
		text := "OK"
		if n == 1 {
			if !strings.Contains(string(request.Input), token) {
				t.Error("the initial token did not reach the model request")
			}
		} else {
			retained.Store(strings.Contains(string(request.Input), token) || request.PreviousResponseID == "fixture-turn-1")
			text = token
		}
		id := fmt.Sprintf("message-%d", n)
		item := map[string]any{"type": "message", "id": id, "role": "assistant", "status": "completed",
			"content": []any{map[string]any{"type": "output_text", "text": text, "annotations": []any{}}}}
		w.Header().Set("Content-Type", "text/event-stream")
		writeNativeFixtureEvent(t, w, "response.output_item.added", map[string]any{"output_index": 0, "item": item})
		writeNativeFixtureEvent(t, w, "response.output_text.delta", map[string]any{"item_id": id, "output_index": 0, "content_index": 0, "delta": text})
		writeNativeFixtureEvent(t, w, "response.output_item.done", map[string]any{"output_index": 0, "item": item})
		writeNativeFixtureEvent(t, w, "response.completed", map[string]any{"response": map[string]any{"id": fmt.Sprintf("fixture-turn-%d", n), "status": "completed", "output": []any{item}, "usage": map[string]any{"input_tokens": 3, "output_tokens": 2, "total_tokens": 5}}})
	}))
	defer backend.Close()
	config := fmt.Sprintf("model = %q\nmodel_provider = %q\n[model_providers.fixture]\nname = %q\nbase_url = %q\nwire_api = %q\nrequires_openai_auth = false\n", "sdk-context-fixture", "fixture", "fixture", backend.URL, "responses")
	require.NoError(t, os.WriteFile(filepath.Join(home, "config.toml"), []byte(config), 0o600))
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	client := codexsdk.NewClient()
	defer func() { require.NoError(t, client.Close()) }()
	require.NoError(t, client.Start(ctx, codexsdk.WithCliPath(cli), codexsdk.WithCwd(workspace), codexsdk.WithSandbox("read-only"),
		codexsdk.WithEnv(map[string]string{"HOME": home, "CODEX_HOME": home, "OPENAI_API_KEY": "", "CODEX_API_KEY": ""})))
	var first *codexsdk.ResultMessage
	for turn, prompt := range []string{"Remember " + token + " and reply OK.", "Return the token from the previous turn."} {
		require.NoError(t, client.Query(ctx, prompt))
		var text strings.Builder
		var result *codexsdk.ResultMessage
		for msg, err := range client.ReceiveResponse(ctx) {
			require.NoError(t, err)
			switch message := msg.(type) {
			case *codexsdk.AssistantMessage:
				for _, block := range message.Content {
					if content, ok := block.(*codexsdk.TextBlock); ok {
						text.WriteString(content.Text)
					}
				}
			case *codexsdk.ResultMessage:
				require.Nil(t, result, "one terminal per turn")
				result = message
			}
		}
		require.NotNil(t, result)
		require.False(t, result.IsError)
		require.NotNil(t, result.Origin)
		require.NotEmpty(t, result.Origin.TurnID)
		if turn == 0 {
			first = result
			require.Contains(t, text.String(), "OK")
		} else {
			require.Equal(t, first.SessionID, result.SessionID)
			require.NotEqual(t, first.Origin.TurnID, result.Origin.TurnID)
			require.Contains(t, text.String(), token)
		}
	}
	require.EqualValues(t, 2, requests.Load())
	require.True(t, retained.Load(), "second model request must retain first input or reference its server response")
}
