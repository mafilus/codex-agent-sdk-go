package codexsdk

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/mafilus/codex-agent-sdk-go/internal/config"
	"github.com/stretchr/testify/require"
)

func TestExclusiveSDKToolsValidation(t *testing.T) {
	opts := applyAgentOptions([]Option{WithExclusiveSDKTools()})
	require.True(t, opts.ExclusiveSDKTools)
	require.NoError(t, validateAndConfigureOptions(opts))
	require.Equal(t, config.QueryBackendAppServer, config.SelectQueryBackend(opts))
	require.NoError(t, config.ValidateOptionsForBackend(opts, config.QueryBackendAppServer))
	require.ErrorIs(t, config.ValidateOptionsForBackend(opts, config.QueryBackendExec), ErrUnsupportedOption)
	for _, option := range []Option{
		WithTransport(&struct{ Transport }{}), WithResume("thread"), WithContinueConversation(true), WithForkSession(true),
		WithPermissionMode("plan"), WithMCPServers(map[string]MCPServerConfig{"direct": &MCPStdioServerConfig{Command: "must-not-start"}}),
		WithToolAllowlist(),
	} {
		require.ErrorIs(t, validateAndConfigureOptions(applyAgentOptions([]Option{WithExclusiveSDKTools(), option})), ErrUnsupportedOption)
	}
}

func TestExclusiveSDKToolsMissingAckDoesNotSendOrConsumePrompt(t *testing.T) {
	for _, api := range []string{"query", "stream", "client-prompt", "client-stream"} {
		t.Run(api, func(t *testing.T) {
			dir := t.TempDir()
			marker := filepath.Join(dir, "prompt-reached-backend")
			path := filepath.Join(dir, "codex")
			script := fmt.Sprintf(`#!/usr/bin/env python3
import json, sys, pathlib
if "--version" in sys.argv:
    print("codex-cli 0.179.0")
    sys.exit(0)
for line in sys.stdin:
    request = json.loads(line)
    if "id" not in request:
        continue
    result = {}
    if request.get("method") == "thread/start":
        result = {"thread": {"id": "unconfirmed-thread"}}
    if request.get("method") == "turn/start":
        pathlib.Path(%q).write_text("unexpected prompt")
    print(json.dumps({"jsonrpc": "2.0", "id": request["id"], "result": result}), flush=True)
`, marker)
			require.NoError(t, os.WriteFile(path, []byte(script), 0o700))
			options := []Option{WithExclusiveSDKTools(), WithCliPath(path)}
			producer := func(func(StreamingMessage) bool) { t.Fatal("unconfirmed isolation must not consume input") }
			switch api {
			case "query", "stream":
				messages := Query(t.Context(), "never send", options...)
				if api == "stream" {
					messages = QueryStream(t.Context(), producer, options...)
				}
				var errors int
				for msg, err := range messages {
					require.Nil(t, msg)
					require.ErrorContains(t, err, "not acknowledged")
					errors++
				}
				require.Equal(t, 1, errors)
			default:
				client := NewClient()
				var err error
				if api == "client-prompt" {
					err = client.StartWithPrompt(t.Context(), "never send", options...)
				} else {
					err = client.StartWithStream(t.Context(), producer, options...)
				}
				require.ErrorContains(t, err, "not acknowledged")
				require.NoError(t, client.Close())
			}
			_, err := os.Stat(marker)
			require.ErrorIs(t, err, os.ErrNotExist)
		})
	}
}
