"use client";

import * as React from "react";
import { toast } from "sonner";
import { Card,CardContent,CardHeader,CardTitle } from "@/components/ui/card";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { post } from "@/lib/http";

type SourceEvidence={kind:"file"|"route"|"function"|"infrastructure";name:string;file:string;line:number;detail?:string};
type SourceEdge={from:string;to:string;relation:string;file:string;line:number};
type SourceMap={records:SourceEvidence[];edges:SourceEdge[];files_scanned:number;truncated:boolean};

export function SourceMapPanel({kind}:{kind:"application"|"infrastructure"}){
 const [dir,setDir]=React.useState("");const [map,setMap]=React.useState<SourceMap|null>(null);const [loading,setLoading]=React.useState(false);
 const run=async()=>{setLoading(true);try{setMap(await post<SourceMap>("/workspace/source-map",{dir}))}catch(e){toast.error((e as Error).message)}finally{setLoading(false)}};
 const records=map?.records.filter(r=>kind==="infrastructure"?r.kind==="infrastructure":r.kind==="route"||r.kind==="function")??[];
 const edges=map?.edges.filter(e=>kind==="infrastructure"?["depends_on","uses_image"].includes(e.relation):["imports","handled_by","calls"].includes(e.relation))??[];
 return <Card><CardHeader><CardTitle>Source evidence</CardTitle><p className="text-sm text-muted-foreground">Scan a repository in the workspace for {kind==="application"?"routes and functions":"deployment definitions"}. Each result links to a file and line.</p></CardHeader><CardContent className="space-y-3"><div className="flex gap-2"><Input aria-label="Workspace repository directory" placeholder="Workspace relative repository directory" value={dir} onChange={e=>setDir(e.target.value)}/><Button disabled={!dir.trim()||loading} onClick={()=>void run()}>{loading?"Scanning…":"Scan"}</Button></div>
 {map&&<p className="text-xs text-muted-foreground">{records.length} records and {edges.length} inferred links in {map.files_scanned} files{map.truncated?"; scan truncated at safety limit":""}</p>}
 <div className="max-h-96 overflow-auto space-y-2">{records.map((r,i)=><div key={`${r.file}:${r.line}:${i}`} className="rounded border p-2 text-sm"><div className="font-medium break-all">{r.kind}: {r.name}</div>{r.detail&&<div className="text-xs text-muted-foreground">{r.detail}</div>}<div className="font-mono text-xs text-muted-foreground break-all">{r.file}:{r.line}</div></div>)}</div>
 {edges.length>0&&<div className="space-y-2"><div className="font-medium text-sm">Relationships</div><div className="max-h-96 overflow-auto space-y-2">{edges.map((e,i)=><div key={`${e.file}:${e.line}:${i}`} className="rounded border p-2 text-sm"><div className="break-all">{e.from} <span className="text-muted-foreground">{e.relation.replaceAll("_"," ")}</span> {e.to}</div><div className="font-mono text-xs text-muted-foreground break-all">{e.file}:{e.line}</div></div>)}</div></div>}</CardContent></Card>
}
