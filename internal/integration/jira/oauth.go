package jira

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"

	"radar/internal/config"
	"radar/internal/integration"
	"radar/internal/setup"
)

func configuredOAuth() (Config, integration.OAuthConnection, error) {
	user, err := config.Load()
	if err != nil {
		return Config{}, integration.OAuthConnection{}, err
	}
	if user.Jira.Enabled != nil && !*user.Jira.Enabled {
		return Config{}, integration.OAuthConnection{}, nil
	}
	cfg, missing, err := loadConnection()
	if err != nil || len(missing) != 0 || cfg.Profile == "" || cfg.AccountID == "" {
		return cfg, integration.OAuthConnection{}, err
	}
	return cfg, integration.OAuthConnection{ID: integration.OAuthConnectionID("jira", cfg.Profile, cfg.BaseURL, cfg.CloudID, cfg.AccountID), Label: "Jira · " + cfg.Profile + " · " + cfg.BaseURL}, nil
}

// A complete empty profile listing is positive absence, not a connectivity or
// renewal diagnosis. Existing OAuth profiles get the native doctor/renewal first;
// its ambiguous failures must not cause automatic browser launches.
func oauthProfile(ctx context.Context, cfg Config, system integration.OAuthSystem) (*twgProfile, error) {
	data, err := system.Output(ctx, setup.Command{Name: "twg", Args: twgArgs(cfg, "auth", "profile", "list"), Env: twgEnv()})
	var result struct {
		APIVersion string `json:"apiVersion"`
		Data       struct {
			Profiles *[]twgProfile `json:"profiles"`
		} `json:"data"`
		Error json.RawMessage `json:"error"`
	}
	if err != nil || json.Unmarshal([]byte(data), &result) != nil || result.APIVersion != "v2" || result.Data.Profiles == nil || (len(result.Error) != 0 && string(result.Error) != "null") {
		return nil, fmt.Errorf("TWG profile metadata unavailable")
	}
	var selected *twgProfile
	for _, profile := range *result.Data.Profiles {
		if profile.Name != cfg.Profile {
			continue
		}
		if selected != nil {
			return nil, fmt.Errorf("TWG profile selection is ambiguous")
		}
		copy := profile
		selected = &copy
	}
	if selected == nil {
		return nil, nil
	}
	site, err := url.Parse(cfg.BaseURL)
	if err != nil || selected.AuthMethod != "oauth" || selected.Environment != "prod" || selected.CloudID != cfg.CloudID || selected.UserID != cfg.AccountID || !strings.EqualFold(selected.Domain, site.Hostname()) {
		return nil, fmt.Errorf("TWG selected profile is not the configured OAuth identity")
	}
	return selected, nil
}

func (Source) OAuthConnection(ctx context.Context, system integration.OAuthSystem) (integration.OAuthConnection, error) {
	cfg, connection, err := configuredOAuth()
	if err != nil || connection.ID == "" {
		return connection, err
	}
	version, err := system.Output(ctx, setup.Command{Name: "twg", Args: []string{"--version"}, Env: twgEnv()})
	if err != nil || !setup.VersionAtLeast(version, "1.3.8") {
		return integration.OAuthConnection{}, fmt.Errorf("TWG version unavailable")
	}
	profile, err := oauthProfile(ctx, cfg, system)
	if err != nil {
		return connection, nil
	} // Available for an explicit, revalidated retry only.
	if profile == nil {
		// With no selected profile there is no saved grant to renew. Confirm via
		// the released CLI's structured missing-profile contract, not prose.
		data, failure := system.Output(ctx, setup.Command{Name: "twg", Args: twgArgs(cfg, "whoami"), Env: twgEnv()})
		var result struct {
			OK    *bool `json:"ok"`
			Error struct {
				Code string `json:"code"`
			} `json:"error"`
		}
		connection.SignInRequired = failure != nil && json.Unmarshal([]byte(data), &result) == nil && result.OK != nil && !*result.OK && result.Error.Code == "AUTH_PROFILE_MISSING"
		return connection, nil
	}
	cfg.output = system.Output
	_, _ = verifyTWG(ctx, cfg) // Native silent renewal; no inference from an opaque failure.
	return connection, nil
}

func (Source) ReconnectOAuth(ctx context.Context, expected string, system integration.OAuthSystem) error {
	cfg, connection, err := configuredOAuth()
	if err != nil || connection.ID == "" || connection.ID != expected {
		return fmt.Errorf("Jira OAuth connection changed")
	}
	profile, err := oauthProfile(ctx, cfg, system)
	if err != nil {
		return err
	}
	args := []string{"--profile", cfg.Profile, "login", "--force", "--site", cfg.CloudID}
	if profile == nil {
		args = []string{"login", "--new-profile", cfg.Profile, "--site", cfg.CloudID}
	}
	_, beforeLogin, checkErr := configuredOAuth()
	if checkErr != nil || beforeLogin.ID != expected {
		return fmt.Errorf("Jira configuration changed before sign-in")
	}
	if err := system.Run(ctx, setup.Command{Name: "twg", Args: args, Env: twgEnv()}); err != nil {
		return fmt.Errorf("TWG foreground sign-in did not complete")
	}
	current, fresh, err := configuredOAuth()
	if err != nil || fresh.ID != expected {
		return fmt.Errorf("Jira configuration changed during sign-in")
	}
	current.output = system.Output
	if _, err := verifyTWG(ctx, current); err != nil {
		return err
	}
	return nil
}

var _ integration.OAuthReconnector = Source{}
