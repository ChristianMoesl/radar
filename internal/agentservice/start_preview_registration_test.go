package agentservice

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"radar/internal/integration"
	"radar/internal/protocol"
)

func TestNativeStartupPreviewRefusesChangedEvidence(t *testing.T) {
	for _, operation := range []string{"start", "restart"} {
		t.Run(operation, func(t *testing.T) {
			for _, desired := range []bool{false, true} {
				name := "stopped"
				if desired {
					name = "desired"
				}
				t.Run(name, func(t *testing.T) {
					for _, kind := range []string{"entrypoint", "collection", "desired", "workspace", "version", "extension", "same_bytes_replacement", "same_inode_rewrite", "missing", "symlink", "fifo", "instance_replacement", "root_replacement", "returned_binding", "cancelled", "absolute_expiry", "native_error", "unchanged", "unrelated_file"} {
						t.Run(kind, func(t *testing.T) {
							reg := probeFixture(t)
							reg.Desired = desired
							dir, _ := instanceDir(reg.ID)
							path := filepath.Join(dir, "registration.json")
							if err := atomicJSON(path, reg); err != nil {
								t.Fatal(err)
							}
							parent, cancel := context.WithCancel(context.Background())
							defer cancel()
							expired := false
							ctx := startAbsoluteContext{Context: parent, expired: func() bool { return expired }, liveUntil: time.Now().Add(time.Hour)}
							nativeErr := errors.New("fixture native preview failure")
							plan := integration.WorkspaceReconcilePlan{WorkspaceID: reg.Workspace.ID, PlanID: strings.Repeat("a", 64)}
							prepared := 0
							var retained registrationAdmissionFile
							manager := New(workspaceFixture{
								lookup: func(context.Context, string) (protocol.AgentWorkspaceBinding, error) {
									t.Fatal("preview inspected runner workspace")
									return reg.Workspace, nil
								},
								prepare: func(_ context.Context, req integration.AgentWorkspaceRequest) (protocol.AgentWorkspaceBinding, integration.WorkspaceReconcilePlan, error) {
									prepared++
									if !req.Preview || req.Expected == nil || *req.Expected != reg.Workspace || req.Complete != nil {
										t.Fatal("preview lost original binding or acquired execution continuation")
									}
									binding := reg.Workspace
									switch kind {
									case "returned_binding":
										binding.ID += "-changed"
									case "cancelled":
										cancel()
									case "absolute_expiry":
										expired = true // Timer notification deliberately remains live.
									case "native_error":
										registrationAdmissionDrift(t, reg, "entrypoint")
									default:
										registrationAdmissionDrift(t, reg, kind)
									}
									retained = registrationAdmissionSnapshot(t, path)
									if kind == "native_error" {
										return binding, plan, nativeErr
									}
									return binding, plan, nil
								},
							})
							retry := retryState{attempts: 4, problem: "retained supervision evidence"}
							manager.retry[reg.ID] = retry
							wire, err := manager.Handle(ctx, protocol.AgentRequest{ID: reg.ID, Operation: operation, Preview: true})
							if kind == "unchanged" || kind == "unrelated_file" {
								var got integration.WorkspaceReconcilePlan
								if err != nil || json.Unmarshal(wire, &got) != nil || got.PlanID != plan.PlanID || got.WorkspaceID != plan.WorkspaceID {
									t.Fatal("unchanged preview control refused or changed its native plan", err)
								}
							} else if err == nil || len(wire) != 0 {
								t.Error("changed/cancelled preview published a stale native plan", err)
							}
							if kind == "native_error" && !errors.Is(err, nativeErr) {
								t.Error("registration drift erased the original native preview failure", err)
							}
							after := registrationAdmissionSnapshot(t, path)
							if !sameStopFile(retained.info, after.info) || !bytes.Equal(retained.data, after.data) || retained.link != after.link || manager.retry[reg.ID] != retry || prepared != 1 {
								t.Fatal("preview changed concurrent registration/retry evidence or replanned", prepared)
							}
							for _, name := range []string{"pid", "runner.log"} {
								if _, err := os.Lstat(filepath.Join(dir, name)); !os.IsNotExist(err) {
									t.Fatal("preview created native runner evidence", name, err)
								}
							}
						})
					}
				})
			}
		})
	}
}
