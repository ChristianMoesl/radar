import { radarPackageVersion } from "./version.ts";

export const bundleSections = ["tasks", "source_refs", "bindings", "workspaces", "workspace_resources", "agents", "agent_schedules", "integrations", "operations"] as const;
export type BundleSection = typeof bundleSections[number];
export type BundleQuery = { section: BundleSection; scope: "origin" | "feedback" | "installation"; limit: 20; cursor?: string };

// Composition only: the caller must use each existing complete native-response
// allowlist. Never accept arbitrary objects, logs, probes or maintenance here.
export async function composeDiagnosticBundle(
  params: Record<string, unknown>,
  read: (query: BundleQuery, signal: AbortSignal) => Promise<Record<string, any>>,
  signal?: AbortSignal,
): Promise<Record<string, any>> {
  const fail = (): never => { throw new Error("Diagnostic bundle unavailable or exceeds bounds; no partial bundle, fallback or automatic retry"); };
  if (Object.keys(params).some(key => !["section", "scope"].includes(key)) || params.section !== "bundle" || typeof params.scope !== "string" || !["origin", "feedback", "installation"].includes(params.scope)) fail();
  const scope = params.scope as BundleQuery["scope"];
  const bounded = AbortSignal.any([...(signal ? [signal] : []), AbortSignal.timeout(30_000)]);
  const deadline = performance.now() + 30_000;
  const guard = () => { bounded.throwIfAborted(); if (performance.now() >= deadline) fail(); };
  try {
    const bundle: Record<string, any> = {
      diagnostics_schema: 44,
      section: "bundle",
      scope,
      private: true,
      loaded_pi_radar_version: radarPackageVersion,
      evidence: "serial_allowlisted_inventory_pages_not_atomic_or_resource_verification",
      coverage: "complete_selected_inventory_pages_not_nested_details",
      limitations: [
        "nine_fixed_inventory_sections_including_retained_relationships_and_schedules",
        "separate_native_capture_times_and_section_snapshots_not_atomic",
        "matching_revision_is_not_daemon_lifetime_registration_or_resource_freshness",
        "nested_summaries_keep_their_original_truncation_and_evidence_limits",
        "no_logs_repository_files_probes_refresh_preview_or_maintenance",
        "at_most_16_reads_96_KiB_and_30_seconds_no_partial_bundle_or_retry",
        "private_local_inspection_not_publication_or_attachment_consent",
      ],
      captures: [],
    };
    let reads = 0;
    let identity: string | undefined;
    for (const section of bundleSections) {
      let cursor: string | undefined;
      let snapshot: string | undefined;
      let total: number | undefined;
      let count = 0;
      const ids = new Set<string>();
      do {
        guard();
        if (reads === 16) fail();
        reads++;
        const data = await read({ section, scope, limit: 20, ...(cursor === undefined ? {} : { cursor }) }, bounded);
        guard();
        const page = data.inventory;
        if (data.available !== true || data.section !== section || data.scope !== scope || !page || page.section !== section) fail();
        const currentIdentity = JSON.stringify([data.feedback_workspace_id, data.origin_workspace_id, page.revision, page.resource_refresh_pending]);
        if (identity === undefined) {
          identity = currentIdentity;
          bundle.feedback_workspace_id = data.feedback_workspace_id;
          if (data.origin_workspace_id !== undefined) bundle.origin_workspace_id = data.origin_workspace_id;
          bundle.revision = page.revision;
          bundle.resource_refresh_pending = page.resource_refresh_pending;
        } else if (currentIdentity !== identity) fail();
        if (snapshot === undefined) { snapshot = page.snapshot; total = page.total; }
        else if (page.snapshot !== snapshot || page.total !== total) fail();
        for (const row of page.items) {
          if (ids.has(row.id)) fail();
          ids.add(row.id);
        }
        count += page.items.length;
        if (page.pagination_complete === true ? count !== total || page.next_cursor !== undefined : page.items.length === 0 || count >= total! || typeof page.next_cursor !== "string" || page.next_cursor === cursor) fail();
        bundle.captures.push(data); // Keep every native page's capture time and limitations.
        if (Buffer.byteLength(JSON.stringify(bundle), "utf8") > 96 * 1024) fail();
        cursor = page.next_cursor;
      } while (cursor !== undefined);
    }
    guard();
    return bundle;
  } catch { return fail(); }
}
