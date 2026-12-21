package config

import (
	"context"
	"fmt"
	"strings"

	sdkerrors "github.com/mafilus/codex-agent-sdk-go/internal/errors"
	"github.com/mafilus/codex-agent-sdk-go/internal/permission"
)

func normalizeToolName(name string) string {
	return strings.ToLower(strings.TrimSpace(name))
}

func toolSet(names []string) map[string]struct{} {
	set := make(map[string]struct{}, len(names))
	for _, name := range names {
		normalized := normalizeToolName(name)
		if normalized == "" {
			continue
		}

		set[normalized] = struct{}{}
	}

	return set
}

// ConfigureToolPermissionPolicy prepares callback/tool-related options for both
// Query and Client flows. It preserves existing callback behavior and adds
// emulation for AllowedTools/DisallowedTools/ToolsList in app-server mode.
func ConfigureToolPermissionPolicy(opts *Options) error {
	if opts == nil {
		return nil
	}
	if opts.ToolAllowlist != nil {
		// Native and hosted tools execute within the engine without mandatory
		// SDK callbacks. A permission callback or a partial feature-flag list
		// cannot establish a global policy. Never start a transport and hope the
		// engine honors an unknown field: app-server silently ignores them.
		return fmt.Errorf("%w: ToolAllowlist requires an engine-enforced global tool policy; the current Codex app-server protocol does not expose it; no transport or model request was started", sdkerrors.ErrUnsupportedOption)
	}
	if err := ValidateNativeToolOptions(opts); err != nil {
		return err
	}
	if opts.ExclusiveSDKTools {
		if opts.Transport != nil || len(opts.MCPServers) > 0 {
			return fmt.Errorf("%w: exclusive SDK tools require the built-in app-server transport and cannot be combined with WithMCPServers", sdkerrors.ErrUnsupportedOption)
		}
		if opts.Resume != "" || opts.ContinueConversation || opts.ForkSession {
			return fmt.Errorf("%w: exclusive SDK tools require a fresh isolated session", sdkerrors.ErrUnsupportedOption)
		}
		if opts.PermissionMode == "plan" {
			return fmt.Errorf("%w: native plan mode is incompatible with exclusive SDK tools", sdkerrors.ErrUnsupportedOption)
		}
	}
	if (opts.SDKToolAllowlist != nil || opts.MCPServerAllowlist != nil || opts.MCPToolAllowlist != nil) &&
		(opts.Resume != "" || opts.ContinueConversation || opts.ForkSession) {
		// Codex can restore dynamic tool definitions from persisted history, and
		// resume/fork do not accept replacement definitions on the minimum CLI.
		return fmt.Errorf("%w: availability allowlists require a new session; resumed or forked sessions may restore excluded tool definitions", sdkerrors.ErrUnsupportedOption)
	}
	// A custom transport cannot enforce policy over external or inherited MCP
	// servers. Reject this combination before it can start any process.
	if opts.Transport != nil && (opts.MCPServerAllowlist != nil || opts.MCPToolAllowlist != nil) {
		return fmt.Errorf("%w: MCP allowlists require the built-in app-server transport", sdkerrors.ErrUnsupportedOption)
	}

	if opts.CanUseTool != nil && opts.PermissionPromptToolName != "" {
		return fmt.Errorf(
			"can_use_tool callback cannot be used with permission_prompt_tool_name",
		)
	}

	allowedSet := toolSet(opts.AllowedTools)
	disallowedSet := toolSet(opts.DisallowedTools)

	if list, ok := opts.Tools.(ToolsList); ok {
		for _, toolName := range list {
			normalized := normalizeToolName(toolName)
			if normalized == "" {
				continue
			}

			allowedSet[normalized] = struct{}{}
		}
	}

	shouldWrap := len(allowedSet) > 0 || len(disallowedSet) > 0
	upstream := opts.CanUseTool

	if shouldWrap {
		opts.CanUseTool = func(
			ctx context.Context,
			toolName string,
			input map[string]any,
			permCtx *permission.Context,
		) (permission.Result, error) {
			normalized := normalizeToolName(toolName)
			if normalized != "" {
				if _, denied := disallowedSet[normalized]; denied {
					return &permission.ResultDeny{
						Behavior: "deny",
						Message:  fmt.Sprintf("tool %q is disallowed by SDK options", toolName),
					}, nil
				}

				if len(allowedSet) > 0 {
					if _, allowed := allowedSet[normalized]; !allowed {
						return &permission.ResultDeny{
							Behavior: "deny",
							Message:  fmt.Sprintf("tool %q is not in allowed tools", toolName),
						}, nil
					}
				}
			}

			if upstream != nil {
				return upstream(ctx, toolName, input, permCtx)
			}

			return &permission.ResultAllow{Behavior: "allow"}, nil
		}
	}

	if opts.CanUseTool != nil {
		opts.PermissionPromptToolName = "stdio"
	}

	return nil
}
