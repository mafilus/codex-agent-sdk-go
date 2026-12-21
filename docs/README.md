# Tool controls

| Guide | Scope and status |
| --- | --- |
| [Exclusive SDK tools](exclusive-sdk-tools.md) | Engine-isolated SDK catalogue on exactly CLI 0.179.0, without native tools, inherited instructions, MCP or Code Mode wrappers |
| [Codex 0.179.0 candidate](compatibility-codex-0.179.0.md) | Exact CLI pin, event compatibility, reproducible local/live gates and qualification limits |
| [Individual native tool controls](native-tool-controls.md) | Implemented stock-backend switches, exact names and families, usage, errors, limits and bounded qualification |
| [Global tool policy](global-tool-policy.md) | Unsupported universal policy, current startup guard and missing backend capability |
| [SDK and MCP options](../README.md#tool-and-mcp-options) | SDK dynamic-tool availability, configured MCP server/tool allowlists and composition |
| [Option history](../options.md) | Historical option removals and links to current tool-control documentation |

Native disable switches, SDK/MCP availability allowlists and legacy permission
callbacks have different scopes. Calling `WithDisabledNativeTools()` without
names requests no disables; empty SDK/MCP allowlists disable their respective
categories. The global policy remains unsupported.
