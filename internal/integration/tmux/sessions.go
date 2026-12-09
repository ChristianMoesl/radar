package tmux

import (
	"bufio"
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"radar/internal/command"
	"radar/internal/integration/tmux/sessionlease"
	"radar/internal/linking"
	"radar/internal/protocol"
)

const (
	sessionFormat          = "#{pid}\t#{session_created}\t#{session_id}\t#{session_name}\t#{session_attached}\t#{session_windows}\t#{session_path}"
	collectedSessionFormat = sessionFormat + "#{?" + sessionlease.WorkspaceEnv + ",\t#{" + sessionlease.WorkspaceEnv + "},}"
	activityPaneFormat     = "#{session_id}\t#{pane_dead}\t#{@radar_activity}\t#{pane_id}\t#{@radar_prompt_ids}"
)

type session struct {
	ServerPID     string
	CreatedAt     string
	ID            string
	Name          string
	AttachedCount int
	WindowCount   int
	Path          string
	Activity      protocol.Activity
	PromptIDs     []string
	WorkspaceID   string
}

func SourceStatus(ctx context.Context) protocol.SourceStatus {
	status := protocol.SourceStatus{Name: "tmux", Status: "ok"}
	if _, err := exec.LookPath("tmux"); err != nil {
		status.Status = "disabled"
		status.Detail = "tmux not found"
		return status
	}
	if _, err := tmuxOutput(ctx, "list-sessions", "-F", sessionFormat); err != nil {
		status.Status = "disabled"
		status.Detail = tmuxErrorDetail(err)
	}
	return status
}

func FetchSessions(ctx context.Context, logger *slog.Logger, marks linking.MarkMatcher) ([]protocol.SourceRef, protocol.SourceStatus) {
	status := protocol.SourceStatus{Name: "tmux", Status: "ok"}
	output, err := tmuxOutput(ctx, "list-sessions", "-F", collectedSessionFormat)
	if err != nil {
		status.Status = "error"
		status.Detail = tmuxErrorDetail(err)
		return nil, status
	}

	sessions, err := parseSessionRows(output, true)
	if err != nil {
		status.Status = "error"
		status.Detail = err.Error()
		return nil, status
	}

	paneOutput, err := tmuxOutput(ctx, "list-panes", "-a", "-F", activityPaneFormat)
	if err != nil {
		status.Status = "error"
		status.Detail = tmuxErrorDetail(err)
		return nil, status
	}
	sessionActivities, prompts, err := parseSessionActivities(paneOutput)
	if err != nil {
		status.Status = "error"
		status.Detail = err.Error()
		return nil, status
	}

	// Format lookup also sees the server environment. A value inherited from
	// it is not evidence that Radar started this particular session.
	var globalOwner string
	for _, s := range sessions {
		if s.WorkspaceID != "" {
			globalOwner = globalWorkspaceMarker(ctx)
			break
		}
	}

	sourceRefs := make([]protocol.SourceRef, 0, len(sessions))
	for _, s := range sessions {
		s.Activity = sessionActivities[s.ID]
		s.PromptIDs = prompts[s.ID]
		if globalOwner == "?" || s.WorkspaceID == globalOwner {
			s.WorkspaceID = ""
		}
		sourceRefs = append(sourceRefs, s.SourceRef(marks))
	}

	logger.Debug("collected tmux sessions", "count", len(sourceRefs))
	status.Detail = fmt.Sprintf("%d sessions", len(sourceRefs))
	return sourceRefs, status
}

// A complete native listing belongs to one server and has one row per session
// name/ID. Validate all rows before collection, diagnostics or retirement can
// use a selected row; a valid prefix cannot make ambiguous evidence usable.
func globalWorkspaceMarker(ctx context.Context) string {
	value, err := tmuxOutput(ctx, "show-environment", "-g", sessionlease.WorkspaceEnv)
	if err != nil {
		if strings.HasSuffix(err.Error(), "unknown variable: "+sessionlease.WorkspaceEnv) {
			return ""
		}
		return "?" // Unavailable; do not claim any session in this observation.
	}
	value = strings.TrimSuffix(value, "\n")
	if value == "-"+sessionlease.WorkspaceEnv {
		return ""
	}
	if value, ok := strings.CutPrefix(value, sessionlease.WorkspaceEnv+"="); ok {
		return value
	}
	return "?"
}

func parseSessions(output string) ([]session, error) {
	return parseSessionRows(output, false)
}

func parseSessionRows(output string, withWorkspace bool) ([]session, error) {
	sessions := make([]session, 0)
	names, ids := map[string]bool{}, map[string]bool{}
	serverPID := ""
	scanner := bufio.NewScanner(strings.NewReader(output))
	for scanner.Scan() {
		line := scanner.Text()
		if line == "" {
			continue
		}
		fields := strings.Split(line, "\t")
		if len(fields) != 7 && !(withWorkspace && len(fields) == 8) {
			return nil, fmt.Errorf("unexpected tmux session output: got %d fields", len(fields))
		}
		if fields[0] == "" || fields[1] == "" || fields[2] == "" || fields[3] == "" {
			return nil, fmt.Errorf("unexpected tmux session identity: server pid, creation time, id, and name are required")
		}
		if (serverPID != "" && serverPID != fields[0]) || names[fields[3]] || ids[fields[2]] {
			return nil, fmt.Errorf("unexpected tmux session listing: ambiguous server, session name or id")
		}
		serverPID = fields[0]
		names[fields[3]], ids[fields[2]] = true, true
		attachedCount, err := strconv.Atoi(fields[4])
		if err != nil {
			return nil, fmt.Errorf("unexpected tmux session attached count %q", fields[4])
		}
		windowCount, err := strconv.Atoi(fields[5])
		if err != nil {
			return nil, fmt.Errorf("unexpected tmux session window count %q", fields[5])
		}
		var workspaceID string
		if len(fields) == 8 && len(fields[7]) == 32 {
			if _, err := hex.DecodeString(fields[7]); err == nil {
				workspaceID = fields[7]
			}
		}
		sessions = append(sessions, session{
			ServerPID:     fields[0],
			CreatedAt:     fields[1],
			ID:            fields[2],
			Name:          fields[3],
			AttachedCount: attachedCount,
			WindowCount:   windowCount,
			Path:          fields[6],
			WorkspaceID:   workspaceID,
		})
	}
	return sessions, scanner.Err()
}

