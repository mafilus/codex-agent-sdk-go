package config

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	sdkerrors "github.com/mafilus/codex-agent-sdk-go/internal/errors"
)

// NativeToolOverrides maps only switches that prevent native handler
// registration (or hosted-tool selection), not permission emulation or hooks.
// Unknown names must fail rather than be silently ignored by Codex config.
func NativeToolOverrides(opts *Options) (map[string]any, error) {
	result := make(map[string]any)
	if opts == nil {
		return result, nil
	}
	for _, name := range opts.DisabledNativeTools {
		switch name {
		case "shell", "shell_command", "exec_command", "write_stdin", "local_shell", "container.exec":
			result["features.shell_tool"] = false
		case "view_image":
			result["features.view_image"] = false
		case "web_search", "web.run":
			result["web_search"] = "disabled"
		case "update_plan":
			result["tools.update_plan.enabled"] = false
		case "request_user_input", "request_user_input_async", "send_user_message_async":
			result["tools.experimental_request_user_input.enabled"] = false
		case "request_permissions":
			result["features.request_permissions_tool"] = false
		case "multi_agent", "spawn_agent", "send_input", "resume_agent", "wait_agent", "close_agent",
			"send_message", "followup_task", "interrupt_agent", "list_agents":
			// agents.enabled=false overrides model-selected V1/V2, provided the
			// explicit V2 feature is also off (see multi_agent_version_override).
			result["agents.enabled"] = false
			result["features.multi_agent_v2"] = false
		case "image_generation", "imagegen", "image_gen.imagegen":
			result["features.image_generation"] = false
		case "sleep", "clock.sleep":
			result["features.sleep_tool"] = false
		case "request_plugin_install", "list_available_plugins_to_install":
			result["features.tool_suggest"] = false
		case "new_context", "new_context_window", "get_context_remaining":
			result["features.token_budget"] = false
		case "wait_for_environment":
			result["features.deferred_executor"] = false
		case "goals", "get_goal", "create_goal", "update_goal":
			result["features.goals"] = false
		default:
			return nil, fmt.Errorf("%w: native tool %q has no supported disable switch in this SDK; it will not be silently left enabled", sdkerrors.ErrUnsupportedOption, name)
		}
	}
	return result, nil
}

// ValidateNativeToolOptions rejects transports and config structures that
// cannot preserve the native disables. Direct leaf overrides are overwritten;
// parent-table and legacy profile overrides are rejected to avoid
// order-dependent TOML merges and unsupported profile precedence.
func ValidateNativeToolOptions(opts *Options) error {
	if opts == nil || len(opts.DisabledNativeTools) == 0 {
		return nil
	}
	if opts.Transport != nil {
		return fmt.Errorf("%w: native tool disables require the built-in app-server transport", sdkerrors.ErrUnsupportedOption)
	}
	overrides, err := NativeToolOverrides(opts)
	if err != nil {
		return err
	}
	for _, key := range slices.Sorted(maps.Keys(opts.Config)) {
		if key == "profile" || key == "profiles" || strings.HasPrefix(key, "profiles.") {
			return fmt.Errorf("%w: native tool disables cannot be combined with legacy profile config override %q", sdkerrors.ErrUnsupportedOption, key)
		}
		for controlled := range overrides {
			if strings.HasPrefix(controlled, key+".") {
				return fmt.Errorf("%w: config override %q overlaps native tool controls; use leaf configuration keys", sdkerrors.ErrUnsupportedOption, key)
			}
		}
	}
	return nil
}
