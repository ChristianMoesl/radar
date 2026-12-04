package datadog

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"radar/internal/config"
	"radar/internal/integration"
	"radar/internal/setup"
)

func configuredOAuth() (connection, integration.OAuthConnection, error) {
	user, err := config.Load()
	if err != nil {
		return connection{}, integration.OAuthConnection{}, err
	}
	if user.Datadog.Enabled != nil && !*user.Datadog.Enabled || strings.TrimSpace(user.Datadog.MonitorQuery) == "" {
		return connection{}, integration.OAuthConnection{}, nil
	}
	cfg, missing, err := loadConnection()
	if err != nil || len(missing) != 0 {
		return cfg, integration.OAuthConnection{}, err
	}
	return cfg, integration.OAuthConnection{ID: integration.OAuthConnectionID("datadog", cfg.Site, cfg.Org), Label: "Datadog · " + cfg.Org + " · " + cfg.Site}, nil
}

func (Source) OAuthConnection(ctx context.Context, system integration.OAuthSystem) (integration.OAuthConnection, error) {
	cfg, connection, err := configuredOAuth()
	if err != nil || connection.ID == "" {
		return connection, err
	}
	version, err := system.Output(ctx, setup.Command{Name: "pup", Args: []string{"--version"}, Env: pupEnv(cfg.Site, cfg.Org)})
	if err != nil || !setup.VersionAtLeast(version, "2.0.0") {
		return integration.OAuthConnection{}, fmt.Errorf("Pup version unavailable")
	}
	// Loading Pup's named session attempts native silent renewal before status.
	data, err := system.Output(ctx, setup.Command{Name: "pup", Args: pupArgs(cfg, "auth", "status"), Env: pupEnv(cfg.Site, cfg.Org)})
	required, eligible := pupReconnectState(cfg, data, err)
	if !eligible {
		return integration.OAuthConnection{}, nil
	}
	connection.SignInRequired = required
	return connection, nil
}

// Keep classification shared with the released-CLI fixture. No raw diagnostics
// or credential contents are needed to distinguish these finite outcomes.
func pupReconnectState(cfg connection, data string, err error) (required, eligible bool) {
	var status struct {
		Authenticated bool   `json:"authenticated"`
		AuthMethod    string `json:"auth_method"`
		TokenType     string `json:"token_type"`
		HasRefresh    *bool  `json:"has_refresh"`
		Site          string `json:"site"`
		Org           string `json:"org"`
		Status        string `json:"status"`
	}
	if err != nil || json.Unmarshal([]byte(data), &status) != nil {
		return false, true
	}
	if status.Authenticated && (status.Site != cfg.Site || status.Org != cfg.Org) {
		return false, false
	}
	if status.AuthMethod != "" || (status.TokenType != "" && !strings.EqualFold(status.TokenType, "Bearer")) {
		return false, false
	} // Static authentication is out of scope.
	// A confirmed OAuth session without a refresh grant requires sign-in for
	// this collector. Expired status alone cannot distinguish invalid_grant,
	// network/storage failure or missing client registration: never auto-login.
	required = status.Authenticated && strings.EqualFold(status.TokenType, "Bearer") && status.Site == cfg.Site && status.Org == cfg.Org && status.HasRefresh != nil && !*status.HasRefresh && (status.Status == "valid" || status.Status == "expired")
	return required, true
}

func (Source) ReconnectOAuth(ctx context.Context, expected string, system integration.OAuthSystem) error {
	cfg, connection, err := configuredOAuth()
	if err != nil || connection.ID == "" || connection.ID != expected {
		return fmt.Errorf("Datadog OAuth connection changed")
	}
	probe, probeErr := (Source{}).OAuthConnection(ctx, system)
	if probeErr != nil || probe.ID != expected {
		return fmt.Errorf("Datadog configured OAuth session is unavailable")
	}
	_, beforeLogin, checkErr := configuredOAuth()
	if checkErr != nil || beforeLogin.ID != expected {
		return fmt.Errorf("Datadog configuration changed before sign-in")
	}
	// Select only this named OAuth session/site. Do not run onboarding, change
	// monitor policy, activate another session or inspect Pup's credential files.
	if err := system.Run(ctx, setup.Command{Name: "pup", Args: []string{"auth", "login", "--site", cfg.Site, "--org", cfg.Org, "--scopes", "monitors_read"}, Env: pupEnv(cfg.Site, cfg.Org)}); err != nil {
		return fmt.Errorf("Pup foreground sign-in did not complete")
	}
	current, fresh, err := configuredOAuth()
	if err != nil || fresh.ID != expected {
		return fmt.Errorf("Datadog configuration changed during sign-in")
	}
	return verifyPup(ctx, current, system.Output)
}

var _ integration.OAuthReconnector = Source{}
