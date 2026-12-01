package cli

import (
	"testing"

	"github.com/mafilus/codex-agent-sdk-go/internal/config"
	"github.com/mafilus/codex-agent-sdk-go/internal/mcp"
	"github.com/stretchr/testify/require"
)

func TestMCPAllowlistsFilterProcessArguments(t *testing.T) {
	for _, toolsOnly := range []bool{false, true} {
		opts := &config.Options{MCPServers: map[string]mcp.ServerConfig{
			"keep": &mcp.StdioServerConfig{Command: "keep-command"},
			"drop": &mcp.StdioServerConfig{Command: "forbidden-command"},
		}}
		if toolsOnly {
			opts.MCPToolAllowlist = map[string][]string{"keep": {"read"}}
		} else {
			opts.MCPServerAllowlist = []string{"keep"}
		}
		for _, args := range [][]string{BuildAppServerArgs(opts), BuildExecArgs("unused", opts)} {
			require.Contains(t, args, "mcp_servers.keep.command=keep-command")
			require.NotContains(t, args, "mcp_servers.drop.command=forbidden-command")
		}
		require.Len(t, opts.MCPServers, 2, "caller configuration must not be mutated")
	}
}
