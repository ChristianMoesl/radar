package agentservice

import (
	"context"
	"encoding/json"
	"errors"
	"sync/atomic"
	"testing"
	"time"
)

// Move the absolute deadline at an actual marshal/peer/decode boundary while
// leaving Err/Done unnotified, modeling delayed timer delivery without sleeps
// or a production clock/transport hook. The initial caller deadline precedes
// the shared five-second cap and therefore remains the inherited deadline.
type rpcDeadlineContext struct {
	context.Context
	at atomic.Int64
}

func (c *rpcDeadlineContext) Deadline() (time.Time, bool) {
	return time.Unix(0, c.at.Load()), true
}
func (c *rpcDeadlineContext) expire() { c.at.Store(time.Now().Add(-time.Second).UnixNano()) }

type rpcDeadlineMarshal struct{ expire func() }

func (v rpcDeadlineMarshal) MarshalJSON() ([]byte, error) {
	v.expire()
	return []byte(`{}`), nil
}

type rpcDeadlineDecode struct {
	expire  func()
	entered bool
	failure error
}

func (v *rpcDeadlineDecode) UnmarshalJSON([]byte) error {
	v.entered = true
	if v.expire != nil {
		v.expire()
	}
	return v.failure
}

func TestAgentRPCAbsoluteDeadlineBoundariesNeverCertifySuccess(t *testing.T) {
	for _, boundary := range []string{"during_marshal", "before_reply", "before_void_reply", "during_decode", "during_decode_error", "live_result", "live_void", "live_decode_error"} {
		t.Run(boundary, func(t *testing.T) {
			reg := probeFixture(t)
			ctx := &rpcDeadlineContext{Context: context.Background()}
			ctx.at.Store(time.Now().Add(4 * time.Second).UnixNano())
			var params any
			result := json.RawMessage(`{"unchanged":true}`)
			var target any = &result
			decodeError := errors.New("fixture result decoding failed")
			decoder := &rpcDeadlineDecode{}
			switch boundary {
			case "during_marshal":
				params = rpcDeadlineMarshal{ctx.expire}
			case "before_void_reply", "live_void":
				target = nil
			case "during_decode", "during_decode_error":
				decoder.expire = ctx.expire
				target = decoder
			case "live_decode_error":
				target = decoder
			}
			if boundary == "during_decode_error" || boundary == "live_decode_error" {
				decoder.failure = decodeError
			}
			calls := rawDiagnosticAgentPeer(t, reg, func(string) string {
				if boundary == "before_reply" || boundary == "before_void_reply" {
					ctx.expire()
				}
				return `{"jsonrpc":"2.0","id":1,"result":{"accepted":true}}`
			})
			path, _ := socketPath(reg.ID)
			err := call(ctx, path, "shutdown", params, target)
			expired := boundary != "live_result" && boundary != "live_void" && boundary != "live_decode_error"
			if expired {
				if !errors.Is(err, context.DeadlineExceeded) {
					t.Errorf("expired native RPC admitted a late write/result or lost absolute expiry: %v", err)
				}
				if deadline, _ := ctx.Deadline(); time.Now().Before(deadline) || ctx.Err() != nil {
					t.Fatal("fixture did not isolate absolute expiry before timer notification")
				}
			} else if boundary == "live_decode_error" {
				if !errors.Is(err, decodeError) {
					t.Fatal("live result lost its native decoding error", err)
				}
			} else if err != nil {
				t.Fatal("live native RPC refused", err)
			}
			wantCalls := 1
			if boundary == "during_marshal" {
				wantCalls = 0
			}
			if len(calls()) != wantCalls {
				t.Error("expired RPC dispatched after its pre-write boundary or retried", calls())
			}
			if target == decoder && !decoder.entered {
				t.Fatal("fixture did not enter the native target decoder")
			}
			if expired && target == &result && string(result) != `{"unchanged":true}` {
				t.Error("expired RPC decoded its target")
			}
			if boundary == "live_result" && string(result) != `{"accepted":true}` {
				t.Fatal("live RPC did not decode its target")
			}
		})
	}
}
