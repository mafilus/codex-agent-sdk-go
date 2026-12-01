//go:build codex_cli

package integration

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	codexsdk "github.com/mafilus/codex-agent-sdk-go"
	"github.com/stretchr/testify/require"
)

// TestToolAllowlistsCLI uses a real CLI and a loopback Responses fixture, without
// credentials or a real model. It is separate from the opt-in live model suite.
func TestToolAllowlistsCLI(t *testing.T) {
	cli := os.Getenv("CODEX_SDK_CLI_ALLOWLIST_PATH")
	if cli == "" {
		t.Skip("set CODEX_SDK_CLI_ALLOWLIST_PATH to a real Codex CLI executable")
	}
	cli, err := filepath.Abs(cli)
	require.NoError(t, err)
	executable, err := os.Executable()
	require.NoError(t, err)
	for _, mode := range []string{"select", "disable-all"} {
		t.Run(mode, func(t *testing.T) {
			home := t.TempDir()
			workspace := t.TempDir()
			var mu sync.Mutex
			var seenTools []string
			backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				defer r.Body.Close()
				var request struct {
					Tools []allowlistFixtureTool `json:"tools"`
				}
				if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
					http.Error(w, "invalid request", http.StatusBadRequest)
					return
				}
				mu.Lock()
				seenTools = append(seenTools, allowlistFixtureToolNames(request.Tools, "")...)
				mu.Unlock()
				w.Header().Set("Content-Type", "text/event-stream")
				_, writeErr := io.WriteString(w, "event: response.completed\ndata: {\"type\":\"response.completed\",\"response\":{\"id\":\"fixture-response\",\"status\":\"completed\",\"output\":[],\"usage\":{\"input_tokens\":1,\"output_tokens\":0,\"total_tokens\":1}}}\n\n")
				if writeErr != nil {
					t.Errorf("write local response fixture: %v", writeErr)
				}
			}))
			defer backend.Close()
			config := fmt.Sprintf("model = %q\nmodel_provider = %q\n[model_providers.fixture]\nname = %q\nbase_url = %q\nwire_api = %q\nrequires_openai_auth = false\n", "sdk-policy-fixture", "fixture", "fixture", backend.URL, "responses")
			for _, server := range []string{"allowed", "denied"} {
				config += fmt.Sprintf("[mcp_servers.%q]\ncommand = %q\nargs = [%q]\nrequired = true\n[mcp_servers.%q.env]\nCODEX_SDK_MCP_ALLOWLIST_HELPER = %q\nCODEX_SDK_MCP_ALLOWLIST_MARKER = %q\n", server, executable, "-test.run=^TestMCPAllowlistCLIHelper$", server, "1", filepath.Join(home, server+".started"))
			}
			require.NoError(t, os.WriteFile(filepath.Join(home, "config.toml"), []byte(config), 0o600))
			ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
			defer cancel()
			client := codexsdk.NewClient()
			defer func() { require.NoError(t, client.Close()) }()
			tools := []codexsdk.Tool{
				codexsdk.NewTool("sdk_keep", "keep", map[string]any{"type": "object", "properties": map[string]any{}}, nil),
				codexsdk.NewTool("sdk_drop", "drop", map[string]any{"type": "object", "properties": map[string]any{}}, nil),
			}
			options := []codexsdk.Option{
				codexsdk.WithCliPath(cli), codexsdk.WithCwd(workspace),
				codexsdk.WithEnv(map[string]string{"HOME": home, "CODEX_HOME": home, "OPENAI_API_KEY": "", "CODEX_API_KEY": ""}),
				codexsdk.WithSDKTools(tools...), codexsdk.WithSandbox("read-only"),
			}
			if mode == "select" {
				options = append(options, codexsdk.WithSDKToolAllowlist("sdk_keep"),
					codexsdk.WithMCPServerAllowlist("allowed"),
					codexsdk.WithMCPToolAllowlist(map[string][]string{"allowed": {"read"}}))
			} else {
				options = append(options, codexsdk.WithSDKToolAllowlist(), codexsdk.WithMCPServerAllowlist())
			}
			require.NoError(t, client.Start(ctx, options...))
			require.NoError(t, client.Query(ctx, "Return an empty response."))
			terminal := false
			for message, err := range client.ReceiveResponse(ctx) {
				require.NoError(t, err)
				if result, ok := message.(*codexsdk.ResultMessage); ok {
					require.False(t, result.IsError)
					terminal = true
				}
			}
			require.True(t, terminal)
			mu.Lock()
			observed := append([]string(nil), seenTools...)
			mu.Unlock()
			require.NotEmpty(t, observed, "the local backend must receive a request with tools")
			require.NotContains(t, observed, "sdk_drop")
			var mcpTools []string
			for _, name := range observed {
				if strings.HasPrefix(name, "mcp__") {
					mcpTools = append(mcpTools, name)
				}
			}
			if mode == "select" {
				require.Contains(t, observed, "sdk_keep")
				require.Len(t, mcpTools, 1, "exactly one external MCP tool may reach the backend; observed tool names: %q", observed)
				require.True(t, strings.HasSuffix(mcpTools[0], "__read"), "unexpected MCP name: %q", mcpTools[0])
				_, err := os.Stat(filepath.Join(home, "allowed.started"))
				require.NoError(t, err)
			} else {
				require.NotContains(t, observed, "sdk_keep")
				require.Empty(t, mcpTools)
				_, err := os.Stat(filepath.Join(home, "allowed.started"))
				require.ErrorIs(t, err, os.ErrNotExist)
			}
			_, err := os.Stat(filepath.Join(home, "denied.started"))
			require.ErrorIs(t, err, os.ErrNotExist, "an excluded inherited server must never start")
		})
	}
}

