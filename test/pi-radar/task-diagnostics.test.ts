import assert from "node:assert/strict";
import { test } from "node:test";
import { parseTaskDiagnostics } from "../../extensions/pi-radar/binding-diagnostics.ts";
import { taskFixture, taskCursor } from "./fixtures/tasks.ts";
const parse=(data:any,query:any={})=>parseTaskDiagnostics(JSON.stringify(data),query);
for(const scope of ["origin","feedback","installation"]){
 test(`task inventory preserves ${scope} cached lifecycle/linking/retention evidence`,()=>{const data=taskFixture(scope);assert.deepEqual(parse(data,{scope,id:"7",state:"done",limit:3,cursor:taskCursor(0)}),data);});
 for(const reason of ["daemon_unavailable","snapshot_changed_restart_pagination"])test(`task inventory preserves ${scope}/${reason} as unknown`,()=>{const data=taskFixture(scope);data.available=false;data.evidence="unavailable";data.reason=reason;delete data.inventory;assert.deepEqual(parse(data,{scope}),data);});
}
for(const decision of ["no_work_item_inputs","work_item_not_done","activity_or_review_pending","durable_review_pending","source_completion_ready"])test(`task inventory preserves prospective ${decision}, not recorded-state provenance`,()=>{
 const data=taskFixture(),life=data.inventory.items[0].task.lifecycle;life.decision=decision;life.source_state=decision==="no_work_item_inputs"?"unchanged":decision==="source_completion_ready"?"done":"active";
 if(decision==="no_work_item_inputs")life.work_item_inputs=life.done_work_item_inputs=0;
 assert.deepEqual(parse(data),data);
});
for(const decision of ["task_not_done","completion_time_missing_or_invalid","retention_pending","retention_gate_passed","agent_work_or_review_pending"])test(`task inventory preserves production ${decision} without recomputing eligibility`,()=>{
 const data=taskFixture(),task=data.inventory.items[0].task;task.gc_retention.decision=decision;if(["task_not_done","completion_time_missing_or_invalid"].includes(decision))delete task.gc_retention.ready_at;
 task.done_at="not-a-completion-time";task.updated_at="recorded-invalid-time";assert.deepEqual(parse(data),data);
});
test("task inventory preserves complete, empty, absent-origin and snapshot-bound pages",()=>{
 const absent=taskFixture();absent.available=false;absent.evidence="unavailable";absent.reason="origin_not_registered";delete absent.inventory;delete absent.origin_workspace_id;assert.deepEqual(parse(absent),absent);
 const empty=taskFixture();empty.inventory.total=0;empty.inventory.items=[];assert.deepEqual(parse(empty),empty);
 const first=taskFixture(),second=taskFixture();first.inventory.total=second.inventory.total=2;first.inventory.pagination_complete=false;first.inventory.next_cursor=taskCursor(1);
 second.inventory.items[0].id=second.inventory.items[0].task.record_id=second.inventory.items[0].task.sources[0].record_id="record-2";
 assert.deepEqual(parse(first,{limit:1}),first);assert.deepEqual(parse(second,{limit:1,cursor:first.inventory.next_cursor}),second);
});
test("task inventory preserves truncated source summaries without deriving full production decisions",()=>{
 const data=taskFixture(),task=data.inventory.items[0].task;task.source_count=25;task.truncated=true;
 task.sources=Array.from({length:16},(_,i)=>({...task.sources[0],id:"ref:"+i.toString(16).padStart(64,"0")}));
 task.lifecycle.work_item_inputs=task.lifecycle.done_work_item_inputs=task.lifecycle.authoritative_refs=25;task.lifecycle.activity_holds=1;task.lifecycle.next_review_pending=true;task.lifecycle.decision="activity_or_review_pending";task.lifecycle.source_state="active";
 task.gc_retention.decision="agent_work_or_review_pending";assert.deepEqual(parse(data),data);
});
test("task inventory preserves zero IDs, native repeated clipping and coincident clipped display IDs",()=>{
 const data=taskFixture(),row=data.inventory.items[0],task=row.task;task.task_id=0;delete task.sources[0].task_id;
 task.record_id=row.id="\uFFFD".repeat(512)+"…";const bytes=Buffer.from(task.record_id);task.sources[0].record_id=bytes.subarray(0,512).toString("utf8")+"…";
 task.state="";delete task.done_at;delete task.updated_at;assert.deepEqual(parse(data,{id:"0"}),data);
 data.inventory.items.push(structuredClone(row));data.inventory.total=2;assert.deepEqual(parse(data),data);
});
test("task inventory preserves native UTF-8 byte ordering rather than JavaScript UTF-16 ordering",()=>{
 const data=taskFixture(),base=data.inventory.items[0];data.inventory.items=["\uE000","😀"].map(id=>{const row=structuredClone(base);row.id=row.task.record_id=row.task.sources[0].record_id=id;return row;});data.inventory.total=2;
 assert.deepEqual(parse(data),data);
});
const invalid:Record<string,(d:any)=>void>={
 "private envelope":d=>{d.private_payload="sentinel";},"private page":d=>{d.inventory.private_payload="sentinel";},"private row":d=>{d.inventory.items[0].private_payload="sentinel";},
 "private task":d=>{d.inventory.items[0].task.note="sentinel";},"private lifecycle":d=>{d.inventory.items[0].task.lifecycle.decision_evidence="sentinel";},"private retention":d=>{d.inventory.items[0].task.gc_retention.private_payload="sentinel";},"private source":d=>{d.inventory.items[0].task.sources[0].metadata={token:"sentinel"};},
 "schema":d=>{d.diagnostics_schema=43;},"section":d=>{d.section="workspaces";},"scope":d=>{d.scope="feedback";},"available type":d=>{d.available="true";},"missing feedback":d=>{delete d.feedback_workspace_id;},"missing origin":d=>{delete d.origin_workspace_id;},"available reason":d=>{d.reason="daemon_unavailable";},"envelope evidence":d=>{d.evidence="live_execution";},
 "page schema":d=>{d.inventory.diagnostics_schema=43;},"page section":d=>{d.inventory.section="bindings";},"page evidence":d=>{d.inventory.evidence="live_execution";},"capture time":d=>{d.inventory.observed_at="2026-02-31T12:00:00Z";},"snapshot":d=>{d.inventory.snapshot="A".repeat(64);},"pending":d=>{d.inventory.resource_refresh_pending=1;},"limitation":d=>{d.inventory.limitations[0]="sentinel";},"duplicate limitation":d=>{d.inventory.limitations[0]=d.inventory.limitations[1];},
 "total":d=>{d.inventory.total=0;},"missing items":d=>{d.inventory.items=[];},"null row":d=>{d.inventory.items[0]=null;},"null task":d=>{d.inventory.items[0].task=null;},"row identity":d=>{d.inventory.items[0].id="other";},"empty identity":d=>{d.inventory.items[0].id=d.inventory.items[0].task.record_id="";},
 "task state":d=>{d.inventory.items[0].task.state=null;},"activity":d=>{d.inventory.items[0].task.activity="private";},"empty done":d=>{d.inventory.items[0].task.done_at="";},"long updated":d=>{d.inventory.items[0].task.updated_at="x".repeat(1540);},
 "sources count":d=>{d.inventory.items[0].task.source_count=2;},"sources null":d=>{d.inventory.items[0].task.sources=null;},"source null":d=>{d.inventory.items[0].task.sources[0]=null;},"source ID":d=>{d.inventory.items[0].task.sources[0].id="private";},"source parent":d=>{d.inventory.items[0].task.sources[0].record_id="other";},"source task":d=>{d.inventory.items[0].task.sources[0].task_id=8;},"source role":d=>{d.inventory.items[0].task.sources[0].role="private";},"source lifetime":d=>{d.inventory.items[0].task.sources[0].lifecycle="private";},"source authority":d=>{d.inventory.items[0].task.sources[0].authority="private";},"source activity":d=>{d.inventory.items[0].task.sources[0].activity="private";},"source text":d=>{d.inventory.items[0].task.sources[0].path="x".repeat(1540);},
 "lifecycle null":d=>{d.inventory.items[0].task.lifecycle=null;},"lifecycle evidence":d=>{d.inventory.items[0].task.lifecycle.evidence="manual_provenance";},"lifecycle decision":d=>{d.inventory.items[0].task.lifecycle.decision="authorized";},"lifecycle state":d=>{d.inventory.items[0].task.lifecycle.source_state="active";},"lifecycle excess done":d=>{d.inventory.items[0].task.lifecycle.done_work_item_inputs=2;},"lifecycle excess fallback":d=>{d.inventory.items[0].task.lifecycle.fallback_work_item_inputs=2;},"lifecycle excess inputs":d=>{d.inventory.items[0].task.lifecycle.authoritative_refs=0;},
 "retention null":d=>{d.inventory.items[0].task.gc_retention=null;},"retention decision":d=>{d.inventory.items[0].task.gc_retention.decision="authorized";},"retention evidence":d=>{d.inventory.items[0].task.gc_retention.evidence="execution_eligibility";},"retention missing ready":d=>{delete d.inventory.items[0].task.gc_retention.ready_at;},"retention invalid ready":d=>{d.inventory.items[0].task.gc_retention.ready_at="0000-01-01T00:00:00Z";},"retention unexpected ready":d=>{d.inventory.items[0].task.gc_retention.decision="task_not_done";},
 "incomplete cursor missing":d=>{d.inventory.total=2;d.inventory.pagination_complete=false;},"incomplete cursor stuck":d=>{d.inventory.total=2;d.inventory.pagination_complete=false;d.inventory.next_cursor=taskCursor(0);},"cursor snapshot":d=>{d.inventory.total=2;d.inventory.pagination_complete=false;d.inventory.next_cursor=taskCursor(1,"b".repeat(64));},"cursor padding":d=>{d.inventory.total=2;d.inventory.pagination_complete=false;d.inventory.next_cursor=taskCursor(1)+"=";},"complete cursor":d=>{d.inventory.next_cursor=taskCursor(1);},
 "private unavailable":d=>{d.available=false;d.evidence="unavailable";d.reason="daemon_unavailable";delete d.inventory;d.private_payload="sentinel";},"unavailable fallback":d=>{d.available=false;d.evidence="unavailable";d.reason="daemon_unavailable";},
};
for(const key of ["task_id","source_count","authored_identity_count","linking_component_records"])for(const value of [-1,0.5,Number.MAX_SAFE_INTEGER+1,"sentinel"])invalid[`${key}/${value}`]=d=>{d.inventory.items[0].task[key]=value;};
for(const key of ["review","acknowledged","decision_reason_available","linking_blocked","truncated"])invalid[`${key}/type`]=d=>{d.inventory.items[0].task[key]="sentinel";};
for(const key of ["work_item_inputs","done_work_item_inputs","fallback_work_item_inputs","authoritative_refs","activity_holds","review_holds"])for(const value of [-1,0.5,2,"sentinel"])invalid[`${key}/${value}`]=d=>{d.inventory.items[0].task.lifecycle[key]=value;};
for(const key of ["recorded_review_pending","next_review_pending"])invalid[`${key}/type`]=d=>{d.inventory.items[0].task.lifecycle[key]="sentinel";};
for(const key of ["active","lifecycle_input","authored","review","muted","binding_problem"])invalid[`source/${key}`]=d=>{d.inventory.items[0].task.sources[0][key]="sentinel";};
for(const key of ["binding_count","cleanup_problem_count"])invalid[`source/${key}`]=d=>{d.inventory.items[0].task.sources[0][key]=-1;};
for(const key of ["revision","total"])for(const value of [-1,0.5,Number.MAX_SAFE_INTEGER+1])invalid[`page/${key}/${value}`]=d=>{d.inventory[key]=value;};
for(const [name,mutate] of Object.entries(invalid))test(`task inventory rejects ${name} without quoting private input`,()=>{const data=taskFixture();mutate(data);assert.throws(()=>parse(data),e=>e instanceof Error&&!e.message.includes("sentinel")&&/task metadata.*fallback.*retry/.test(e.message));});
for(const query of [{id:"other"},{id:"007"},{state:"active"},{scope:"private"},{limit:0},{limit:51},{cursor:taskCursor(0,"b".repeat(64))},{cursor:taskCursor(2)}])test(`task inventory binds exact query ${JSON.stringify(query)}`,()=>assert.throws(()=>parse(taskFixture(),query)));
for(const raw of ["null","[]",'{"private":"sentinel",',"sentinel".repeat(50000)])test(`task inventory sanitizes malformed/oversized output (${raw.length} bytes)`,()=>assert.throws(()=>parseTaskDiagnostics(raw,{}),e=>e instanceof Error&&!e.message.includes("sentinel")&&/fallback.*retry/.test(e.message)));

