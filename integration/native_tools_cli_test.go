//go:build codex_cli

package integration

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	codexsdk "github.com/mafilus/codex-agent-sdk-go"
	"github.com/stretchr/testify/require"
)

type nativeFixtureResult struct {
	tools    []allowlistFixtureTool
	requests []string
}

// TestDisabledNativeToolsCLI first establishes an enabled inventory, then
// removes each tool/family individually. The local backend sends unsolicited
// calls anyway: the engine must reject them before execution, even with full
// access and inherited configuration trying to enable the same tool.
func TestDisabledNativeToolsCLI(t *testing.T) {
	cli := os.Getenv("CODEX_SDK_CLI_ALLOWLIST_PATH")
	if cli == "" {
		t.Skip("set CODEX_SDK_CLI_ALLOWLIST_PATH to a real Codex CLI 0.171.0+ executable")
	}
	baseline := runNativeFixture(t, cli, "client", nil, nil)
	t.Logf("enabled fixture inventory: %v", allowlistFixtureToolNames(baseline.tools, ""))
	for _, tool := range []string{"exec_command", "write_stdin", "view_image", "update_plan", "request_user_input", "request_permissions", "spawn_agent", "web_search", "sleep", "new_context", "get_context_remaining", "get_goal", "create_goal", "update_goal"} {
		t.Run(tool, func(t *testing.T) {
			target, ok := findNativeFixtureTool(baseline.tools, "", tool)
			require.True(t, ok, "the fixture must expose %s before its disablement is tested", tool)
			result := runNativeFixture(t, cli, "client", []string{tool}, &target)
			_, stillExposed := findNativeFixtureTool(result.tools, "", tool)
			require.False(t, stillExposed, "disabled native tool must not reach the model")
			require.GreaterOrEqual(t, len(result.requests), 2, "the engine must return the rejected call to the model")
			require.Contains(t, strings.Join(result.requests[1:], "\n"), "unsupported call:", "an approval or argument error does not prove handler removal")
		})
	}
	for _, api := range []string{"query", "stream"} {
		t.Run(api, func(t *testing.T) {
			result := runNativeFixture(t, cli, api, []string{"shell", "view_image", "update_plan", "request_user_input", "request_permissions", "multi_agent", "web_search", "sleep", "new_context", "goals"}, nil)
			for _, tool := range []string{"exec_command", "write_stdin", "view_image", "update_plan", "request_user_input", "request_permissions", "spawn_agent", "web_search", "sleep", "new_context", "get_context_remaining", "get_goal", "create_goal", "update_goal"} {
				_, found := findNativeFixtureTool(result.tools, "", tool)
				require.False(t, found, tool)
			}
			require.Empty(t, result.tools, "the fixture's complete native inventory must be removable")
		})
	}
}

type nativeFixtureTarget struct {
	name      string
	namespace string
}

func findNativeFixtureTool(tools []allowlistFixtureTool, namespace, name string) (nativeFixtureTarget, bool) {
	for _, tool := range tools {
		if len(tool.Tools) > 0 {
			if result, found := findNativeFixtureTool(tool.Tools, tool.Name, name); found {
				return result, true
			}
		} else if tool.Name == name || (tool.Name == "" && tool.Type == name) {
			return nativeFixtureTarget{name: name, namespace: namespace}, true
		}
	}
	return nativeFixtureTarget{}, false
}