type allowlistFixtureTool struct {
	Type  string                 `json:"type"`
	Name  string                 `json:"name"`
	Tools []allowlistFixtureTool `json:"tools"`
}

// Newer Codex versions group tools into namespaces. Inspect leaf tools on either
// wire format so a namespace alone cannot satisfy the exposure assertion.
func allowlistFixtureToolNames(tools []allowlistFixtureTool, prefix string) []string {
	var names []string
	for _, tool := range tools {
		name := prefix + tool.Name
		if tool.Name == "" {
			name = prefix + tool.Type
		}
		if len(tool.Tools) > 0 {
			names = append(names, allowlistFixtureToolNames(tool.Tools, name+"__")...)
		} else {
			names = append(names, name)
		}
	}
	return names
}

func TestMCPAllowlistCLIHelper(t *testing.T) {
	if os.Getenv("CODEX_SDK_MCP_ALLOWLIST_HELPER") != "1" {
		t.Skip("MCP subprocess fixture")
	}
	if err := os.WriteFile(os.Getenv("CODEX_SDK_MCP_ALLOWLIST_MARKER"), []byte("started"), 0o600); err != nil {
		os.Exit(1)
	}
	scanner := bufio.NewScanner(os.Stdin)
	encoder := json.NewEncoder(os.Stdout)
	for scanner.Scan() {
		var request struct {
			ID     json.RawMessage `json:"id"`
			Method string          `json:"method"`
		}
		if json.Unmarshal(scanner.Bytes(), &request) != nil || len(request.ID) == 0 {
			continue
		}
		var result any = map[string]any{}
		switch request.Method {
		case "initialize":
			result = map[string]any{"protocolVersion": "2024-11-05", "capabilities": map[string]any{"tools": map[string]any{}}, "serverInfo": map[string]any{"name": "fixture", "version": "1.0"}}
		case "tools/list":
			tools := make([]map[string]any, 0, 2)
			for _, name := range []string{"read", "write"} {
				tools = append(tools, map[string]any{"name": name, "inputSchema": map[string]any{"type": "object", "properties": map[string]any{}}})
			}
			result = map[string]any{"tools": tools}
		}
		if encoder.Encode(map[string]any{"jsonrpc": "2.0", "id": request.ID, "result": result}) != nil {
			os.Exit(1)
		}
	}
	os.Exit(0)
}
