package client

import (
	"bytes"
	"os"
	"path/filepath"
)

// NoInputArgs applies only to captured SBX subprocesses, never to wslpath,
// foreground login or interactive shells. Keep flags before the verb so they
// can't become part of the command passed through sbx exec.
func NoInputArgs(name string, args []string) []string {
	switch filepath.Base(name) {
	case "sbx", "sbx.exe":
		return append([]string{"--no-input"}, args...)
	}
	return args
}

// BackgroundInput is shared by the workspace and setup runners. A non-nil
// prompt owns a private terminal; feed it stderr and close it after Wait.
func BackgroundInput(name string, args []string) ([]string, *DrivePrompt, error) {
	if filepath.Base(name) == "sbx" && len(args) > 0 && args[0] == "create" && IsWSL() {
		if prompt, err := drivePromptForCreate(args); prompt != nil || err != nil {
			return args, prompt, err
		}
	}
	return NoInputArgs(name, args), nil, nil
}

// Match SBX 0.56's exact warning and adjacent, unterminated question. The
// question alone is generic and is not sufficient to authorize a response.
const driveWarning = " is on a Windows drive mounted into WSL, so file access from sbx is slow and some Linux file operations can fail. Use sbx.exe, the Windows build, for this directory, or move the directory into the WSL file system\nCreate the sandbox anyway? (y/N) "

// DrivePrompt connects only SBX stdin to a private PTY and observes captured stderr.
type DrivePrompt struct {
	Stdin  *os.File
	master *os.File
	mounts []string
	tail   []byte
}

func (p *DrivePrompt) Close() {
	p.master.Close()
	p.Stdin.Close()
}

func (p *DrivePrompt) Write(data []byte) (int, error) {
	// Preserve bounded diagnostics for the existing create error classifier.
	const limit = 64 << 10
	p.tail = append(p.tail, data...)
	if len(p.tail) > limit {
		p.tail = p.tail[len(p.tail)-limit:]
	}
	if len(p.mounts) != 0 && bytes.HasSuffix(p.tail, []byte(driveWarning)) {
		line := p.tail[:len(p.tail)-len(driveWarning)]
		line = line[bytes.LastIndexByte(line, '\n')+1:]
		for _, path := range p.mounts {
			if string(line) == "warning: "+path {
				p.mounts = nil // Answer at most once, even if SBX prompts again.
				p.tail = nil   // A later failure should not display the answered prompt.
				_, err := p.master.WriteString("y\n")
				return len(data), err
			}
		}
	}
	return len(data), nil
}