for(const key of ["gc_retention","authored_identity_count","linking_component_records","linking_blocked","lifecycle","record_id","task_id","state","activity","review","acknowledged","decision_reason_available","source_count","sources","truncated"])test(`task inventory rejects missing required ${key}`,()=>{const data=taskFixture();delete data.inventory.items[0].task[key];assert.throws(()=>parse(data));});
for(const kind of ["truncation","too-many-sources","unsorted-rows","coercible-lifecycle","unknown-unavailable-reason"])test(`task inventory rejects inconsistent ${kind}`,()=>{
 const data=taskFixture(),task=data.inventory.items[0].task;
 if(kind==="truncation")task.truncated=true;
 if(kind==="too-many-sources"){task.source_count=17;task.truncated=true;task.sources=Array.from({length:17},()=>structuredClone(task.sources[0]));}
 if(kind==="unsorted-rows"){const copy=structuredClone(data.inventory.items[0]);copy.id=copy.task.record_id=copy.task.sources[0].record_id="aaa";data.inventory.items.push(copy);data.inventory.total=2;}
 if(kind==="coercible-lifecycle")task.lifecycle.decision=["source_completion_ready"];
 if(kind==="unknown-unavailable-reason"){data.available=false;data.evidence="unavailable";data.reason="sentinel";delete data.inventory;}
 assert.throws(()=>parse(data));
});
test("task inventory enforces the native page bound separately from the outer response bound",()=>{
 const data=taskFixture(),base=data.inventory.items[0],clipped="\uFFFD".repeat(512)+"…";data.inventory.items=[];
 for(let i=0;Buffer.byteLength(JSON.stringify(data.inventory))<=256*1024;i++){
  const row=structuredClone(base),task=row.task;row.id=task.record_id=task.sources[0].record_id="record-"+String(i).padStart(2,"0");task.done_at=task.updated_at=clipped;
  for(const key of ["provider_id","source","kind","observed_at","path","workspace_id","agent_id","signal"])task.sources[0][key]=clipped;
  data.inventory.items.push(row);data.inventory.total=data.inventory.items.length;
 }
 assert.ok(data.inventory.total<=50);assert.ok(Buffer.byteLength(JSON.stringify(data))<300*1024);assert.throws(()=>parse(data,{limit:50}));
});
