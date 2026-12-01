package subprocess

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/mafilus/codex-agent-sdk-go/internal/config"
	"github.com/mafilus/codex-agent-sdk-go/internal/mcp"
)

// applyMCPAllowlists reads effective configuration before thread creation, when
// external MCP servers have not been started. An empty table override would
// merge with inherited servers rather than remove them, so disable each excluded
// server explicitly. Failure to inspect configuration must prevent thread start.
func (a *AppServerAdapter) applyMCPAllowlists(ctx context.Context, params map[string]any) error {
	opts := a.options
	if opts == nil || (opts.MCPServerAllowlist == nil && opts.MCPToolAllowlist == nil) {
		return nil
	}
	cfg, _ := params["config"].(map[string]any)
	for key := range cfg {
		if key == "mcp_servers" || strings.HasPrefix(key, "mcp_servers.") ||
			key == "profile" || key == "profiles" || strings.HasPrefix(key, "profiles.") {
			return fmt.Errorf("MCP allowlists cannot be combined with config override %q; configure servers with WithMCPServers", key)
		}
	}
	cwd, _ := params["cwd"].(string)
	if cwd == "" {
		var err error
		cwd, err = os.Getwd()
		if err != nil {
			return fmt.Errorf("resolve MCP policy working directory: %w", err)
		}
	}
	cwd, err := filepath.Abs(cwd)
	if err != nil {
		return fmt.Errorf("resolve MCP policy working directory: %w", err)
	}
	// Resume/fork otherwise may reload the original thread's cwd and discover
	// project servers not present in the configuration inspected here.
	params["cwd"] = cwd
	resp, err := a.inner.SendRequest(ctx, "config/read", map[string]any{"includeLayers": false, "cwd": cwd})
	if err != nil {
		return fmt.Errorf("read effective MCP configuration: %w", err)
	}
	if resp == nil {
		return fmt.Errorf("read effective MCP configuration: missing response")
	}
	var result struct {
		Config map[string]json.RawMessage `json:"config"`
	}
	if err := json.Unmarshal(resp.Result, &result); err != nil {
		return fmt.Errorf("decode effective MCP configuration: %w", err)
	}
	if result.Config == nil {
		return fmt.Errorf("read effective MCP configuration: missing config object")
	}
	servers := map[string]json.RawMessage{}
	if raw, exists := result.Config["mcp_servers"]; exists {
		if err := json.Unmarshal(raw, &servers); err != nil || servers == nil {
			return fmt.Errorf("read effective MCP configuration: mcp_servers must be an object")
		}
	}
	overrides := make(map[string]any, len(servers))
	for name := range servers {
		_, sdk := opts.MCPServers[name].(*mcp.SdkServerConfig)
		if sdk || !config.MCPServerAllowed(opts, name) {
			overrides[name] = map[string]any{"enabled": false}
			continue
		}
		if opts.MCPToolAllowlist != nil {
			// Codex applies enabled_tools first, then its existing disabled_tools.
			// Preserve an inherited allowlist by intersecting, never widening it.
			var existing struct {
				EnabledTools *[]string `json:"enabled_tools"` //nolint:tagliatelle // Codex configuration uses snake_case keys.
			}
			if err := json.Unmarshal(servers[name], &existing); err != nil {
				return fmt.Errorf("decode MCP tool policy for %q: %w", name, err)
			}
			tools := make([]string, 0, len(opts.MCPToolAllowlist[name]))
			for _, tool := range opts.MCPToolAllowlist[name] {
				if existing.EnabledTools == nil || slices.Contains(*existing.EnabledTools, tool) {
					tools = append(tools, tool)
				}
			}
			if len(tools) == 0 {
				overrides[name] = map[string]any{"enabled": false}
			} else {
				overrides[name] = map[string]any{"enabled_tools": tools}
			}
		}
	}
	cfg = cloneAnyMap(cfg)
	if cfg == nil {
		cfg = make(map[string]any)
	}
	// This nested table preserves literal server names, including dots. Dotted
	// override keys are unsuitable because Codex splits them into path segments.
	cfg["mcp_servers"] = overrides
	params["config"] = cfg
	return nil
}
