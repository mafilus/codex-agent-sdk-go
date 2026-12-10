package codexsdk

import "context"

// ToolResponseReceipt is optionally implemented by the context delivered to an
// SDK dynamic tool handler. ToolResponseWritten receives one write result and
// then closes. Nil confirms that the complete response reached the transport's
// SendMessage boundary. It does not confirm backend consumption or tool success.
// The handler must return before awaiting the result; use a separate goroutine
// and retain the channel, not the handler context, for work after the write.
type ToolResponseReceipt interface {
	ToolResponseWritten() <-chan error
}

// ToolResponseWritten discovers a dynamic tool response write receipt. It
// returns (nil,false) for contexts without the capability. Context decorators
// that expose only context.Context methods may hide this optional interface.
func ToolResponseWritten(ctx context.Context) (<-chan error, bool) {
	receipt, ok := ctx.(ToolResponseReceipt)
	if !ok {
		return nil, false
	}
	return receipt.ToolResponseWritten(), true
}

// SupportsToolResponseReceipt reports that this SDK client delivers response
// write receipts to SDK dynamic tool handlers. Client remains unchanged so
// existing implementations and fakes continue to compile. With custom
// transports, nil confirms their SendMessage result, not a native pipe write.
func (c *clientWrapper) SupportsToolResponseReceipt() bool { return true }
