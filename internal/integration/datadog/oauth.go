package datadog

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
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
	sessions, err := pupOAuthSessions(ctx, cfg, system)
	if err != nil {
		// Unqualified metadata is never an automatic-login diagnosis. An
		// explicit retry must revalidate it before starting the provider.
		connection.SignInRequired = false
		return connection, nil
	}
	connection.ID = pupOAuthConnectionID(cfg, sessions)
	return connection, nil
}

type pupSessionSelector struct {
	Site string
	Org  string
}

var pupOrgUUID = regexp.MustCompile(`(?i)^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

// Only public CLI metadata participates in the snapshot. Expiry, renewal,
// scopes and credential contents are not identity. Pup may relabel a login
// into a different session/site while leaving the old selected token usable;
// auth status alone cannot prove that the requested login completed.
func pupOAuthSessions(ctx context.Context, cfg connection, system integration.OAuthSystem) (map[pupSessionSelector]string, error) {
	data, err := system.Output(ctx, setup.Command{Name: "pup", Args: pupArgs(cfg, "auth", "list"), Env: pupEnv(cfg.Site, cfg.Org)})
	var rows *[]struct {
		Site    string `json:"site"`
		Org     string `json:"org"`
		OrgUUID string `json:"org_uuid"`
	}
	if err != nil || json.Unmarshal([]byte(data), &rows) != nil || rows == nil {
		return nil, fmt.Errorf("Pup session metadata unavailable")
	}
	sessions := make(map[pupSessionSelector]string, len(*rows))
	selected := 0
	for _, row := range *rows {
		key := pupSessionSelector{row.Site, row.Org}
		if row.Site == "" || row.OrgUUID != "" && !pupOrgUUID.MatchString(row.OrgUUID) {
			return nil, fmt.Errorf("Pup session metadata is incomplete")
		}
		if _, duplicate := sessions[key]; duplicate {
			return nil, fmt.Errorf("Pup session metadata is ambiguous")
		}
		sessions[key] = strings.ToLower(row.OrgUUID)
		if row.Org == cfg.Org {
			selected++
			if row.Site != cfg.Site {
				return nil, fmt.Errorf("Pup selected session site changed")
			}
			if row.OrgUUID == "" {
				return nil, fmt.Errorf("Pup selected organization identity unavailable")
			}
		}
	}
	if selected != 1 {
		return nil, fmt.Errorf("Pup selected session metadata unavailable")
	}
	return sessions, nil
}

func pupOAuthConnectionID(cfg connection, sessions map[pupSessionSelector]string) string {
	return integration.OAuthConnectionID("datadog", cfg.Site, cfg.Org, sessions[pupSessionSelector{cfg.Site, cfg.Org}])
}

func samePupOAuthSessions(before, after map[pupSessionSelector]string) bool {
	if len(before) != len(after) {
		return false
	}
	for key, uuid := range before {
		fresh, exists := after[key]
		if !exists || fresh != uuid {
			return false
		}
	}
	return true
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
	if err != nil || connection.ID == "" {
		return fmt.Errorf("Datadog OAuth connection changed")
	}
	sessions, err := pupOAuthSessions(ctx, cfg, system)
	if err != nil || pupOAuthConnectionID(cfg, sessions) != expected {
		return fmt.Errorf("Datadog configured OAuth identity changed or is unavailable")
	}
	probe, probeErr := (Source{}).OAuthConnection(ctx, system)
	if probeErr != nil || probe.ID != expected {
		return fmt.Errorf("Datadog configured OAuth session is unavailable")
	}
	_, beforeLogin, checkErr := configuredOAuth()
	if checkErr != nil || beforeLogin.ID != connection.ID {
		return fmt.Errorf("Datadog configuration changed before sign-in")
	}
	freshSessions, err := pupOAuthSessions(ctx, cfg, system)
	if err != nil || !samePupOAuthSessions(sessions, freshSessions) || pupOAuthConnectionID(cfg, freshSessions) != expected {
		return fmt.Errorf("Datadog OAuth sessions changed before sign-in")
	}
	// Select only this named OAuth session/site. Do not run onboarding, change
	// monitor policy, activate another session or inspect Pup's credential files.
	args := []string{"auth", "login", "--site", cfg.Site, "--org", cfg.Org, "--scopes", "monitors_read"}
	if uuid := sessions[pupSessionSelector{cfg.Site, cfg.Org}]; uuid != "" {
		args = append(args, "--org-uuid", uuid)
	}
	if err := system.Run(ctx, setup.Command{Name: "pup", Args: args, Env: pupEnv(cfg.Site, cfg.Org)}); err != nil {
		return fmt.Errorf("Pup foreground sign-in did not complete")
	}
	current, fresh, err := configuredOAuth()
	if err != nil || fresh.ID != connection.ID {
		return fmt.Errorf("Datadog configuration changed during sign-in")
	}
	after, err := pupOAuthSessions(ctx, current, system)
	if err != nil || !samePupOAuthSessions(sessions, after) {
		return fmt.Errorf("Pup sign-in changed session identity or another connection; the selected login was not verified")
	}
	if err := verifyPup(ctx, current, system.Output); err != nil {
		return err
	}
	return verifyPupOrganization(ctx, current, sessions[pupSessionSelector{cfg.Site, cfg.Org}], system.Output)
}

// Callback org UUIDs are only routing hints. Verify the selected session's
// actual authenticated organization independently, without requesting additional
// scopes or reading credentials. The current-user API needs valid authentication
// but no additional permissions; do not retain its user attributes or other orgs.
func verifyPupOrganization(ctx context.Context, cfg connection, expected string, output func(context.Context, setup.Command) (string, error)) error {
	if !pupOrgUUID.MatchString(expected) {
		return fmt.Errorf("Datadog expected organization identity unavailable")
	}
	data, err := pupOutput(ctx, cfg, pupArgs(cfg, "api", "/api/v2/current_user"), output)
	var response struct {
		Data struct {
			Type          string `json:"type"`
			Relationships struct {
				Org struct {
					Data struct {
						ID   string `json:"id"`
						Type string `json:"type"`
					} `json:"data"`
				} `json:"org"`
			} `json:"relationships"`
		} `json:"data"`
		Errors []json.RawMessage `json:"errors"`
	}
	if err != nil || json.Unmarshal(data, &response) != nil || len(response.Errors) != 0 || response.Data.Type != "users" || response.Data.Relationships.Org.Data.Type != "orgs" || !strings.EqualFold(response.Data.Relationships.Org.Data.ID, expected) {
		return fmt.Errorf("Datadog authenticated organization could not be verified; the selected login was not verified")
	}
	return nil
}

var _ integration.OAuthReconnector = Source{}
