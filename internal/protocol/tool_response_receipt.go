package protocol

import (
	"context"
	"errors"
)

// toolResponseContext is a per-invocation context decorator, not a retained
// operation context. The handler may retain its receipt channel after returning.
type toolResponseContext struct {
	context.Context //nolint:containedctx // Decorate the handler context for one invocation.
	written         chan error
	failure         error
}

func newToolResponseContext(ctx context.Context) *toolResponseContext {
	return &toolResponseContext{Context: ctx, written: make(chan error, 1)}
}

// ToolResponseWritten exposes the eventual response write outcome structurally.
// A handler must return before awaiting it, since writing follows handler return.
func (ctx *toolResponseContext) ToolResponseWritten() <-chan error { return ctx.written }

func (ctx *toolResponseContext) complete(writeErr error) {
	ctx.written <- errors.Join(ctx.failure, ctx.Err(), writeErr)
	close(ctx.written)
}

func recordToolResponseFailure(ctx context.Context, err error) {
	if receipt, ok := ctx.(*toolResponseContext); ok {
		receipt.failure = errors.Join(receipt.failure, err)
	}
}
