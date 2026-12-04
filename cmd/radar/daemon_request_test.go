package main

import (
	"encoding/json"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"radar/internal/protocol"
	"radar/internal/version"
)

// The daemon accepts a real CLI request, then loses/corrupts the reply. A
// reconnect must never turn that ambiguity into another mutation or GC pass.
func TestCLIRequestDoesNotReplayAfterUnknownOutcome(t *testing.T) {
	for _, scenario := range []struct {
		name, method string
		args         []string
	}{
		{"task", "task-title", []string{"task", "title", "7", "Updated title", "--json"}},
		{"gc", "gc", []string{"gc", "--json"}},
		{"agent", "agent", []string{"agent", "remove", "fixture-agent", "--json"}},
	} {
		for _, corrupt := range []bool{false, true} {
			name := "lost-reply"
			if corrupt {
				name = "malformed-reply"
			}
			t.Run(scenario.name+"/"+name, func(t *testing.T) {
				dir, err := os.MkdirTemp("", "radar-no-replay-")
				if err != nil {
					t.Fatal(err)
				}
				defer os.RemoveAll(dir)
				path := filepath.Join(dir, "s")
				listener, err := net.Listen("unix", path)
				if err != nil {
					t.Fatal(err)
				}
				var effects, probes atomic.Int32
				done := make(chan struct{})
				go func() {
					defer close(done)
					for {
						conn, err := listener.Accept()
						if err != nil {
							return
						}
						var request protocol.Request
						if json.NewDecoder(conn).Decode(&request) == nil {
							if request.Method == "version" {
								probes.Add(1)
								_ = json.NewEncoder(conn).Encode(protocol.Response{OK: true, Version: version.Current()})
							} else {
								if request.Method != scenario.method {
									t.Error("unexpected CLI method", request.Method)
								}
								effects.Add(1)
								if corrupt {
									_, _ = io.WriteString(conn, "{invalid-reply}\n")
								}
							}
						}
						_ = conn.Close()
					}
				}()
				defer func() { _ = listener.Close(); <-done }()
				stdout, stderr, code := outputCLI(t, scenario.args, "", "RADAR_SOCKET="+path)
				if effects.Load() != 1 || probes.Load() != 1 {
					t.Errorf("accepted request caused replay/startup probes: effects=%d probes=%d", effects.Load(), probes.Load())
				}
				if code != 1 || stdout != "" || !strings.Contains(stderr, "outcome may be partial or unknown") || !strings.Contains(stderr, "do not replay") {
					t.Fatalf("ambiguous outcome not reported: exit=%d stdout=%q stderr=%q", code, stdout, stderr)
				}
			})
		}
	}
}

func TestDaemonRequestStartupOnlyBeforeDispatch(t *testing.T) {
	for _, outcome := range []string{"success", "lost-reply", "startup-failure", "still-unavailable"} {
		t.Run(outcome, func(t *testing.T) {
			dir, err := os.MkdirTemp("", "radar-cold-")
			if err != nil {
				t.Fatal(err)
			}
			defer os.RemoveAll(dir)
			path := filepath.Join(dir, "s")
			starts := 0
			startupFailure := errors.New("fixture startup unavailable")
			request := protocol.Request{Method: "gc"}
			accepted := make(chan protocol.Request, 1)
			var listener net.Listener
			done := make(chan struct{})
			defer func() {
				if listener != nil {
					_ = listener.Close()
					<-done
				}
			}()
			response, err := requestWithDaemonStartup(path, request, func(got string) error {
				starts++
				if got != path {
					t.Fatal("startup changed socket target")
				}
				if outcome == "startup-failure" {
					return startupFailure
				}
				if outcome == "still-unavailable" {
					return nil
				}
				var listenErr error
				listener, listenErr = net.Listen("unix", path)
				if listenErr != nil {
					t.Fatal(listenErr)
				}
				go func() {
					defer close(done)
					conn, err := listener.Accept()
					if err != nil {
						return
					}
					defer conn.Close()
					var got protocol.Request
					if json.NewDecoder(conn).Decode(&got) != nil {
						return
					}
					accepted <- got
					if outcome == "success" {
						_ = json.NewEncoder(conn).Encode(protocol.Response{OK: true})
					}
				}()
				return nil
			})
			if starts != 1 {
				t.Fatalf("cold dial startup count = %d", starts)
			}
			switch outcome {
			case "success":
				if err != nil || !response.OK {
					t.Fatalf("cold request failed: %+v %v", response, err)
				}
			case "lost-reply":
				if err == nil || !strings.Contains(err.Error(), "do not replay") {
					t.Fatal("accepted cold request was not unknown", err)
				}
			case "startup-failure":
				if !errors.Is(err, startupFailure) {
					t.Fatal("startup failure was replaced", err)
				}
				return
			case "still-unavailable":
				if !daemonDialFailed(err) {
					t.Fatal("known non-dispatch became unknown or retried again", err)
				}
				return
			}
			if got := <-accepted; got != request {
				t.Fatalf("cold startup substituted request: %+v", got)
			}
		})
	}
}
