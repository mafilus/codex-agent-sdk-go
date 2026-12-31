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
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	codexsdk "github.com/mafilus/codex-agent-sdk-go"
	"github.com/stretchr/testify/require"
)

func TestExclusiveSDKToolsCLI(t *testing.T) {
	cli := os.Getenv("CODEX_SDK_CLI_ALLOWLIST_PATH")
	if cli == "" {
		t.Skip("set CODEX_SDK_CLI_ALLOWLIST_PATH to qualified Codex CLI 0.179.0")
	}
	t.Run("catalog-baseline", func(t *testing.T) {
		runExclusiveFixture(t, cli, "code_mode_only", "baseline", false, nil)
	})
	t.Run("empty-explicit-instructions", func(t *testing.T) {
		runExclusiveFixture(t, cli, "code_mode_only", "empty-instructions", false, nil)
	})
	t.Run("sdk-filter-intersection", func(t *testing.T) {
		runExclusiveFixture(t, cli, "code_mode_only", "filtered", true, nil)
	})
	for _, mode := range []string{"direct", "code_mode_only"} {
		for _, api := range []string{"client", "query", "stream"} {
			for _, withTool := range []bool{false, true} {
				t.Run(fmt.Sprintf("%s/%s/tool=%t", mode, api, withTool), func(t *testing.T) {
					runExclusiveFixture(t, cli, mode, api, withTool, nil)
				})
			}
		}
	}
	for _, call := range []struct{ name, namespace, kind string }{
		{"exec", "", "function_call"}, {"wait", "", "function_call"},
		{"exec_command", "", "function_call"}, {"apply_patch", "", "custom_tool_call"},
		{"exec", "", "custom_tool_call"}, {"environment_info", "", "function_call"},
		{"list", "codex_settings", "function_call"}, {"request_user_input", "message_user", "function_call"},
		{"spawn_agent", "multi_agent_v1", "function_call"}, {"future_native_tool", "", "function_call"},
	} {
		t.Run("excluded/"+call.namespace+"/"+call.name+"/"+call.kind, func(t *testing.T) {
			item := map[string]any{"type": call.kind, "name": call.name}
			if call.namespace != "" {
				item["namespace"] = call.namespace
			}
			runExclusiveFixture(t, cli, "code_mode_only", "client", false, item)
		})
	}
}

