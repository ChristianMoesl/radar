import { resourceCursor, resourceFixture } from "./workspace-resources.ts";
export const workspaceCursor = resourceCursor;
export function workspaceFixture(scope = "origin"): any {
 const data = resourceFixture(scope);
 data.section = data.inventory.section = "workspaces";
 data.inventory.items = [{ id: "workspace", workspace: {
  id: "workspace", path: "/registered/workspace", registered: true, feedback: false,
  note_path: "/registered/note.md", sandbox_name: "registered-sandbox", session_name: "registered-session",
  member_count: 1, mount_count: 1, port_count: 1, task_count: 1, agent_owner_count: 1,
  members: [{ path: "/registered/member", repository: "/registered/source" }],
  registered_mounts: [{ path: "/registered/mount", read_only: true }],
  registered_ports: [{ host_port: 8080, sandbox_port: 9090 }], task_ids: [7], agent_owners: ["stopped-owner"],
  retention: [{ task_id: 7, state: "done", done_at: "2026-01-01T00:00:00Z", expiry_at: "2026-01-08T00:00:00Z", activity: "idle", review: false,
   gc_retention: { decision: "retention_gate_passed", ready_at: "2026-01-02T00:00:00Z", evidence: "production_gc_retention_gate_only" } }],
  runtime_evidence: "unknown_not_probed", agent_ownership_evidence: "fresh_registration", execution_eligibility: "blocked_registered_agent", truncated: false,
 } }];
 return data;
}
