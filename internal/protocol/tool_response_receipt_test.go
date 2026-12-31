package protocol

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/mafilus/codex-agent-sdk-go/internal/config"
)

type receiptWrite struct {
	id      string
	data    []byte
	release chan error
}
type receiptTransport struct {
	*mockTransport
	writes chan receiptWrite
}

func (transport *receiptTransport) SendMessage(ctx context.Context, data []byte) error {
	var envelope struct {
		Response struct {
			RequestID string `json:"request_id"` //nolint:tagliatelle // Protocol field name.
		} `json:"response"`
	}
	if err := json.Unmarshal(data, &envelope); err != nil {
		return err
	}
	write := receiptWrite{id: envelope.Response.RequestID, data: append([]byte(nil), data...), release: make(chan error, 1)}
	transport.writes <- write
	select {
	case err := <-write.release:
		return err
	case <-ctx.Done():
		return ctx.Err()
	}
}

type receiptObservation struct {
	id      string
	written <-chan error
}

func receiptRequest(id string) map[string]any {
	return map[string]any{"type": "control_request", "request_id": id, "request": map[string]any{"subtype": "item_tool/call", "tool": "probe", "arguments": map[string]any{"id": id}}}
}
func receiveReceipt[T any](t *testing.T, channel <-chan T) T {
	t.Helper()
	select {
	case value := <-channel:
		return value
	case <-time.After(3 * time.Second):
		t.Fatal("receipt fixture timed out")
		var zero T
		return zero
	}
}
func assertReceiptPending(t *testing.T, receipt <-chan error) {
	t.Helper()
	select {
	case err, ok := <-receipt:
		t.Fatalf("receipt before write completion: err=%v open=%v", err, ok)
	default:
	}
}
func assertReceiptResult(t *testing.T, receipt <-chan error, want error) {
	t.Helper()
	select {
	case err, ok := <-receipt:
		if !ok {
			t.Fatal("closed receipt without result")
		}
		if want == nil && err != nil {
			t.Fatal(err)
		}
		if want != nil && !errors.Is(err, want) {
			t.Fatalf("receipt=%v want=%v", err, want)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("receipt did not complete")
	}
	if _, ok := <-receipt; ok {
		t.Fatal("more than one receipt result")
	}
}

func TestToolResponseReceiptWaitsForCompleteSend(t *testing.T) {
	for _, mode := range []string{"success", "send-failure", "request-cancel", "parent-cancel", "tool-result-marshal"} {
		t.Run(mode, func(t *testing.T) {
			transport := &receiptTransport{mockTransport: newMockTransport(), writes: make(chan receiptWrite, 1)}
			controller := NewController(slog.Default(), transport)
			parent, cancel := context.WithCancel(context.Background())
			defer cancel()
			observations := make(chan receiptObservation, 1)
			session := NewSession(slog.Default(), controller, &config.Options{AllowedTools: []string{"probe"}, SDKTools: []*config.DynamicTool{{Name: "probe", Handler: func(ctx context.Context, input map[string]any) (map[string]any, error) {
				receipt, ok := ctx.(interface{ ToolResponseWritten() <-chan error })
				if !ok {
					return nil, errors.New("handler context lacks public structural receipt")
				}
				id, ok := input["id"].(string)
				if !ok {
					return nil, errors.New("missing tool input id")
				}
				observations <- receiptObservation{id: id, written: receipt.ToolResponseWritten()}
				if mode == "tool-result-marshal" {
					return map[string]any{"invalid": func() {}}, nil
				}
				return map[string]any{"message": "complete response"}, nil
			}}}})
			session.RegisterDynamicTools()
			session.RegisterHandlers()
			t.Cleanup(controller.Stop)
			controller.handleControlRequest(parent, receiptRequest("request-1"))
			observation := receiveReceipt(t, observations)
			write := receiveReceipt(t, transport.writes)
			if write.id != observation.id {
				t.Fatal("write belongs to another request")
			}
			assertReceiptPending(t, observation.written)
			var want error
			switch mode {
			case "request-cancel":
				controller.inFlightMu.Lock()
				controller.inFlight[write.id].cancel()
				controller.inFlightMu.Unlock()
				want = context.Canceled
			case "parent-cancel":
				cancel()
				want = context.Canceled
			case "send-failure":
				want = errors.New("write failed")
				write.release <- want
			default:
				write.release <- nil
			}
			if mode == "tool-result-marshal" {
				err := receiveReceipt(t, observation.written)
				if err == nil || !strings.Contains(err.Error(), "marshal tool result") {
					t.Fatalf("marshal failure became nil receipt: %v", err)
				}
				if _, ok := <-observation.written; ok {
					t.Fatal("marshal receipt did not close")
				}
			} else {
				assertReceiptResult(t, observation.written, want)
			}
		})
	}
}

func TestToolResponseReceiptCorrelatesConcurrentRequests(t *testing.T) {
	transport := &receiptTransport{mockTransport: newMockTransport(), writes: make(chan receiptWrite, 2)}
	controller := NewController(slog.Default(), transport)
	observations := make(chan receiptObservation, 2)
	controller.RegisterHandler("item_tool/call", func(ctx context.Context, request *ControlRequest) (map[string]any, error) {
		receipt, ok := ctx.(interface{ ToolResponseWritten() <-chan error })
		if !ok {
			return nil, errors.New("missing handler response receipt")
		}
		observations <- receiptObservation{id: request.RequestID, written: receipt.ToolResponseWritten()}
		return map[string]any{"id": request.RequestID}, nil
	})
	t.Cleanup(controller.Stop)
	controller.handleControlRequest(context.Background(), receiptRequest("one"))
	controller.handleControlRequest(context.Background(), receiptRequest("two"))
	receipts := map[string]<-chan error{}
	writes := map[string]receiptWrite{}
	for range 2 {
		observation := receiveReceipt(t, observations)
		receipts[observation.id] = observation.written
		write := receiveReceipt(t, transport.writes)
		writes[write.id] = write
	}
	if receipts["one"] == receipts["two"] {
		t.Fatal("requests share a receipt")
	}
	writes["two"].release <- nil
	assertReceiptResult(t, receipts["two"], nil)
	assertReceiptPending(t, receipts["one"])
	failure := errors.New("one failed")
	writes["one"].release <- failure
	assertReceiptResult(t, receipts["one"], failure)
}

func TestToolResponseReceiptControlMarshalFailureCompletes(t *testing.T) {
	transport := &receiptTransport{mockTransport: newMockTransport(), writes: make(chan receiptWrite, 1)}
	controller := NewController(slog.Default(), transport)
	observations := make(chan (<-chan error), 1)
	controller.RegisterHandler("item_tool/call", func(ctx context.Context, _ *ControlRequest) (map[string]any, error) {
		receipt, ok := ctx.(interface{ ToolResponseWritten() <-chan error })
		if !ok {
			return nil, errors.New("missing handler response receipt")
		}
		observations <- receipt.ToolResponseWritten()
		return map[string]any{"unencodable": make(chan int)}, nil
	})
	t.Cleanup(controller.Stop)
	controller.handleControlRequest(context.Background(), receiptRequest("marshal"))
	receipt := receiveReceipt(t, observations)
	err := receiveReceipt(t, receipt)
	if err == nil || !strings.Contains(err.Error(), "marshal control response") {
		t.Fatalf("marshal result=%v", err)
	}
	if _, ok := <-receipt; ok {
		t.Fatal("receipt not closed")
	}
	select {
	case <-transport.writes:
		t.Fatal("marshaling failure attempted a send")
	default:
	}
}
