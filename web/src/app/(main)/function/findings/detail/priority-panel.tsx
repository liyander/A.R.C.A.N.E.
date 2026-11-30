"use client";

import * as React from "react";
import { toast } from "sonner";
import { Card,CardContent,CardHeader,CardTitle } from "@/components/ui/card";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { http,post } from "@/lib/http";

type Priority={finding_id:number;cve_id:string;exposure:"unknown"|"internal"|"internet";reproducibility:"unconfirmed"|"manual"|"automated";kev:boolean|null;epss:number|null;signals_at:string|null;score:number;reasons:string[]};
export function PriorityPanel({findingId,contextTaskId,readOnly}:{findingId:string;contextTaskId?:string;readOnly?:boolean}){
 const suffix=contextTaskId?`?context_task=${encodeURIComponent(contextTaskId)}`:"";const path=`/exploration/findings/${findingId}/priority${suffix}`;
 const [value,setValue]=React.useState<Priority|null>(null);const [busy,setBusy]=React.useState(false);
 React.useEffect(()=>{http<Priority>(path).then(setValue).catch(e=>toast.error((e as Error).message))},[path]);
 const save=async()=>{if(!value)return;setBusy(true);try{setValue(await http<Priority>(path,{method:"PUT",body:JSON.stringify({cve_id:value.cve_id,exposure:value.exposure,reproducibility:value.reproducibility})}));toast.success("Priority context saved")}catch(e){toast.error((e as Error).message)}finally{setBusy(false)}};
 const refresh=async()=>{setBusy(true);try{setValue(await post<Priority>(`/exploration/findings/${findingId}/priority/refresh${suffix}`));toast.success("Threat signals updated")}catch(e){toast.error((e as Error).message)}finally{setBusy(false)}};
 if(!value)return <p className="text-sm text-muted-foreground">Loading priority…</p>;
 return <Card><CardHeader><CardTitle>Contextual priority · {value.score}/100</CardTitle><p className="text-sm text-muted-foreground">Severity, exposure, reproducibility, CISA KEV, and FIRST EPSS contribute to this review score.</p></CardHeader><CardContent className="space-y-4"><div className="grid gap-3 sm:grid-cols-3"><div><Label>CVE ID</Label><Input value={value.cve_id} readOnly={readOnly} placeholder="CVE-YYYY-NNNN" onChange={e=>setValue({...value,cve_id:e.target.value})}/></div><div><Label>Exposure</Label><select className="w-full rounded border bg-background p-2" value={value.exposure} disabled={readOnly} onChange={e=>setValue({...value,exposure:e.target.value as Priority["exposure"]})}><option value="unknown">Unknown</option><option value="internal">Internal</option><option value="internet">Internet</option></select></div><div><Label>Reproducibility</Label><select className="w-full rounded border bg-background p-2" value={value.reproducibility} disabled={readOnly} onChange={e=>setValue({...value,reproducibility:e.target.value as Priority["reproducibility"]})}><option value="unconfirmed">Unconfirmed</option><option value="manual">Manual</option><option value="automated">Automated</option></select></div></div>
 <div className="flex gap-2">{!readOnly&&<Button disabled={busy} onClick={()=>void save()}>Save context</Button>}{!readOnly&&<Button variant="outline" disabled={busy||!value.cve_id} onClick={()=>void refresh()}>Refresh KEV and EPSS</Button>}</div>
 <div className="text-sm">{value.reasons.join(" · ")}</div><p className="text-xs text-muted-foreground">KEV: {value.kev===null?"not checked":value.kev?"listed":"not listed"} · EPSS: {value.epss===null?"unavailable":value.epss.toFixed(4)}{value.signals_at?` · Checked ${new Date(value.signals_at).toLocaleString()}`:""}</p><p className="text-xs text-muted-foreground">Score = severity (10–40) + exposure (0–20) + reproducibility (0–20) + KEV (25) + EPSS (0–15), capped at 100. <a className="underline" href="https://www.cisa.gov/known-exploited-vulnerabilities-catalog">CISA KEV</a> · <a className="underline" href="https://www.first.org/epss/">FIRST EPSS</a></p></CardContent></Card>
}
