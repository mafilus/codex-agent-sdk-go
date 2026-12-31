// Package codexsdk provides a Go SDK for interacting with the Codex CLI agent.
//
// This SDK enables Go applications to programmatically communicate with the
// Codex CLI tool. It supports both one-shot queries and interactive multi-turn
// conversations.
//
// WithToolAllowlist requests a global availability policy over ALL tools. No
// current CLI backend exposes the required engine policy, so setting this option
// returns ErrUnsupportedOption before any transport/process starts, including
// when requesting an empty list. This does not provide a universal tool-free
// inference mode.
//
// WithDisabledNativeTools disables named native tools/families through real
// backend configuration switches. It requires CLI 0.171.0+ and rejects names
// without a supported switch, including apply_patch. This is separate from the
// unsupported global policy. See docs/native-tool-controls.md for exact scope.
//
// WithSDKToolAllowlist, WithMCPServerAllowlist and WithMCPToolAllowlist restrict
// availability of SDK dynamic tools and configured MCP servers/tools. Empty
// lists disable everything in their scope; omitting the options preserves the
// CLI defaults. Policies require a new session; restored sessions are rejected.
// Native Codex tools are outside these policies. MCP policies
// require the built-in app-server transport and inspect inherited configuration
// before thread creation. See README.md for transport and status-query limits.
//
// For channel-backed streaming input that may remain idle, use
// MessagesFromChannelContext with the query context, and cancel it on early
// exit. Custom input iterators must release their own blocking operations.
//
// Stateful clients own the effective app-server --listen stdio:// process. The optional
// ProcessLifecycleProvider capability exposes OS termination separately from
// stdout reader completion and model results, without extending Client or
// breaking custom transports. Wait observes an immutable process result;
// Stop uses a caller context to bound joining shared shutdown. Canceling an
// observer does not cancel other waiters. Natural exit drains queued output;
// explicit Stop/Close may discard pending events. Close remains unbounded by
// caller context. See ProcessLifecycleProvider for optional capability discovery.
//
// SDK dynamic-tool handler contexts optionally implement ToolResponseReceipt.
// ToolResponseWritten discovers a channel containing exactly one response write
// result followed by close. Handlers must return before awaiting the result;
// callback return, context cancellation and EOF are not successful-write proof.
// The concrete client advertises SupportsToolResponseReceipt without extending
// Client. See README.md for transport boundaries and custom transport limits.
//
// # Basic Usage
//
// For simple, one-shot queries, use the Query function:
//
//	ctx := context.Background()
//	for msg, err := range codexsdk.Query(ctx, "What is 2+2?",
//	    codexsdk.WithPermissionMode("acceptEdits"),
//	) {
//	    if err != nil {
//	        log.Fatal(err)
//	    }
//
//	    switch m := msg.(type) {
//	    case *codexsdk.AssistantMessage:
//	        for _, block := range m.Content {
//	            if text, ok := block.(*codexsdk.TextBlock); ok {
//	                fmt.Println(text.Text)
//	            }
//	        }
//	    case *codexsdk.ResultMessage:
//	        if m.Usage != nil {
//	            fmt.Printf("Tokens: %d in / %d out\n", m.Usage.InputTokens, m.Usage.OutputTokens)
//	        }
//	    }
//	}
//
// # Interactive Sessions
//
// For multi-turn conversations, use NewClient or the WithClient helper:
//
//	// Using WithClient for automatic lifecycle management
//	err := codexsdk.WithClient(ctx, func(c codexsdk.Client) error {
//	    if err := c.Query(ctx, "Hello Codex"); err != nil {
//	        return err
//	    }
//	    for msg, err := range c.ReceiveResponse(ctx) {
//	        if err != nil {
//	            return err
//	        }
//	        // process message...
//	    }
//	    return nil
//	},
//	    codexsdk.WithLogger(slog.Default()),
//	    codexsdk.WithPermissionMode("acceptEdits"),
//	)
//
//	// Or using NewClient directly for more control
//	client := codexsdk.NewClient()
//	defer func() {
//	    if err := client.Close(); err != nil {
//	        log.Printf("failed to close client: %v", err)
//	    }
//	}()
//
//	err := client.Start(ctx,
//	    codexsdk.WithLogger(slog.Default()),
//	    codexsdk.WithPermissionMode("acceptEdits"),
//	)
//
// # Streaming Deltas
//
// By default, only completed AssistantMessage and ResultMessage are emitted.
// To receive token-by-token streaming deltas as StreamEvent messages, enable
// WithIncludePartialMessages:
//
//	for msg, err := range codexsdk.Query(ctx, "Hello",
//	    codexsdk.WithIncludePartialMessages(true),
//	) {
//	    if err != nil {
//	        log.Fatal(err)
//	    }
//	    if se, ok := msg.(*codexsdk.StreamEvent); ok {
//	        // se.Event contains content_block_delta / text_delta data
//	    }
//	}
//
// # Logging
//
// For detailed operation tracking, use WithLogger:
//
//	logger := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelDebug}))
//	messages, err := codexsdk.Query(ctx, "Hello Codex",
//	    codexsdk.WithLogger(logger),
//	)
//
// # Error Handling
//
// The SDK provides typed errors for different failure scenarios:
//
//	messages, err := codexsdk.Query(ctx, prompt, codexsdk.WithPermissionMode("acceptEdits"))
//	if err != nil {
//	    if cliErr, ok := errors.AsType[*codexsdk.CLINotFoundError](err); ok {
//	        log.Fatalf("Codex CLI not installed, searched: %v", cliErr.SearchedPaths)
//	    }
//	    if procErr, ok := errors.AsType[*codexsdk.ProcessError](err); ok {
//	        log.Fatalf("CLI process failed with exit code %d: %s", procErr.ExitCode, procErr.Stderr)
//	    }
//	    log.Fatal(err)
//	}
//
// # SDK Tools
//
// Register custom tools that the agent can call back into your Go code using
// NewTool and WithSDKTools. Tools are sent as dynamicTools and dispatched via
// the item/tool/call RPC:
//
//	add := codexsdk.NewTool("add", "Add two numbers",
//	    map[string]any{
//	        "type": "object",
//	        "properties": map[string]any{
//	            "a": map[string]any{"type": "number"},
//	            "b": map[string]any{"type": "number"},
//	        },
//	        "required": []string{"a", "b"},
//	    },
//	    func(_ context.Context, input map[string]any) (map[string]any, error) {
//	        a, _ := input["a"].(float64)
//	        b, _ := input["b"].(float64)
//	        return map[string]any{"result": a + b}, nil
//	    },
//	)
//
//	for msg, err := range codexsdk.Query(ctx, "Add 5 and 3",
//	    codexsdk.WithSDKTools(add),
//	    codexsdk.WithPermissionMode("bypassPermissions"),
//	) {
//	    // ...
//	}
//
// # Plan Mode and User Input Callbacks
//
// When using plan mode, the agent can ask the user questions via
// request_user_input. Register a callback with WithOnUserInput to handle
// these requests programmatically:
//
//	callback := func(
//	    _ context.Context,
//	    req *codexsdk.UserInputRequest,
//	) (*codexsdk.UserInputResponse, error) {
//	    answers := make(map[string]*codexsdk.UserInputAnswer, len(req.Questions))
//	    for _, q := range req.Questions {
//	        if len(q.Options) > 0 {
//	            // Auto-select first option.
//	            answers[q.ID] = &codexsdk.UserInputAnswer{
//	                Answers: []string{q.Options[0].Label},
//	            }
//	        } else {
//	            answers[q.ID] = &codexsdk.UserInputAnswer{
//	                Answers: []string{"my answer"},
//	            }
//	        }
//	    }
//	    return &codexsdk.UserInputResponse{Answers: answers}, nil
//	}
//
//	client := codexsdk.NewClient()
//	err := client.Start(ctx,
//	    codexsdk.WithPermissionMode("plan"),
//	    codexsdk.WithOnUserInput(callback),
//	    codexsdk.WithCanUseTool(myPermissionCallback),
//	)
//
// WithOnUserInput requires the app-server backend and is typically paired with
// WithPermissionMode("plan") and WithCanUseTool for full control over agent
// interactions.
//
// # Session Metadata
//
// Read metadata about a local Codex session using StatSession:
//
//	stat, err := codexsdk.StatSession(ctx, "550e8400-e29b-41d4-a716-446655440000",
//	    codexsdk.WithCodexHome("/custom/.codex"),
//	)
//	if err != nil {
//	    log.Fatal(err)
//	}
//	fmt.Printf("Session: %s (tokens: %d)\n", stat.Title, stat.TokensUsed)
//
// StatSession reads from the Codex CLI's local SQLite database and does not
// require a running CLI instance.
//
// # Requirements
//
// This SDK requires the Codex CLI to be installed and available in your system PATH.
// You can specify a custom CLI path using the WithCliPath option.
package codexsdk
