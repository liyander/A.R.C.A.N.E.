"use client";

import * as React from "react";
import { toast } from "sonner";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { api } from "@/lib/api";
import type { FindingPoCRun } from "@/lib/types";

export function PoCValidation({findingId,contextTaskId,readOnly,canRun}:{findingId:string;contextTaskId?:string;readOnly?:boolean;canRun:boolean}) {
 const [runs,setRuns]=React.useState<FindingPoCRun[]>([]);
 const [artifactPath,setArtifactPath]=React.useState("");
 const [running,setRunning]=React.useState(false);
 const refresh=React.useCallback(()=>api.findingPoCRuns(findingId,contextTaskId).then(setRuns).catch(e=>toast.error((e as Error).message)),[findingId,contextTaskId]);
 React.useEffect(()=>{void refresh()},[refresh]);
 const run=async()=>{setRunning(true);try{await api.runFindingPoC(findingId,artifactPath,contextTaskId);await refresh();toast.success("PoC validation finished")}catch(e){toast.error((e as Error).message)}finally{setRunning(false)}};
 const verdict=async(id:number,value:"unconfirmed"|"confirmed"|"rejected")=>{try{await api.setFindingPoCVerdict(findingId,id,value,contextTaskId);await refresh()}catch(e){toast.error((e as Error).message)}};
 return <Card><CardHeader><CardTitle>Validation runs</CardTitle><p className="text-sm text-muted-foreground">Run a saved Python or shell draft in a 15 second, network isolated Linux sandbox. Results require researcher review.</p></CardHeader><CardContent className="space-y-4">
 {!readOnly&&<div className="flex gap-2"><Input aria-label="Workspace artifact path" placeholder="Workspace artifact path (optional; available at /artifact/input)" value={artifactPath} onChange={e=>setArtifactPath(e.target.value)}/><Button disabled={!canRun||running} onClick={()=>void run()}>{running?"Running…":"Run saved PoC"}</Button></div>}
 {runs.map(item=><div key={item.id} className="rounded border p-3 text-sm space-y-2"><div className="flex flex-wrap items-center gap-2"><strong>Run #{item.id}</strong><span>Draft v{item.draft_version}</span><span>Exit {item.exit_code}</span>{item.artifact_path&&<span>Artifact: {item.artifact_path}</span>}{item.timed_out&&<span>Timed out</span>}<span>{new Date(item.created_at).toLocaleString()}</span></div>
 {item.stdout&&<pre className="max-h-48 overflow-auto rounded bg-muted p-2 text-xs">{item.stdout}</pre>}{item.stderr&&<pre className="max-h-48 overflow-auto rounded bg-muted p-2 text-xs">{item.stderr}</pre>}
 <details className="text-xs"><summary>Exact script input · SHA-256 {item.script_sha256.slice(0,12)}…</summary><pre className="max-h-48 overflow-auto rounded bg-muted p-2">{item.script_snapshot}</pre></details>
 <div className="flex gap-2 items-center"><span>Verdict: {item.verdict}</span>{!readOnly&&(["confirmed","rejected","unconfirmed"] as const).map(v=><Button key={v} size="sm" variant="outline" disabled={item.verdict===v} onClick={()=>void verdict(item.id,v)}>{v}</Button>)}</div></div>)}
 {!runs.length&&<p className="text-sm text-muted-foreground">No validation runs yet.</p>}</CardContent></Card>
}
