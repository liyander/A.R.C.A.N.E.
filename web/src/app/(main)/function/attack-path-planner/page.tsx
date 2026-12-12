"use client";

import * as React from "react";
import Link from "next/link";
import { toast } from "sonner";
import { Network, Search } from "lucide-react";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { http } from "@/lib/http";
import type { Asset, Finding, FindingsPage } from "@/lib/types";
import { loadAllAssets } from "../_map-data";

type Edge = { from: string; to: string; relation: string };
type Step = { asset: Asset; via: string; findings: Finding[] };

function label(a: Asset) { return a.domain || a.root_domain || a.ip || a.url || a.app_name || a.service_name || `Asset #${a.id}`; }
function host(url?: string) { try { return new URL(url || "").hostname.toLowerCase(); } catch { return ""; } }
function topology(assets: Asset[]): Edge[] {
  const edges: Edge[] = []; const seen = new Set<string>();
  const add = (a: Asset | undefined, b: Asset, relation: string) => { if (!a || a.id===b.id) return; const key=`${a.id}:${b.id}`; if (!seen.has(key)) { seen.add(key); edges.push({ from:String(a.id), to:String(b.id), relation }); } };
  const domains = assets.filter(a => a.type==="root_domain" || a.type==="subdomain");
  const ips = assets.filter(a => a.type==="ip");
  const services = assets.filter(a => a.type==="service");
  const apps = assets.filter(a => a.type==="app");
  for (const a of domains.filter(a => a.type==="subdomain")) add(domains.find(p => p.type==="root_domain" && (a.domain || "").toLowerCase().endsWith(`.${(p.root_domain || p.domain || "").toLowerCase()}`)),a,"contains");
  for (const a of ips) for (const name of a.bound_domains || []) add(domains.find(d => (d.domain || d.root_domain || "").toLowerCase()===name.toLowerCase()),a,"resolves to");
  for (const a of services) { add(ips.find(ip => !!ip.ip && ip.ip===a.ip),a,"runs"); const name=host(a.url) || (a.domain || "").toLowerCase(); if (name) add(domains.find(d => (d.domain || d.root_domain || "").toLowerCase()===name),a,"exposes"); }
  for (const a of apps) add(services.find(s => host(s.url)!=="" && host(s.url)===host(a.url)) || domains.find(d => host(a.url)!=="" && (d.domain || d.root_domain || "").toLowerCase()===host(a.url)),a,"serves");
  for (const a of assets.filter(a => a.type==="endpoint")) add(apps.find(p => host(p.url)!=="" && host(p.url)===host(a.url)) || services.find(p => host(p.url)!=="" && host(p.url)===host(a.url)),a,"has endpoint");
  return edges;
}

function planPaths(assets: Asset[], edges: Edge[], findings: Finding[], from: string, to: string): Step[][] {
  const byID = new Map(assets.map(a => [String(a.id),a]));
  const adjacent = new Map<string,{ id:string; relation:string }[]>();
  for (const edge of edges) { adjacent.set(edge.from,[...(adjacent.get(edge.from)||[]),{id:edge.to,relation:edge.relation}]); adjacent.set(edge.to,[...(adjacent.get(edge.to)||[]),{id:edge.from,relation:`related by ${edge.relation}`}]); }
  const matches = (id: string) => findings.filter(f => f.assets?.some(a => String(a.id)===id) && !["false_positive","duplicate","ignored"].includes(f.status));
  const queue: { ids:string[]; relations:string[] }[] = [{ ids:[from], relations:[""] }]; const routes: Step[][] = [];
  while (queue.length && routes.length < 5) {
    const current = queue.shift()!; const here=current.ids[current.ids.length-1];
    if (here===to) { routes.push(current.ids.map((id,i) => ({ asset:byID.get(id)!, via:current.relations[i], findings:matches(id) }))); continue; }
    if (current.ids.length >= 8) continue;
    for (const next of adjacent.get(here)||[]) if (!current.ids.includes(next.id) && byID.has(next.id)) queue.push({ ids:[...current.ids,next.id], relations:[...current.relations,next.relation] });
    if (queue.length > 30000) break;
  }
  const score = (path: Step[]) => path.reduce((n,step) => n + step.findings.reduce((sum,f) => sum + ({critical:4,high:3,medium:2,low:1}[f.severity] || 0),0),0);
  return routes.sort((a,b) => score(b)-score(a) || a.length-b.length).slice(0,3);
}

