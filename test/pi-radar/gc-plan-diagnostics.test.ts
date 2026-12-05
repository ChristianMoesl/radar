import assert from "node:assert/strict";
import { test } from "node:test";
import { parseGCPlan } from "../../extensions/pi-radar/gc-plan-diagnostics.ts";
import { gcPlanCursor, gcPlanFixture } from "./fixtures/gc-plan.ts";
const parse = (data: any, query: any = {}) => parseGCPlan(JSON.stringify(data), query);
for (const scope of ["origin", "feedback", "installation"]) {
 for (const stage of ["safe_cleanup", "runtime_retirement", "expired_cleanup"]) test(`GC plan preserves ${scope}/${stage} without execution authority`, () => {
  const data=gcPlanFixture(scope),view=data.inventory.items[0].gc_plan;
  view.next_stage=stage;
  if(stage==="safe_cleanup"){delete view.workspace_id;delete view.expiry_at;}
  assert.deepEqual(parse(data,{scope,parent_id:"7",id:view.id,limit:3,cursor:gcPlanCursor(0)}),data);
 });
 for (const reason of ["daemon_unavailable", "snapshot_changed_restart_pagination"]) test(`GC plan preserves unavailable ${scope}/${reason}`, () => {
  const data=gcPlanFixture(scope);data.available=false;data.evidence="unavailable";data.reason=reason;delete data.inventory;
  assert.deepEqual(parse(data,{scope}),data);
 });
}
for (const decision of ["task_not_done", "completion_time_missing_or_invalid", "retention_pending", "agent_work_or_review_pending", "no_workspace_candidates", "outside_workspace_root"]) test(`GC plan preserves native ${decision} without recomputing planner gates`, () => {
 const data=gcPlanFixture(),view=data.inventory.items[0].gc_plan;
 view.decision=decision;delete view.next_stage;delete view.expiry_at;
 if(decision!=="outside_workspace_root"){delete view.path;delete view.workspace_id;}
 view.gc_retention.decision=["outside_workspace_root","no_workspace_candidates"].includes(decision)?"retention_gate_passed":decision;
 if(["task_not_done","completion_time_missing_or_invalid"].includes(decision))delete view.gc_retention.ready_at;
 assert.deepEqual(parse(data),data);
});
test("GC plan preserves absent origin, empty selection and time-dependent snapshot progress",()=>{
 const absent=gcPlanFixture();absent.available=false;absent.evidence="unavailable";absent.reason="origin_not_registered";delete absent.inventory;delete absent.origin_workspace_id;assert.deepEqual(parse(absent),absent);
 const empty=gcPlanFixture();empty.inventory.items=[];empty.inventory.total=0;assert.deepEqual(parse(empty),empty);
 const first=gcPlanFixture(),second=gcPlanFixture();first.inventory.total=second.inventory.total=2;first.inventory.pagination_complete=false;first.inventory.next_cursor=gcPlanCursor(1);
 second.inventory.items[0].id=second.inventory.items[0].gc_plan.id="gc-plan:"+"d".repeat(64);
 assert.deepEqual(parse(first,{limit:1}),first);assert.deepEqual(parse(second,{limit:1,cursor:first.inventory.next_cursor}),second);
});
test("GC plan preserves native byte clipping, duplicate counts and zero numeric task IDs",()=>{
 const data=gcPlanFixture(),view=data.inventory.items[0].gc_plan;view.task_id=0;view.occurrences=3;
 view.path=view.workspace_id="\uFFFD".repeat(512)+"…";
 for(const parent of ["x".repeat(512),"é".repeat(512),"a".repeat(511)+"é"]){const bytes=Buffer.from(parent);view.record_id=bytes.length>512?bytes.subarray(0,512).toString("utf8")+"…":parent;assert.deepEqual(parse(data,{parent_id:parent}),data);}
 assert.deepEqual(parse(data,{parent_id:"0"}),data);
});
const invalid:Record<string,(d:any)=>void>={
 "private envelope":d=>{d.private_payload="sentinel";},"private page":d=>{d.inventory.private_payload="sentinel";},"private row":d=>{d.inventory.items[0].private_payload="sentinel";},
 "private plan":d=>{d.inventory.items[0].gc_plan.command="sentinel";},"private retention":d=>{d.inventory.items[0].gc_plan.gc_retention.private_payload="sentinel";},
 "schema":d=>{d.diagnostics_schema=43;},"section":d=>{d.section="tasks";},"scope":d=>{d.scope="feedback";},"available type":d=>{d.available="true";},
 "missing feedback":d=>{delete d.feedback_workspace_id;},"empty feedback":d=>{d.feedback_workspace_id="";},"missing origin":d=>{delete d.origin_workspace_id;},"long feedback":d=>{d.feedback_workspace_id="x".repeat(513);},
 "available reason":d=>{d.reason="daemon_unavailable";},"envelope evidence":d=>{d.evidence="execution_authorized";},"page evidence":d=>{d.inventory.evidence="cached_daemon_state";},
 "page schema":d=>{d.inventory.diagnostics_schema=43;},"page section":d=>{d.inventory.section="tasks";},"capture date":d=>{d.inventory.observed_at="2026-02-31T12:00:00Z";},"capture year zero":d=>{d.inventory.observed_at="0000-01-01T00:00:00Z";},
 "snapshot":d=>{d.inventory.snapshot="A".repeat(64);},"pending":d=>{d.inventory.resource_refresh_pending=1;},"limitation":d=>{d.inventory.limitations[0]="sentinel";},"duplicate limitation":d=>{d.inventory.limitations[0]=d.inventory.limitations[1];},
 "missing row":d=>{d.inventory.items=[];},"total":d=>{d.inventory.total=0;},"null row":d=>{d.inventory.items[0]=null;},"null plan":d=>{d.inventory.items[0].gc_plan=null;},
 "duplicate row":d=>{d.inventory.items.push(structuredClone(d.inventory.items[0]));d.inventory.total=2;},
 "unsorted rows":d=>{const first=structuredClone(d.inventory.items[0]);first.id=first.gc_plan.id="gc-plan:"+"d".repeat(64);d.inventory.items.unshift(first);d.inventory.total=2;},
 "row ID":d=>{d.inventory.items[0].id="sentinel";},"nested ID":d=>{d.inventory.items[0].gc_plan.id="gc-plan:"+"d".repeat(64);},
 "record ID":d=>{d.inventory.items[0].gc_plan.record_id="";},"row evidence":d=>{d.inventory.items[0].gc_plan.evidence="fresh_execution_check";},"eligibility":d=>{d.inventory.items[0].gc_plan.execution_eligibility="authorized";},
 "decision":d=>{d.inventory.items[0].gc_plan.decision="cleanup_authorized";},"coercible decision":d=>{d.inventory.items[0].gc_plan.decision=["candidate"];},"missing path":d=>{delete d.inventory.items[0].gc_plan.path;},
 "missing stage":d=>{delete d.inventory.items[0].gc_plan.next_stage;},"stage":d=>{d.inventory.items[0].gc_plan.next_stage="shell";},"missing workspace":d=>{delete d.inventory.items[0].gc_plan.workspace_id;},
 "missing expiry":d=>{delete d.inventory.items[0].gc_plan.expiry_at;},"expiry date":d=>{d.inventory.items[0].gc_plan.expiry_at="2026-02-31T12:00:00Z";},
 "safe stage with workspace":d=>{d.inventory.items[0].gc_plan.next_stage="safe_cleanup";},"noncandidate stage":d=>{d.inventory.items[0].gc_plan.decision="outside_workspace_root";},
 "null retention":d=>{d.inventory.items[0].gc_plan.gc_retention=null;},"retention decision":d=>{d.inventory.items[0].gc_plan.gc_retention.decision="deletion_authorized";},
 "retention evidence":d=>{d.inventory.items[0].gc_plan.gc_retention.evidence="execution_checked";},"retention missing ready":d=>{delete d.inventory.items[0].gc_plan.gc_retention.ready_at;},"retention date":d=>{d.inventory.items[0].gc_plan.gc_retention.ready_at="sentinel";},
 "candidate pending":d=>{d.inventory.items[0].gc_plan.gc_retention.decision="retention_pending";},
 "incomplete without cursor":d=>{d.inventory.total=2;d.inventory.pagination_complete=false;},"nonadvancing cursor":d=>{d.inventory.total=2;d.inventory.pagination_complete=false;d.inventory.next_cursor=gcPlanCursor(0);},
 "wrong cursor snapshot":d=>{d.inventory.total=2;d.inventory.pagination_complete=false;d.inventory.next_cursor=gcPlanCursor(1,"b".repeat(64));},
 "noncanonical offset":d=>{d.inventory.total=2;d.inventory.pagination_complete=false;d.inventory.next_cursor=Buffer.from(`${d.inventory.snapshot}:01`).toString("base64url");},
 "padded cursor":d=>{d.inventory.total=2;d.inventory.pagination_complete=false;d.inventory.next_cursor=gcPlanCursor(1)+"=";},"complete cursor":d=>{d.inventory.next_cursor=gcPlanCursor(1);},
 "private unavailable":d=>{d.available=false;d.evidence="unavailable";d.reason="daemon_unavailable";delete d.inventory;d.private_payload="sentinel";},
 "unavailable page":d=>{d.available=false;d.evidence="unavailable";d.reason="daemon_unavailable";},
};
for(const field of ["revision","total"])for(const value of [-1,1.5,Number.MAX_SAFE_INTEGER+1])invalid[`${field}/${value}`]=d=>{d.inventory[field]=value;};
for(const field of ["task_id","occurrences"])for(const value of [-1,1.5,Number.MAX_SAFE_INTEGER+1,...(field==="occurrences"?[0]:[])])invalid[`${field}/${value}`]=d=>{d.inventory.items[0].gc_plan[field]=value;};
for(const [name,mutate] of Object.entries(invalid))test(`GC plan rejects ${name} without quoting private input`,()=>{
 const data=gcPlanFixture();mutate(data);assert.throws(()=>parse(data),e=>e instanceof Error&&!e.message.includes("sentinel")&&/GC plan metadata.*fallback.*retry/.test(e.message));
});
for(const query of [{parent_id:"other"},{id:"gc-plan:"+"d".repeat(64)},{limit:0},{limit:51},{scope:"private"},{cursor:gcPlanCursor(0,"b".repeat(64))},{cursor:gcPlanCursor(2)}])test(`GC plan binds exact query ${JSON.stringify(query)}`,()=>assert.throws(()=>parse(gcPlanFixture(),query)));
for(const mode of ["text-bound", "empty-workspace", "retention-unexpected-ready", "retention-year-zero", "outside-missing-path", "empty-candidates-with-path", "empty-candidates-with-hold", "task-gate-mismatch"])test(`GC plan rejects inconsistent finite metadata ${mode}`,()=>{
 const data=gcPlanFixture(),view=data.inventory.items[0].gc_plan;
 if(mode==="text-bound")view.path="x".repeat(1540);
 if(mode==="empty-workspace")view.workspace_id="";
 if(mode==="retention-unexpected-ready")view.gc_retention.decision="task_not_done";
 if(mode==="retention-year-zero")view.gc_retention.ready_at="0000-01-01T00:00:00Z";
 if(mode.startsWith("outside-")||mode.startsWith("empty-candidates")||mode==="task-gate-mismatch"){
  view.decision=mode==="outside-missing-path"?"outside_workspace_root":mode==="task-gate-mismatch"?"retention_pending":"no_workspace_candidates";
  delete view.next_stage;delete view.expiry_at;
  if(mode!=="empty-candidates-with-path"){delete view.path;delete view.workspace_id;}
  if(mode==="empty-candidates-with-hold")view.gc_retention.decision="agent_work_or_review_pending";
 }
 assert.throws(()=>parse(data));
});
test("GC plan enforces the native page byte budget separately from the outer output bound",()=>{
 const data=gcPlanFixture(),base=data.inventory.items[0],clipped="\uFFFD".repeat(512)+"…";
 data.inventory.items=Array.from({length:50},(_,i)=>{const row=structuredClone(base);row.id=row.gc_plan.id="gc-plan:"+i.toString(16).padStart(64,"0");row.gc_plan.record_id=row.gc_plan.path=row.gc_plan.workspace_id=clipped;row.gc_plan.task_id=row.gc_plan.occurrences=Number.MAX_SAFE_INTEGER;row.gc_plan.expiry_at="2026-01-08T00:00:00.123456789Z";row.gc_plan.gc_retention.ready_at="2026-01-02T00:00:00.123456789Z";return row;});
 data.inventory.total=50;const raw=JSON.stringify(data);
 assert.ok(Buffer.byteLength(JSON.stringify(data.inventory))>256*1024);assert.ok(Buffer.byteLength(raw)<300*1024);
 assert.throws(()=>parseGCPlan(raw,{limit:50}));
});
for(const raw of ["null","[]",'{"private":"sentinel",',"sentinel".repeat(50000)])test(`GC plan sanitizes malformed/oversized output (${raw.length} bytes)`,()=>assert.throws(()=>parseGCPlan(raw,{}),e=>e instanceof Error&&!e.message.includes("sentinel")&&/fallback.*retry/.test(e.message)));
