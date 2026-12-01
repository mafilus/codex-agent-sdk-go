package config

import (
	"slices"

	"github.com/mafilus/codex-agent-sdk-go/internal/mcp"
)

// SDKToolAllowed checks the exact SDK tool identity, separately from legacy
// permission names (which are normalized and may combine several allow sets).
func SDKToolAllowed(opts *Options, name string) bool {
	return opts == nil || opts.SDKToolAllowlist == nil || slices.Contains(opts.SDKToolAllowlist, name)
}

// MCPServerAllowed intersects the server and per-server tool policies.
func MCPServerAllowed(opts *Options, name string) bool {
	if opts == nil {
		return true
	}
	if opts.MCPServerAllowlist != nil && !slices.Contains(opts.MCPServerAllowlist, name) {
		return false
	}
	return opts.MCPToolAllowlist == nil || len(opts.MCPToolAllowlist[name]) > 0
}

// MCPToolAllowed checks both parts of an MCP identity without concatenating
// names, avoiding ambiguities when either contains "__".
func MCPToolAllowed(opts *Options, server, tool string) bool {
	return MCPServerAllowed(opts, server) &&
		(opts == nil || opts.MCPToolAllowlist == nil || slices.Contains(opts.MCPToolAllowlist[server], tool))
}

// FilterSDKTools returns only SDK tools permitted by the availability policy.
func FilterSDKTools(opts *Options) []*DynamicTool {
	if opts == nil {
		return nil
	}
	var tools []*DynamicTool
	for _, tool := range opts.SDKTools {
		if tool != nil && SDKToolAllowed(opts, tool.Name) {
			tools = append(tools, tool)
		}
	}
	return tools
}

// FilterMCPServers returns only configured servers permitted by the policy.
func FilterMCPServers(opts *Options) map[string]mcp.ServerConfig {
	if opts == nil {
		return nil
	}
	servers := make(map[string]mcp.ServerConfig, len(opts.MCPServers))
	for name, server := range opts.MCPServers {
		if MCPServerAllowed(opts, name) {
			servers[name] = server
		}
	}
	return servers
}
