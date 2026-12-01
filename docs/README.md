# Tool controls

| Guide | Scope and status |
| --- | --- |
| [Individual native tool controls](native-tool-controls.md) | Implemented stock-backend switches, exact names and families, usage, errors, limits and bounded qualification |
| [Global tool policy](global-tool-policy.md) | Unsupported universal policy, current startup guard and missing backend capability |
| [SDK and MCP options](../README.md#tool-and-mcp-options) | SDK dynamic-tool availability, configured MCP server/tool allowlists and composition |
| [Option history](../options.md) | Historical option removals and links to current tool-control documentation |

Native disable switches, SDK/MCP availability allowlists and legacy permission
callbacks have different scopes. Calling `WithDisabledNativeTools()` without
names requests no disables; empty SDK/MCP allowlists disable their respective
categories. The global policy remains unsupported.
