package tmux

import (
	"context"
	"strings"
	"testing"

	"radar/internal/integration"
	"radar/internal/integration/tmux/sessionlease"
	"radar/internal/protocol"
)

func TestRegisteredExpiryCoversRetiredTerminalWithoutSourceRef(t *testing.T) {
	for _, scenario := range []string{"absent", "appears", "present", "replaced", "renamed", "attached", "ambiguous"} {
		t.Run(scenario, func(t *testing.T) {
			_, owner, _, _, runner := retirementOverlapFixture(t)
			ctx := context.Background()
			original := runner.base.sessions["$7"]
			set := func(leases ...sessionlease.Identity) {
				runner.base.sessions = map[string]sessionlease.Identity{}
				for _, id := range leases {
					runner.base.sessions[id.ID], runner.base.sessions[id.Name] = id, id
				}
			}
			if scenario == "absent" || scenario == "appears" {
				set()
			}
			req := integration.CleanupPreviewRequest{Mode: integration.CleanupExpired, Task: protocol.Task{SourceRefs: []protocol.SourceRef{{
				ID: "workspace:" + owner.ID, Source: "workspace", Kind: "workspace", Path: owner.Path, WorkspaceID: owner.ID, ProvidesWorkspace: true,
			}}}}
			if scenario == "ambiguous" {
				row := "12\t34\t$7\t" + owner.SessionName + "\t0\t1\t" + owner.Path + "\n"
				runner.listing = row + row
			}
			targets, err := previewCleanup(ctx, runner, req)
			if scenario == "ambiguous" {
				if err == nil || len(targets) != 0 {
					t.Fatal("ambiguous runtime listing produced a plan", targets, err)
				}
				return
			}
			if err != nil || len(targets) != 1 || targets[0].ResourceID != owner.SessionName || targets[0].WorkspaceID != owner.ID {
				t.Fatal("registration was not covered exactly once", targets, err)
			}
			target := targets[0]
			if scenario == "absent" || scenario == "appears" {
				if target.Operation["runtime_absent"] != "true" || target.Operation["runtime_id"] != "" {
					t.Fatal("absence was not recorded", target)
				}
			} else if target.Operation["runtime_id"] != original.Key() || target.Operation["session_id"] != original.ID {
				t.Fatal("live session was not pinned", target)
			}
			switch scenario {
			case "appears":
				set(original)
			case "replaced":
				original.ID = "$9"
				set(original)
			case "renamed":
				original.Name = "renamed"
				set(original)
			case "attached":
				runner.listing = "12\t34\t$7\t" + owner.SessionName + "\t1\t1\t" + owner.Path + "\n"
			}
			provider, release, err := admitCleanup(ctx, runner, targets, req.Mode, false)
			if err == nil {
				defer release()
				_, err = provider.Cleanup(ctx, integration.CleanupRequest{Target: target, Mode: req.Mode})
			}
			if scenario == "present" {
				if err != nil || len(runner.base.killed) != 1 || runner.base.killed[0] != "$7" {
					t.Fatal("expected one pinned removal", runner.base.killed, err)
				}
				return
			}
			if len(runner.base.killed) != 0 || (err != nil) != (scenario != "absent") {
				t.Fatal("no-op or refusal unexpectedly dispatched a kill", runner.base.killed, err)
			}
			if scenario == "attached" && !strings.Contains(err.Error(), "attached") {
				t.Fatal(err)
			}
		})
	}
}
