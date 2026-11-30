"use client";

import * as React from "react";
import { toast } from "sonner";
import { Card,CardContent,CardHeader,CardTitle } from "@/components/ui/card";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Textarea } from "@/components/ui/textarea";
import { http } from "@/lib/http";

type Policy={task_id:number;allowed_targets:string[];excluded_targets:string[];allowed_tools:string[];starts_at:string|null;ends_at:string|null};
const lines=(s:string)=>s.split("\n").map(x=>x.trim()).filter(Boolean);
const dateInput=(s:string|null)=>s?new Date(s).toISOString().slice(0,16):"";
export default function EngagementRules(){
 const [taskId,setTaskId]=React.useState("");const [policy,setPolicy]=React.useState<Policy|null>(null);const [allowed,setAllowed]=React.useState("");const [excluded,setExcluded]=React.useState("");const [tools,setTools]=React.useState("");const [start,setStart]=React.useState("");const [end,setEnd]=React.useState("");const [saving,setSaving]=React.useState(false);
 const load=async()=>{try{const p=await http<Policy>(`/tasks/${taskId}/engagement-policy`);setPolicy(p);setAllowed(p.allowed_targets.join("\n"));setExcluded(p.excluded_targets.join("\n"));setTools(p.allowed_tools.join("\n"));setStart(dateInput(p.starts_at));setEnd(dateInput(p.ends_at))}catch(e){toast.error((e as Error).message)}};
 const save=async()=>{setSaving(true);try{const p=await http<Policy>(`/tasks/${taskId}/engagement-policy`,{method:"PUT",body:JSON.stringify({allowed_targets:lines(allowed),excluded_targets:lines(excluded),allowed_tools:lines(tools),starts_at:start?new Date(start).toISOString():null,ends_at:end?new Date(end).toISOString():null})});setPolicy(p);toast.success("Engagement rules saved")}catch(e){toast.error((e as Error).message)}finally{setSaving(false)}};
 return <div className="flex flex-col gap-4 p-4 lg:p-6"><div><h1 className="text-2xl font-semibold">Engagement rules</h1><p className="text-sm text-muted-foreground">Task rules are checked before tool execution. Empty lists mean unrestricted. Target restrictions require an explicit target in each call and disable shell execution.</p></div>
 <div className="flex gap-2"><Input aria-label="Task ID" placeholder="Task ID" value={taskId} onChange={e=>setTaskId(e.target.value)}/><Button disabled={!/^\d+$/.test(taskId)} onClick={()=>void load()}>Load task</Button></div>
 {policy&&<Card><CardHeader><CardTitle>Rules for task #{policy.task_id}</CardTitle></CardHeader><CardContent className="space-y-4"><div><Label>Allowed targets, one per line</Label><Textarea className="min-h-28 font-mono" value={allowed} onChange={e=>setAllowed(e.target.value)} placeholder="example.com"/></div><div><Label>Excluded targets, one per line</Label><Textarea className="min-h-28 font-mono" value={excluded} onChange={e=>setExcluded(e.target.value)} placeholder="admin.example.com"/></div><div><Label>Permitted tool names, one per line</Label><Textarea className="min-h-28 font-mono" value={tools} onChange={e=>setTools(e.target.value)} placeholder="Leave empty to allow all tools"/></div><div className="grid gap-3 sm:grid-cols-2"><div><Label>Start (local time)</Label><Input type="datetime-local" value={start} onChange={e=>setStart(e.target.value)}/></div><div><Label>End (local time)</Label><Input type="datetime-local" value={end} onChange={e=>setEnd(e.target.value)}/></div></div><Button disabled={saving} onClick={()=>void save()}>{saving?"Saving…":"Save rules"}</Button></CardContent></Card>}</div>
}
