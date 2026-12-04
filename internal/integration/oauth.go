package integration

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os/exec"

	"radar/internal/command"
	"radar/internal/setup"
)

// OAuthConnection contains only non-secret identity and qualified sign-in intent.
// Unknown, network, permission and rate-limit failures are never SignInRequired.
// Providers attempt their native silent renewal before setting that flag.
type OAuthConnection struct {
	Source         string
	ID             string
	Label          string
	SignInRequired bool
}

// OAuthReconnector is foreground-only. Connection discovery is headless and must
// never call Run, open a browser, inspect credential stores or change settings.
// ReconnectOAuth targets the exact ID, revalidates configuration before login,
// and verifies the configured identity/site afterward. Future OAuth providers
// participate through this contract, without source names in the dashboard.
type OAuthReconnector interface {
	Integration
	OAuthConnection(context.Context, OAuthSystem) (OAuthConnection, error)
	ReconnectOAuth(context.Context, string, OAuthSystem) error
}

type OAuthSystem interface {
	Output(context.Context, setup.Command) (string, error)
	Run(context.Context, setup.Command) error
}

// OAuthCommands keeps bounded headless stdout (including structured errors)
// private. Interactive output is attached only after the TUI releases its TTY.
type OAuthCommands struct {
	Stdin          io.Reader
	Stdout, Stderr io.Writer
}

func (OAuthCommands) Output(ctx context.Context, c setup.Command) (string, error) {
	data, err := command.OutputResultInDir(ctx, c.Dir, c.Name, c.Args, c.Env)
	return string(data), err
}
func (s OAuthCommands) Run(ctx context.Context, c setup.Command) error {
	cmd := exec.CommandContext(ctx, c.Name, c.Args...)
	cmd.Dir, cmd.Env = c.Dir, c.Env
	cmd.Stdin, cmd.Stdout, cmd.Stderr = s.Stdin, s.Stdout, s.Stderr
	return cmd.Run()
}

func OAuthConnectionID(source string, selectors ...string) string {
	data, _ := json.Marshal(append([]string{source}, selectors...))
	digest := sha256.Sum256(data)
	return hex.EncodeToString(digest[:])
}

func (r Registry) OAuthSources() []string {
	var names []string
	for _, candidate := range r.integrations {
		if _, ok := candidate.(OAuthReconnector); ok {
			names = append(names, candidate.Descriptor().Name)
		}
	}
	return names
}

func (r Registry) OAuthConnections(ctx context.Context, system OAuthSystem) []OAuthConnection {
	var connections []OAuthConnection
	for _, candidate := range r.integrations {
		if ctx.Err() != nil {
			break
		}
		provider, ok := candidate.(OAuthReconnector)
		if !ok {
			continue
		}
		connection, err := provider.OAuthConnection(ctx, system)
		// No provider diagnostics, credentials or command text reach presentation.
		if err != nil || connection.ID == "" || connection.Label == "" {
			continue
		}
		connection.Source = candidate.Descriptor().Name
		connections = append(connections, connection)
	}
	return connections
}

// Automatic requests must still require sign-in after the final silent-renewal
// probe. An explicitly selected Reconnect may retry an ambiguous failure.
func (r Registry) ReconnectOAuth(ctx context.Context, connection OAuthConnection, automatic bool, system OAuthSystem) error {
	if ctx.Err() != nil {
		return fmt.Errorf("OAuth reconnection cancelled")
	}
	provider, ok := r.byName[connection.Source].(OAuthReconnector)
	if !ok {
		return fmt.Errorf("OAuth source is no longer available")
	}
	fresh, err := provider.OAuthConnection(ctx, system)
	if err != nil || fresh.ID == "" || fresh.ID != connection.ID {
		return fmt.Errorf("OAuth connection changed or could not be verified; refresh sources before reconnecting")
	}
	if automatic && !fresh.SignInRequired {
		return nil // A recovered or now ambiguous connection must not open login.
	}
	if err := provider.ReconnectOAuth(ctx, connection.ID, system); err != nil {
		return fmt.Errorf("OAuth sign-in or identity verification did not complete; use Reconnect to retry")
	}
	return nil
}