func parseSessionActivities(output string) (map[string]protocol.Activity, map[string][]string, error) {
	activities := make(map[string]protocol.Activity)
	prompts := make(map[string][]string)
	scanner := bufio.NewScanner(strings.NewReader(output))
	for scanner.Scan() {
		line := scanner.Text()
		if line == "" {
			continue
		}
		fields := strings.Split(line, "\t")
		if len(fields) != 5 {
			return nil, nil, fmt.Errorf("unexpected tmux pane activity output: got %d fields", len(fields))
		}
		if fields[1] != "0" {
			continue
		}
		value := strings.TrimSpace(fields[2])
		if value == "" {
			continue
		}
		activity, err := protocol.ParseActivity(value)
		if err != nil {
			return nil, nil, err
		}
		activities[fields[0]] = protocol.MergeActivity(activities[fields[0]], activity)
		if activity == protocol.ActivityWaiting && fields[3] != "" && fields[4] != "" {
			for _, id := range strings.Split(fields[4], ",") {
				if !validPromptIdentity(id) {
					return nil, nil, fmt.Errorf("invalid tmux prompt identity")
				}
				prompts[fields[0]] = append(prompts[fields[0]], "prompt:"+fields[3]+":"+id)
			}
		}
	}
	return activities, prompts, scanner.Err()
}

func (s session) sourceRefID() string {
	return strings.Join([]string{"tmux:session", s.ServerPID, s.CreatedAt, s.ID}, ":")
}

func (s session) SourceRef(marks linking.MarkMatcher) protocol.SourceRef {
	status := "detached"
	if s.AttachedCount > 0 {
		status = "attached"
	}
	metadata := map[string]string{
		"server_pid":        s.ServerPID,
		"session_created":   s.CreatedAt,
		"session_id":        s.ID,
		"session":           s.Name,
		"attached_count":    strconv.Itoa(s.AttachedCount),
		"window_count":      strconv.Itoa(s.WindowCount),
		"switch_target":     s.ID,
		"working_directory": s.Path,
		"session_path":      s.Path,
	}
	if mark := marks.FirstValue(s.Name); mark != "" {
		metadata["ticket"] = mark
	}

	return protocol.SourceRef{
		ID:                s.sourceRefID(),
		Activity:          s.Activity,
		ActionableSignals: append([]string(nil), s.PromptIDs...),
		InUse:             s.AttachedCount > 0,
		Source:            "tmux",
		SourceLabel:       "tmux",
		Kind:              "session",
		Role:              protocol.SourceRefRoleAuthoritative,
		EntityID:          s.sourceRefID(),
		Lifecycle:         protocol.SourceRefLifecycleResource,
		Authority:         protocol.SourceRefAuthorityNone,
		Title:             s.Name,
		Path:              s.Path,
		WorkspaceID:       s.WorkspaceID,
		Presentation: protocol.SourceRefPresentation{
			Label: "tmux:session:" + s.Name,
		},
		Status:      status,
		LinkingKeys: linking.Keys(append(marks.Keys(s.Name, s.Path), linking.WorkspaceKey(s.Path))...),
		Metadata:    metadata,
	}
}

func SessionTarget(task protocol.Task) string {
	if task.Kind == "session" {
		if target := metadataValue(task.Metadata, "switch_target", "session_id", "session"); target != "" {
			return target
		}
	}
	for _, ref := range task.SourceRefs {
		if ref.Source == "tmux" && ref.Kind == "session" {
			if target := metadataValue(ref.Metadata, "switch_target", "session_id", "session"); target != "" {
				return target
			}
			return ref.Title
		}
	}
	return ""
}

func SessionRefMatchesCurrent(ref protocol.SourceRef, current protocol.CurrentContext) bool {
	return metadataMatchesSession(ref.Metadata, current) || ref.Title == current.SessionName
}

func metadataMatchesSession(metadata map[string]string, current protocol.CurrentContext) bool {
	for _, key := range []string{"switch_target", "session_id", "session"} {
		value := metadata[key]
		if value != "" && (value == current.SessionID || value == current.SessionName) {
			return true
		}
	}
	return false
}

func metadataValue(metadata map[string]string, keys ...string) string {
	for _, key := range keys {
		if metadata[key] != "" {
			return metadata[key]
		}
	}
	return ""
}

func tmuxOutput(ctx context.Context, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	cmd := command.CommandContext(ctx, "tmux", args...)
	output, err := cmd.Output()
	if err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok {
			return "", fmt.Errorf("tmux %s failed: %s", strings.Join(args, " "), strings.TrimSpace(string(exitErr.Stderr)))
		}
		return "", err
	}
	return string(output), nil
}

func tmuxErrorDetail(err error) string {
	if errors.Is(err, exec.ErrNotFound) {
		return "tmux not found"
	}
	detail := err.Error()
	if strings.Contains(detail, "no server running") {
		return "no tmux server running"
	}
	return detail
}
