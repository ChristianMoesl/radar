package main

import (
	"errors"
	"fmt"
	"net"

	"radar/internal/client"
	"radar/internal/protocol"
)

// A failed dial proves no request was sent, so ordinary cold-start recovery is
// safe. A write/read/decode error does not: the daemon may already have changed
// state. Never restart/reissue a possibly accepted mutation, GC or agent action.
func requestWithDaemonStartup(path string, request protocol.Request, start func(string) error) (protocol.Response, error) {
	response, err := client.CallRequest(path, request)
	if daemonDialFailed(err) {
		if startErr := start(path); startErr != nil {
			return protocol.Response{}, startErr
		}
		response, err = client.CallRequest(path, request)
	}
	if err != nil && !daemonDialFailed(err) {
		return protocol.Response{}, fmt.Errorf("daemon request outcome may be partial or unknown; do not replay automatically: %w", err)
	}
	return response, err
}

func daemonDialFailed(err error) bool {
	var operation *net.OpError
	return errors.As(err, &operation) && operation.Op == "dial"
}
