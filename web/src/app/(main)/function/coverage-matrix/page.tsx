"use client";

import * as React from "react";
import { toast } from "sonner";
import { Card,CardContent,CardHeader,CardTitle } from "@/components/ui/card";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Textarea } from "@/components/ui/textarea";
import { http } from "@/lib/http";

type Requirement={req_id:string;req_description:string;chapter_name:string;section_name:string;L:string};
type Coverage={task_id:number;requirement_id:string;target:string;status:string;evidence:string};
const statuses=["untested","testing","passed","failed","not_applicable"];
export default function CoverageMatrix(){
 const [taskId,setTaskId]=React.useState("");const [catalog,setCatalog]=React.useState<Requirement[]>([]);const [coverage,setCoverage]=React.useState<Coverage[]>([]);const [query,setQuery]=React.useState("");const [editing,setEditing]=React.useState<string|null>(null);const [target,setTarget]=React.useState("");const [status,setStatus]=React.useState("testing");const [evidence,setEvidence]=React.useState("");
 React.useEffect(()=>{http<{requirements:Requirement[]}>("/asvs/catalog").then(v=>setCatalog(v.requirements)).catch(e=>toast.error((e as Error).message))},[]);
 const load=React.useCallback(async()=>{if(!/^\d+$/.test(taskId))return;try{setCoverage(await http<Coverage[]>(`/tasks/${taskId}/asvs`))}catch(e){toast.error((e as Error).message)}},[taskId]);
 const save=async(req:string)=>{try{await http(`/tasks/${taskId}/asvs`,{method:"PUT",body:JSON.stringify({requirement_id:req,target,status,evidence})});await load();setEditing(null)}catch(e){toast.error((e as Error).message)}};
 const visible=catalog.filter(r=>`${r.req_id} ${r.req_description} ${r.chapter_name} ${r.section_name}`.toLowerCase().includes(query.toLowerCase()));
 return <div className="flex flex-col gap-4 p-4 lg:p-6"><div><h1 className="text-2xl font-semibold">Testing coverage matrix</h1><p className="text-sm text-muted-foreground">Track testing against <a className="underline" href="https://github.com/OWASP/ASVS/releases/tag/v5.0.0">OWASP ASVS 5.0.0</a>. A pass or fail requires evidence.</p></div>
 <div className="flex gap-2"><Input aria-label="Task ID" placeholder="Task ID" value={taskId} onChange={e=>setTaskId(e.target.value)}/><Button onClick={()=>void load()} disabled={!/^\d+$/.test(taskId)}>Load task</Button></div>
 <Input aria-label="Filter requirements" placeholder="Filter requirements" value={query} onChange={e=>setQuery(e.target.value)}/>
 <p className="text-sm text-muted-foreground">{coverage.filter(c=>c.status==="passed").length} passed, {coverage.filter(c=>c.status==="failed").length} failed, {coverage.filter(c=>c.status==="testing").length} in testing; {catalog.length} requirements in catalog.</p>
 <div className="space-y-2">{visible.map(r=>{const entries=coverage.filter(c=>c.requirement_id===r.req_id);return <Card key={r.req_id}><CardHeader className="pb-2"><CardTitle className="text-sm">{r.req_id} · {r.chapter_name} / {r.section_name} · Level {r.L}</CardTitle></CardHeader><CardContent className="space-y-2 text-sm"><p>{r.req_description}</p>{entries.map((c,i)=><p key={i} className="text-muted-foreground">{c.target||"All targets"}: {c.status}{c.evidence?` — ${c.evidence}`:""}</p>)}
 {editing===r.req_id?<div className="space-y-2"><Input placeholder="Target endpoint or component (optional)" value={target} onChange={e=>setTarget(e.target.value)}/><select aria-label="Assessment status" className="rounded border bg-background p-2" value={status} onChange={e=>setStatus(e.target.value)}>{statuses.map(s=><option key={s} value={s}>{s}</option>)}</select><Textarea placeholder="Evidence, request, finding ID, or test note" value={evidence} onChange={e=>setEvidence(e.target.value)}/><Button disabled={!/^\d+$/.test(taskId)} onClick={()=>void save(r.req_id)}>Save assessment</Button></div>:<Button variant="outline" size="sm" disabled={!/^\d+$/.test(taskId)} onClick={()=>{setEditing(r.req_id);setTarget("");setStatus("testing");setEvidence("")}}>Assess</Button>}</CardContent></Card>})}</div></div>
}
