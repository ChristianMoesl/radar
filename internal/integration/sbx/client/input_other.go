//go:build !linux

package client

func drivePromptForCreate([]string) (*DrivePrompt, error) { return nil, nil }
