import { bindingCursor, bindingFixture } from "./bindings.ts";
export const resourceCursor = bindingCursor;
export function resourceFixture(scope = "origin"): any {
 const data = bindingFixture(scope), id = "workspace-resource:" + "c".repeat(64);
 data.section = data.inventory.section = "workspace_resources";
 data.evidence = data.inventory.evidence = "fresh_registration_with_cached_task_ownership_including_history";
 data.inventory.items = [{ id, workspace_resource: { id, workspace_id: "workspace", kind: "mount", evidence: "fresh_registration", occurrences: 2, mount: { path: "/registered/mount", read_only: true } } }];
 return data;
}