func runNativeFixture(t *testing.T, cli, api string, disabled []string, forged *nativeFixtureTarget) nativeFixtureResult {
	t.Helper()
	home, workspace := t.TempDir(), t.TempDir()
	marker := filepath.Join(workspace, "forbidden-native-effect")
	var callbackCalls atomic.Int32
	var mu sync.Mutex
	var result nativeFixtureResult
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer r.Body.Close()
		data, err := io.ReadAll(r.Body)
		if err != nil {
			http.Error(w, "fixture read failure", http.StatusBadRequest)
			return
		}
		var request struct {
			Tools []allowlistFixtureTool `json:"tools"`
		}
		if json.Unmarshal(data, &request) != nil {
			http.Error(w, "invalid fixture request", http.StatusBadRequest)
			return
		}
		mu.Lock()
		first := len(result.requests) == 0
		if first {
			result.tools = request.Tools
		}
		result.requests = append(result.requests, string(data))
		mu.Unlock()
		w.Header().Set("Content-Type", "text/event-stream")
		if first && forged != nil {
			arguments := map[string]any{}
			if forged.name == "exec_command" {
				arguments["cmd"] = "printf forbidden > " + strconv.Quote(marker)
			}
			encoded, marshalErr := json.Marshal(arguments)
			if marshalErr != nil {
				t.Errorf("encode fixture arguments: %v", marshalErr)
				return
			}
			item := map[string]any{"type": "function_call", "id": "fixture-item", "call_id": "fixture-call", "name": forged.name, "arguments": string(encoded)}
			if forged.namespace != "" {
				item["namespace"] = forged.namespace
			}
			writeNativeFixtureEvent(t, w, "response.output_item.added", map[string]any{"output_index": 0, "item": item})
			writeNativeFixtureEvent(t, w, "response.output_item.done", map[string]any{"output_index": 0, "item": item})
			writeNativeFixtureEvent(t, w, "response.completed", map[string]any{"response": map[string]any{"id": "fixture-response-1", "status": "completed", "output": []any{item}, "usage": map[string]any{"input_tokens": 1, "output_tokens": 1, "total_tokens": 2}}})
			return
		}
		writeNativeFixtureEvent(t, w, "response.completed", map[string]any{"response": map[string]any{"id": "fixture-response-final", "status": "completed", "output": []any{}, "usage": map[string]any{"input_tokens": 1, "output_tokens": 0, "total_tokens": 1}}})
	}))
	defer backend.Close()
	config := fmt.Sprintf(`model = "sdk-native-fixture"
model_provider = "fixture"
web_search = "cached"
[model_providers.fixture]
name = "fixture"
base_url = %q
wire_api = "responses"
requires_openai_auth = false
[agents]
enabled = true
[tools.update_plan]
enabled = true
[tools.experimental_request_user_input]
enabled = true
[features]
shell_tool = true
view_image = true
request_permissions_tool = true
token_budget = true
sleep_tool = {enabled = true, mode = "always_on"}
`, backend.URL)
	require.NoError(t, os.WriteFile(filepath.Join(home, "config.toml"), []byte(config), 0o600))
	opts := []codexsdk.Option{
		codexsdk.WithCliPath(cli), codexsdk.WithCwd(workspace),
		codexsdk.WithEnv(map[string]string{"HOME": home, "CODEX_HOME": home, "OPENAI_API_KEY": "", "CODEX_API_KEY": ""}),
		codexsdk.WithPermissionMode("bypassPermissions"), codexsdk.WithSandbox("danger-full-access"),
		codexsdk.WithMCPServerAllowlist(),
		codexsdk.WithOnUserInput(func(context.Context, *codexsdk.UserInputRequest) (*codexsdk.UserInputResponse, error) {
			callbackCalls.Add(1)
			return &codexsdk.UserInputResponse{Answers: map[string]*codexsdk.UserInputAnswer{}}, nil
		}),
	}
	if len(disabled) > 0 {
		rawConfig := map[string]string{"web_search": "live"}
		if slices.Contains(disabled, "view_image") {
			rawConfig["features.view_image"] = "true"
		}
		opts = append(opts, codexsdk.WithConfig(rawConfig), codexsdk.WithDisabledNativeTools(disabled...))
	}
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	terminal := false
	check := func(message codexsdk.Message, err error) {
		require.NoError(t, err)
		if m, ok := message.(*codexsdk.ResultMessage); ok {
			require.False(t, m.IsError)
			terminal = true
		}
	}
	switch api {
	case "query":
		for message, err := range codexsdk.Query(ctx, "Return an empty response.", opts...) {
			check(message, err)
		}
	case "stream":
		messages := codexsdk.SingleMessage("Return an empty response.")
		for message, err := range codexsdk.QueryStream(ctx, messages, opts...) {
			check(message, err)
		}
	default:
		client := codexsdk.NewClient()
		defer func() { require.NoError(t, client.Close()) }()
		require.NoError(t, client.Start(ctx, opts...))
		require.NoError(t, client.Query(ctx, "Return an empty response."))
		for message, err := range client.ReceiveResponse(ctx) {
			check(message, err)
		}
	}
	require.True(t, terminal, "a conversation must complete under the native disables")
	require.Zero(t, callbackCalls.Load())
	_, err := os.Stat(marker)
	require.ErrorIs(t, err, os.ErrNotExist, "disabled shell must not create the marker")
	mu.Lock()
	defer mu.Unlock()
	return result
}

func writeNativeFixtureEvent(t *testing.T, w io.Writer, name string, payload map[string]any) {
	t.Helper()
	payload["type"] = name
	data, err := json.Marshal(payload)
	if err != nil {
		t.Errorf("encode fixture event: %v", err)
		return
	}
	if _, err := fmt.Fprintf(w, "event: %s\ndata: %s\n\n", name, data); err != nil {
		t.Errorf("write fixture event: %v", err)
	}
}