export default function AttackPathPlannerPage() {
  const [assets,setAssets] = React.useState<Asset[]>([]); const [findings,setFindings] = React.useState<Finding[]>([]);
  const [loading,setLoading] = React.useState(true); const [query,setQuery] = React.useState(""); const [from,setFrom] = React.useState(""); const [to,setTo] = React.useState("");
  const [paths,setPaths] = React.useState<Step[][]>([]); const [planned,setPlanned] = React.useState(false);
  React.useEffect(() => { (async () => { try { const all=await loadAllAssets();setAssets(all); const collected:Finding[]=[]; for(let page=1;page<=10;page++){ const chunk=await http<FindingsPage>(`/exploration/findings?page=${page}&limit=200`);collected.push(...chunk.items);if(collected.length>=chunk.total)break; }setFindings(collected); } catch(e) { toast.error((e as Error).message); } finally { setLoading(false); } })(); }, []);
  const visible = assets.filter(a => `${label(a)} ${a.type}`.toLowerCase().includes(query.toLowerCase())).slice(0,150);
  const selectedFrom=assets.find(a => String(a.id)===from); const selectedTo=assets.find(a => String(a.id)===to);
  const generate=() => { setPaths(planPaths(assets,topology(assets),findings,from,to));setPlanned(true); };

  return <div className="space-y-5 p-4 lg:p-6">
    <div className="flex flex-wrap items-start justify-between gap-3"><div><h1 className="flex items-center gap-2 text-2xl font-semibold"><Network className="size-5 text-primary"/>Attack path planner</h1><p className="text-sm text-muted-foreground">Trace possible routes through mapped assets and inspect the findings attached to each step.</p></div><Button asChild variant="outline"><Link href="/function/inframap">Open Inframap</Link></Button></div>
    <Card><CardHeader><CardTitle className="text-base">Choose an entry and objective</CardTitle></CardHeader><CardContent className="space-y-3"><div className="relative"><Search className="pointer-events-none absolute left-3 top-1/2 size-4 -translate-y-1/2 text-muted-foreground"/><Input className="pl-9" aria-label="Filter path assets" placeholder="Filter assets" value={query} onChange={e => setQuery(e.target.value)}/></div><div className="grid gap-3 sm:grid-cols-2"><div><label htmlFor="path-from" className="mb-1 block text-sm font-medium">Entry asset</label><select id="path-from" className="h-9 w-full rounded-md border bg-background px-3 text-sm" value={from} onChange={e => { setFrom(e.target.value);setPlanned(false); }}><option value="">Select entry</option>{selectedFrom && !visible.some(a => String(a.id)===from) && <option value={from}>{label(selectedFrom)}</option>}{visible.map(a => <option key={a.id} value={a.id}>{a.type}: {label(a)}</option>)}</select></div><div><label htmlFor="path-to" className="mb-1 block text-sm font-medium">Objective asset</label><select id="path-to" className="h-9 w-full rounded-md border bg-background px-3 text-sm" value={to} onChange={e => { setTo(e.target.value);setPlanned(false); }}><option value="">Select objective</option>{selectedTo && !visible.some(a => String(a.id)===to) && <option value={to}>{label(selectedTo)}</option>}{visible.map(a => <option key={a.id} value={a.id}>{a.type}: {label(a)}</option>)}</select></div></div><Button disabled={loading || !from || !to || from===to} onClick={generate}>{loading ? "Loading map…" : "Plan paths"}</Button><p className="text-xs text-muted-foreground">Structural links are inferred from domains, addresses and URLs. They do not prove network reachability or privilege escalation.</p></CardContent></Card>
    {planned && (paths.length ? <div className="grid gap-4 xl:grid-cols-3">{paths.map((path,index) => <Card key={index}><CardHeader><CardTitle className="text-base">Candidate path {index+1}</CardTitle><p className="text-xs text-muted-foreground">{path.length} assets · {path.reduce((n,s) => n+s.findings.length,0)} linked findings</p></CardHeader><CardContent className="space-y-3">{path.map((step,i) => <div key={step.asset.id} className="relative border-l-2 border-primary/40 pl-4 pb-2"><div className="text-xs text-muted-foreground">{i===0 ? "Entry" : step.via}</div><div className="break-all text-sm font-medium">{label(step.asset)}</div><Badge variant="outline" className="mt-1 capitalize">{step.asset.type.replaceAll("_"," ")}</Badge>{step.findings.map(f => <div key={f.finding_id || f.id} className="mt-2 rounded border p-2 text-xs"><span className="font-medium">{f.name || f.vulnclass}</span><span className="ml-2 text-muted-foreground">{f.severity} · {f.status}</span>{f.finding_id && <Link className="ml-2 text-primary underline" href={`/function/findings/detail?id=${f.finding_id}`}>Evidence</Link>}</div>)}</div>)}</CardContent></Card>)}</div> : <Card><CardContent className="py-8 text-sm text-muted-foreground">No mapped route joins those assets. Add relationships or select another pair.</CardContent></Card>)}
  </div>;
}