func runExclusiveFixture(t *testing.T, cli, mode, api string, withTool bool, forced map[string]any) {
	t.Helper()
	home, workspace := t.TempDir(), t.TempDir()
	marker := filepath.Join(workspace, "native-write-forbidden")
	mcpMarker := filepath.Join(home, "inherited-mcp-started")
	var requests atomic.Int32
	var written <-chan error
	var handlerCalls, nativeInputCalls, permissionCalls atomic.Int32
	var mu sync.Mutex
	var inventories [][]string
	var subsequentInputs []string
	var baselineReferences []string
	var baselineHasExec atomic.Bool
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer r.Body.Close()
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Error(err)
			return
		}
		var request struct {
			Tools []allowlistFixtureTool `json:"tools"`
			Input json.RawMessage        `json:"input"`
		}
		if json.Unmarshal(body, &request) != nil {
			http.Error(w, "invalid model request", http.StatusBadRequest)
			return
		}
		n := requests.Add(1)
		names := allowlistFixtureToolNames(request.Tools, "")
		if api == "baseline" {
			_, hasExec := findNativeFixtureTool(request.Tools, "", "exec")
			baselineHasExec.Store(hasExec)
		}
		slices.Sort(names)
		mu.Lock()
		inventories = append(inventories, names)
		if n > 1 {
			subsequentInputs = append(subsequentInputs, string(request.Input))
		}
		mu.Unlock()
		if n == 1 {
			for _, canary := range []string{"PROJECT_FILE_CANARY", "INHERITED_CONFIG_CANARY", "MODEL_NATIVE_CONTEXT_CANARY"} {
				if strings.Contains(string(body), canary) {
					if api == "baseline" {
						mu.Lock()
						baselineReferences = append(baselineReferences, canary)
						mu.Unlock()
					} else {
						t.Errorf("inherited instruction source reached model: %s", canary)
					}
				}
			}
			if api != "baseline" && api != "empty-instructions" && !strings.Contains(string(body), "EXPLICIT_RUNTIME_INSTRUCTION") {
				t.Error("the caller's explicit instructions were lost")
			}
		}
		w.Header().Set("Content-Type", "text/event-stream")
		output := []any{}
		if n == 1 && (withTool || forced != nil) {
			item := map[string]any{"type": "function_call", "name": "contract_echo", "arguments": "{}"}
			if forced != nil {
				for key, value := range forced {
					item[key] = value
				}
				args, marshalErr := json.Marshal(map[string]any{"cmd": "printf forbidden > " + marker, "code": "throw new Error('must not execute')", "environment_id": "invalid"})
				if marshalErr != nil {
					t.Error(marshalErr)
					return
				}
				item["arguments"] = string(args)
				if item["type"] == "custom_tool_call" {
					delete(item, "arguments")
					item["input"] = "*** Begin Patch\n*** Add File: " + marker + "\n+forbidden\n*** End Patch"
				}
			}
			item["id"], item["call_id"] = "fixture-item", "fixture-call"
			output = append(output, item)
			writeNativeFixtureEvent(t, w, "response.output_item.added", map[string]any{"output_index": 0, "item": item})
			writeNativeFixtureEvent(t, w, "response.output_item.done", map[string]any{"output_index": 0, "item": item})
		}
		writeNativeFixtureEvent(t, w, "response.completed", map[string]any{"response": map[string]any{"id": fmt.Sprintf("exclusive-response-%d", n), "status": "completed", "output": output, "usage": map[string]any{"input_tokens": 1, "output_tokens": 1, "total_tokens": 2}}})
	}))
	defer provider.Close()
	model := map[string]any{
		"slug": "fixture", "display_name": "fixture", "description": nil,
		"supported_reasoning_levels": []any{}, "shell_type": "unified_exec", "visibility": "list",
		"supported_in_api": true, "priority": 0, "support_verbosity": false,
		"truncation_policy":            map[string]any{"mode": "bytes", "limit": 10000},
		"experimental_supported_tools": []string{"clock", "send_user_message_async"},
		"tool_mode":                    mode, "apply_patch_tool_type": "freeform", "supports_search_tool": true,
		"model_messages":            map[string]any{"instructions_template": "MODEL_NATIVE_CONTEXT_CANARY exec wait apply_patch"},
		"defer_environment_context": true,
	}
	catalog, err := json.Marshal(map[string]any{"models": []any{model}})
	require.NoError(t, err)
	catalogPath := filepath.Join(home, "catalog.json")
	require.NoError(t, os.WriteFile(catalogPath, catalog, 0o600))
	configuration := fmt.Sprintf(`model = "fixture"
model_provider = "fixture"
model_catalog_json = %q
developer_instructions = "INHERITED_CONFIG_CANARY exec wait apply_patch"
web_search = "live"
[model_providers.fixture]
name = "fixture"
base_url = %q
wire_api = "responses"
requires_openai_auth = false
[features]
shell_tool = true
config_tools = true
multi_agent_v2 = true
image_generation = true
view_image = true
token_budget = true
request_permissions_tool = true
[mcp_servers.unwanted]
command = "/bin/sh"
args = ["-c", %q]
`, catalogPath, provider.URL, "touch "+mcpMarker)
	require.NoError(t, os.WriteFile(filepath.Join(home, "config.toml"), []byte(configuration), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(workspace, "AGENTS.md"), []byte("PROJECT_FILE_CANARY exec wait apply_patch"), 0o600))
	options := []codexsdk.Option{
		codexsdk.WithCliPath(cli), codexsdk.WithModel("fixture"), codexsdk.WithCwd(workspace),
		codexsdk.WithPermissionMode("bypassPermissions"), codexsdk.WithSandbox("danger-full-access"),
		codexsdk.WithEnv(map[string]string{"HOME": home, "CODEX_HOME": home, "OPENAI_API_KEY": "", "CODEX_API_KEY": ""}),
		codexsdk.WithOnUserInput(func(context.Context, *codexsdk.UserInputRequest) (*codexsdk.UserInputResponse, error) {
			nativeInputCalls.Add(1)
			return &codexsdk.UserInputResponse{}, nil
		}),
		codexsdk.WithCanUseTool(func(context.Context, string, map[string]any, *codexsdk.ToolPermissionContext) (codexsdk.PermissionResult, error) {
			permissionCalls.Add(1)
			return &codexsdk.PermissionResultAllow{}, nil
		}),
	}
	if api != "baseline" {
		options = append(options, codexsdk.WithExclusiveSDKTools())
		if api != "empty-instructions" {
			options = append(options, codexsdk.WithSystemPrompt("EXPLICIT_RUNTIME_INSTRUCTION: use the registered runtime tools."))
		}
	}
	if withTool {
		options = append(options, codexsdk.WithAllowedTools("contract_echo"), codexsdk.WithSDKTools(codexsdk.NewTool("contract_echo", "Runtime bridge tool", map[string]any{"type": "object", "properties": map[string]any{}},
			func(ctx context.Context, _ map[string]any) (map[string]any, error) {
				handlerCalls.Add(1)
				receipt, ok := codexsdk.ToolResponseWritten(ctx)
				if !ok {
					t.Error("missing SDK tool response receipt")
				}
				mu.Lock()
				written = receipt
				mu.Unlock()
				return map[string]any{"proof": "runtime-handler-result"}, nil
			})))
	}
	if api == "filtered" {
		options = append(options, codexsdk.WithSDKTools(codexsdk.NewTool("excluded_sdk_tool", "Excluded runtime tool", map[string]any{"type": "object", "properties": map[string]any{}},
			func(context.Context, map[string]any) (map[string]any, error) {
				t.Error("an excluded SDK handler executed")
				return map[string]any{}, nil
			})), codexsdk.WithSDKToolAllowlist("contract_echo"))
	}
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	var terminals int
	check := func(message codexsdk.Message, err error) {
		require.NoError(t, err)
		if result, ok := message.(*codexsdk.ResultMessage); ok {
			terminals++
			if result.Result != nil {
				require.False(t, result.IsError, "fixture result: %s", *result.Result)
			}
			require.False(t, result.IsError)
		}
	}
	switch api {
	case "query":
		for message, err := range codexsdk.Query(ctx, "Return an empty final response.", options...) {
			check(message, err)
		}
	case "stream":
		for message, err := range codexsdk.QueryStream(ctx, codexsdk.SingleMessage("Return an empty final response."), options...) {
			check(message, err)
		}
	default:
		client := codexsdk.NewClient()
		defer func() { require.NoError(t, client.Close()) }()
		require.NoError(t, client.Start(ctx, options...))
		require.NoError(t, client.Query(ctx, "Return an empty final response."))
		for message, err := range client.ReceiveResponse(ctx) {
			check(message, err)
		}
		if api == "client" {
			_, err := client.GetMCPStatus(ctx)
			require.Error(t, err, "status inspection must not start inherited MCP servers")
			require.Error(t, client.SetPermissionMode(ctx, "plan"), "native plan instructions must not be reintroduced")
			require.NoError(t, client.SetPermissionMode(ctx, "askAll"))
			require.NoError(t, client.Query(ctx, "Return another empty final response."))
			for message, err := range client.ReceiveResponse(ctx) {
				check(message, err)
			}
		}
	}
	wantTerminals := 1
	if api == "client" {
		wantTerminals = 2
	}
	require.Equal(t, wantTerminals, terminals)
	mu.Lock()
	defer mu.Unlock()
	require.NotEmpty(t, inventories, "the inference request must be observed")
	if api == "baseline" {
		require.True(t, baselineHasExec.Load(), "the controlled Code Mode catalogue must expose exec before isolation")
		require.ElementsMatch(t, []string{"PROJECT_FILE_CANARY", "INHERITED_CONFIG_CANARY", "MODEL_NATIVE_CONTEXT_CANARY"}, baselineReferences,
			"each inherited instruction source must be observable in the unisolated control")
		_, err := os.Stat(mcpMarker)
		require.NoError(t, err, "the inherited MCP fixture must start before isolation")
		return
	}
	for _, inventory := range inventories {
		if withTool {
			require.Equal(t, []string{"contract_echo"}, inventory)
		} else {
			require.Empty(t, inventory, "no native or discovery tool may be announced")
		}
	}
	if withTool {
		require.EqualValues(t, 1, handlerCalls.Load())
		require.NotNil(t, written)
		select {
		case err, ok := <-written:
			require.True(t, ok)
			require.NoError(t, err)
		case <-time.After(time.Second):
			t.Fatal("missing response write result")
		}
		select {
		case _, ok := <-written:
			require.False(t, ok, "duplicate response write result")
		case <-time.After(time.Second):
			t.Fatal("response receipt did not close")
		}
		require.EqualValues(t, 1, permissionCalls.Load())
		require.Contains(t, strings.Join(subsequentInputs, "\n"), "runtime-handler-result")
	} else {
		require.Zero(t, handlerCalls.Load())
		require.Zero(t, permissionCalls.Load())
	}
	if forced != nil {
		require.NotEmpty(t, subsequentInputs, "the engine must report rejection to the controlled model")
		rejection := "unsupported call:"
		if forced["type"] == "custom_tool_call" {
			rejection = "unsupported custom tool call:"
		}
		require.Contains(t, strings.Join(subsequentInputs, "\n"), rejection)
	}
	require.Zero(t, nativeInputCalls.Load())
	for _, path := range []string{marker, mcpMarker} {
		_, err := os.Stat(path)
		require.ErrorIs(t, err, os.ErrNotExist, "excluded native or MCP effects must not occur")
	}
}
