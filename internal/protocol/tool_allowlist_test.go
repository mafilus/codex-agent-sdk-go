package protocol

import (
	"context"
	"log/slog"
	"testing"

	"github.com/mafilus/codex-agent-sdk-go/internal/config"
	"github.com/mafilus/codex-agent-sdk-go/internal/mcp"
	"github.com/mafilus/codex-agent-sdk-go/internal/permission"
	mcpproto "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/require"
)

func TestSDKToolAllowlistFiltersExposureAndDispatch(t *testing.T) {
	for _, names := range [][]string{nil, {}, {"keep"}, {"KEEP"}} {
		t.Run(fmtNames(names), func(t *testing.T) {
			calls, approvals := 0, 0
			opts := &config.Options{
				SDKToolAllowlist: names,
				AllowedTools:     []string{"keep", "drop"},
				CanUseTool: func(context.Context, string, map[string]any, *permission.Context) (permission.Result, error) {
					approvals++
					return &permission.ResultAllow{}, nil
				},
			}
			for _, name := range []string{"keep", "drop"} {
				opts.SDKTools = append(opts.SDKTools, &config.DynamicTool{Name: name,
					Handler: func(context.Context, map[string]any) (map[string]any, error) {
						calls++
						return map[string]any{}, nil
					},
				})
			}
			session := NewSession(slog.Default(), nil, opts)
			session.RegisterDynamicTools()
			tools, _ := session.buildInitializePayload()["dynamicTools"].([]map[string]any)
			expected := 0
			for _, name := range []string{"keep", "drop"} {
				allowed := names == nil || (len(names) == 1 && names[0] == name)
				if allowed {
					expected++
				}
				result, err := session.HandleDynamicToolCall(t.Context(), &ControlRequest{Request: map[string]any{"tool": name}})
				require.NoError(t, err)
				require.Equal(t, allowed, result["success"])
			}
			require.Len(t, tools, expected)
			require.Equal(t, expected, calls)
			require.Equal(t, expected, approvals, "exclusions must precede permission callbacks")
		})
	}
}

func fmtNames(names []string) string {
	if names == nil {
		return "unset"
	}
	if len(names) == 0 {
		return "disable-all"
	}
	return names[0]
}

func TestMCPAllowlistsFilterExposureAndDispatch(t *testing.T) {
	for _, mode := range []string{"unset", "server-only", "tools-only", "intersection", "no-servers", "no-tools"} {
		t.Run(mode, func(t *testing.T) {
			calls := map[string]int{}
			opts := &config.Options{MCPServers: map[string]mcp.ServerConfig{}}
			for _, serverName := range []string{"keep", "drop"} {
				server := mcp.NewSDKServer("different-instance-name", "1.0")
				for _, toolName := range []string{"read", "write"} {
					server.AddTool(&mcpproto.Tool{Name: toolName}, func(context.Context, *mcpproto.CallToolRequest) (*mcpproto.CallToolResult, error) {
						calls[serverName+"/"+toolName]++
						return mcp.TextResult("ok"), nil
					})
				}
				opts.MCPServers[serverName] = &mcp.SdkServerConfig{Instance: server}
			}
			switch mode {
			case "server-only":
				opts.MCPServerAllowlist = []string{"keep"}
			case "tools-only":
				opts.MCPToolAllowlist = map[string][]string{"keep": {"read"}}
			case "intersection":
				opts.MCPServerAllowlist = []string{"drop"}
				opts.MCPToolAllowlist = map[string][]string{"keep": {"read"}}
			case "no-servers":
				opts.MCPServerAllowlist = []string{}
			case "no-tools":
				opts.MCPToolAllowlist = map[string][]string{}
			}
			session := NewSession(slog.Default(), nil, opts)
			session.RegisterMCPServers()
			payload := session.buildInitializePayload()
			tools, _ := payload["dynamicTools"].([]map[string]any)
			expected := 0
			for _, server := range []string{"keep", "drop"} {
				for _, tool := range []string{"read", "write"} {
					allowed := mode == "unset" || (mode == "server-only" && server == "keep") ||
						(mode == "tools-only" && server == "keep" && tool == "read")
					if allowed {
						expected++
					}
					for _, name := range []string{"mcp__" + server + "__" + tool, "sdk_mcp__" + server + "__" + tool} {
						result, err := session.HandleDynamicToolCall(t.Context(), &ControlRequest{Request: map[string]any{"tool": name}})
						require.NoError(t, err)
						require.Equal(t, allowed, result["success"], name)
					}
					count := 0
					if allowed {
						count = 2
					}
					require.Equal(t, count, calls[server+"/"+tool])
				}
			}
			require.Len(t, tools, expected)
		})
	}
}
