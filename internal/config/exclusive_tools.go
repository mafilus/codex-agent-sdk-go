package config

// ExclusiveSDKToolsConfig suppresses tool sources that are independent of
// execution environments. The empty environment list additionally removes
// native shell, filesystem, apply_patch and image tools.
func ExclusiveSDKToolsConfig() map[string]any {
	return map[string]any{
		"web_search": "disabled", "mcp_servers": map[string]any{},
		"tools.update_plan.enabled": false, "tools.experimental_request_user_input.enabled": false,
		"features.multi_agent": false, "features.multi_agent_v2": false,
		"features.apps": false, "features.plugins": false, "features.tool_search": false,
		"features.js_repl": false, "features.goals": false,
		"features.hooks": false, "features.memories": false,
		"features.deferred_executor": false, "features.token_budget": false,
		"features.current_time_reminder": false, "features.memory_tool": false,
		"features.image_generation": false, "features.computer_use": false,
		"features.tool_suggest": false, "features.request_permissions_tool": false,
		"skills.include_instructions": false,
		"orchestrator.skills.enabled": false, "orchestrator.mcp.enabled": false,
	}
}
