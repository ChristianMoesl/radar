package setup

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"runtime"
	"time"

	"radar/internal/command"
)

type RealSystem struct{}

func (RealSystem) LookPath(name string) bool { _, err := exec.LookPath(name); return err == nil }
func (RealSystem) Platform() string          { return runtime.GOOS }
func (RealSystem) Output(ctx context.Context, c Command) (string, error) {
	if _, bounded := ctx.Deadline(); !bounded {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, 15*time.Second)
		defer cancel()
	}
	var out, diagnostic commandOutput
	cmd := command.CommandContext(ctx, c.Name, c.Args...)
	cmd.Dir = c.Dir
	cmd.Env = c.Env
	cmd.Stdout = &out
	cmd.Stderr = &diagnostic
	if c.Stdin != nil {
		cmd.Stdin = c.Stdin
	}
	if c.ObserveStderr != nil {
		cmd.Stderr = io.MultiWriter(&diagnostic, c.ObserveStderr)
	}
	err := cmd.Run()
	if out.truncated || diagnostic.truncated {
		return "", errors.New("command output exceeded the setup diagnostic limit")
	}
	if err != nil {
		return diagnostic.String(), err
	}
	if c.CaptureStderr {
		return out.String() + diagnostic.String(), nil
	}
	return out.String(), nil
}
func (RealSystem) Run(ctx context.Context, c Command) error {
	cmd := exec.CommandContext(ctx, c.Name, c.Args...)
	cmd.Dir = c.Dir
	cmd.Env = c.Env
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	return cmd.Run()
}

type commandOutput struct {
	buffer    bytes.Buffer
	truncated bool
}

func (b *commandOutput) String() string { return b.buffer.String() }
func (b *commandOutput) Len() int       { return b.buffer.Len() }

func (b *commandOutput) Write(data []byte) (int, error) {
	n := len(data)
	remaining := (1 << 20) - b.buffer.Len()
	if len(data) > remaining {
		b.truncated = true
		data = data[:remaining]
	}
	_, _ = b.buffer.Write(data)
	return n, nil
}
