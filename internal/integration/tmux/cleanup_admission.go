package tmux

import (
	"context"
	"fmt"
	"maps"
	"reflect"
	"strings"

	"radar/internal/integration"
	"radar/internal/integration/tmux/sessionlease"
	"radar/internal/integration/workspace"
	"radar/internal/protocol"
)

type cleanupKey struct{ ref, resource, title string }

type cleanupSession struct {
	request  sessionlease.Request
	identity sessionlease.Identity
}

type admittedCleanup struct {
	Source
	runner        workspace.Runner
	leases        *sessionlease.Set
	sessions      map[cleanupKey]cleanupSession
	targets       []protocol.CleanupTarget
	mode          integration.CleanupMode
	pathsAdmitted bool
}

func targetKey(target protocol.CleanupTarget) cleanupKey {
	return cleanupKey{target.SourceRefID, target.ResourceID, target.Title}
}

func (Source) AdmitCleanup(ctx context.Context, targets []protocol.CleanupTarget, mode integration.CleanupMode) (integration.CleanupProvider, func(), error) {
	return admitCleanup(ctx, workspace.ExecRunner{}, targets, mode, true)
}

func admitCleanup(ctx context.Context, runner workspace.Runner, targets []protocol.CleanupTarget, mode integration.CleanupMode, pathsAdmitted bool) (integration.CleanupProvider, func(), error) {
	bound := &admittedCleanup{runner: runner, leases: sessionlease.New(true), sessions: make(map[cleanupKey]cleanupSession), mode: mode, pathsAdmitted: pathsAdmitted}
	for _, target := range targets {
		target.Operation = maps.Clone(target.Operation)
		bound.targets = append(bound.targets, target)
		if strings.TrimSpace(target.ResourceID) == "" {
			bound.leases.Close()
			return nil, nil, fmt.Errorf("tmux session is required")
		}
		selector, name := target.ResourceID, target.Title
		expected := target.SourceRefID
		if !strings.HasPrefix(expected, "tmux:session:") {
			expected = ""
		}
		expiring := mode == integration.CleanupExpired && target.WorkspaceID != ""
		if mode == integration.CleanupRetire || expiring {
			name, expected = target.ResourceID, target.Operation["runtime_id"]
			selector = "=" + name
			if expiring {
				if id := target.Operation["session_id"]; expected != "" && strings.HasPrefix(id, "$") {
					selector = id
				} else if target.Operation["runtime_absent"] != "true" || expected != "" {
					bound.leases.Close()
					return nil, nil, fmt.Errorf("registered tmux expiry requires a previewed identity or verified absence")
				}
			}
		}
		// Cleanup names are exact, never prefix/glob targets. Collected numeric
		// IDs retain the reusable name so an absent runtime cannot authorize a
		// replacement now using the same registered name.
		if !strings.HasPrefix(selector, "$") {
			selector = "=" + strings.TrimPrefix(selector, "=")
			if name == "" {
				name = strings.TrimPrefix(selector, "=")
			}
		}
		request := sessionlease.Request{Selector: selector, Name: name, Expected: expected, AllowMissing: name != ""}
		identity, err := bound.leases.Admit(ctx, runner, request)
		if err != nil {
			bound.leases.Close()
			return nil, nil, err
		}
		if expiring && identity.ID != "" && (identity.Name != name || target.Operation["runtime_absent"] == "true") {
			bound.leases.Close()
			return nil, nil, fmt.Errorf("registered tmux session appeared or changed after preview; preview cleanup again")
		}
		bound.sessions[targetKey(target)] = cleanupSession{request: request, identity: identity}
	}
	return bound, bound.leases.Close, nil
}

func (b *admittedCleanup) Cleanup(ctx context.Context, req integration.CleanupRequest) (protocol.CleanupTarget, error) {
	// Only exact Service targets/mode may reuse its canonical path bundle.
	// Direct callers retain native admission but acquire their own owner path.
	matched := false
	for _, target := range b.targets {
		matched = matched || b.mode == req.Mode && reflect.DeepEqual(target, req.Target)
	}
	if !matched {
		return req.Target, fmt.Errorf("tmux target or mode was not admitted for cleanup")
	}
	session, ok := b.sessions[targetKey(req.Target)]
	if !ok {
		return req.Target, fmt.Errorf("tmux target was not admitted for cleanup")
	}
	expiring := req.Mode == integration.CleanupExpired && req.Target.WorkspaceID != ""
	verify := func() (sessionlease.Identity, error) {
		request := session.request
		if session.identity.ID != "" {
			request.Selector, request.Expected = session.identity.ID, session.identity.Key()
		}
		current, err := b.leases.Admit(ctx, b.runner, request)
		if err == nil && session.identity.ID == "" && current.ID != "" {
			err = fmt.Errorf("tmux runtime appeared after cleanup admission; refresh and retry")
		}
		if err == nil && expiring && current.ID != "" && current.Name != request.Name {
			err = fmt.Errorf("registered tmux session was renamed; preview cleanup again")
		}
		return current, err
	}
	if req.Mode == integration.CleanupRetire || expiring {
		return removeRegisteredSession(ctx, b.runner, req.Target, verify, b.pathsAdmitted, expiring)
	}
	return cleanupSessionTarget(ctx, b.runner, req.Target, verify)
}

var _ integration.CleanupAdmissionProvider = Source{}
