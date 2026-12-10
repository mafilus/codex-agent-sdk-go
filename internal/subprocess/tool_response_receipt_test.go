package subprocess

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"testing"
	"time"
)

type receiptResponseRPC struct {
	*mockAppServerRPC
	entered chan int64
	release chan error
}

func (rpc *receiptResponseRPC) SendResponseContext(ctx context.Context, id int64, _ json.RawMessage, _ *RPCError) error {
	rpc.entered <- id
	select {
	case err := <-rpc.release:
		return err
	case <-ctx.Done():
		return ctx.Err()
	}
}

func TestToolResponseReceiptAdapterPreservesNativeWriteBoundary(t *testing.T) {
	for _, mode := range []string{"success", "failure", "cancel"} {
		t.Run(mode, func(t *testing.T) {
			inner := &receiptResponseRPC{mockAppServerRPC: newMockAppServerRPC(), entered: make(chan int64, 1), release: make(chan error, 1)}
			adapter := &AppServerAdapter{inner: inner, pendingRPCRequests: make(map[string]int64)}
			adapter.pendingRPCRequests["tool-call"] = 17
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			done := make(chan error, 1)
			go func() {
				done <- adapter.SendMessage(ctx, []byte(`{"type":"control_response","response":{"subtype":"success","request_id":"tool-call","response":{"success":true,"contentItems":[{"type":"inputText","text":"complete"}]}}}`))
			}()
			select {
			case id := <-inner.entered:
				if id != 17 {
					t.Fatal("native request correlation lost")
				}
			case <-time.After(time.Second):
				t.Fatal("native write not entered")
			}
			select {
			case err := <-done:
				t.Fatal("SendMessage returned before complete native write", err)
			default:
			}
			var want error
			switch mode {
			case "cancel":
				cancel()
				want = context.Canceled
			case "failure":
				want = errors.New("native writer failed")
				inner.release <- want
			default:
				inner.release <- nil
			}
			select {
			case err := <-done:
				if !errors.Is(err, want) {
					t.Fatalf("write result=%v want=%v", err, want)
				}
			case <-time.After(time.Second):
				t.Fatal("native write did not settle")
			}
		})
	}
}
func TestToolResponseReceiptAdapterRejectsMissingNativeCorrelation(t *testing.T) {
	adapter := &AppServerAdapter{inner: newMockAppServerRPC(), pendingRPCRequests: make(map[string]int64)}
	err := adapter.SendMessage(context.Background(), []byte(`{"type":"control_response","response":{"subtype":"success","request_id":"unknown","response":{"success":true}}}`))
	if err == nil {
		t.Fatal("missing native request became successful receipt")
	}
}

type shortResponseWriter struct{}

func (shortResponseWriter) Write(value []byte) (int, error) { return len(value) / 2, nil }
func (shortResponseWriter) Close() error                    { return nil }
func TestToolResponseReceiptNativeRejectsIncompleteFrame(t *testing.T) {
	transport := &AppServerTransport{stdin: shortResponseWriter{}, writeGate: make(chan struct{}, 1), stop: make(chan struct{})}
	if err := transport.SendResponseContext(context.Background(), 17, json.RawMessage(`{"success":true}`), nil); !errors.Is(err, io.ErrShortWrite) {
		t.Fatalf("short native response write=%v", err)
	}
}
