package codexsdk

import (
	"context"
	"testing"
)

type publicReceiptContext struct {
	context.Context //nolint:containedctx // Decorate the handler context for one invocation.
	written         <-chan error
}

func (ctx publicReceiptContext) ToolResponseWritten() <-chan error { return ctx.written }
func TestToolResponseReceiptPublicDiscovery(t *testing.T) {
	if receipt, ok := ToolResponseWritten(context.Background()); ok || receipt != nil {
		t.Fatal("ordinary context advertised receipt")
	}
	channel := make(chan error, 1)
	receipt, ok := ToolResponseWritten(publicReceiptContext{Context: context.Background(), written: channel})
	if !ok || receipt != channel {
		t.Fatal("public receipt discovery failed")
	}
	capability, ok := NewClient().(interface{ SupportsToolResponseReceipt() bool })
	if !ok || !capability.SupportsToolResponseReceipt() {
		t.Fatal("SDK client did not advertise optional receipt capability")
	}
}
