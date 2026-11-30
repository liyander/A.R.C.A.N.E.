"use client";

import * as React from "react";
import Link from "next/link";
import { toast } from "sonner";
import { Network, Search, X } from "lucide-react";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { MapScene, type MapLink, type MapNode } from "@/components/map-scene";
import type { Asset } from "@/lib/types";
import { loadAllAssets } from "../_map-data";

function assetLabel(asset: Asset) {
  if (asset.type === "endpoint") {
    try { const url = new URL(asset.url ?? ""); return `${asset.method || "GET"} ${url.pathname}${url.search}`; }
    catch { return `${asset.method || "GET"} ${asset.url || "endpoint"}`; }
  }
  return asset.domain || asset.root_domain || asset.ip || asset.service_name || asset.app_name || asset.url || `Asset #${asset.id}`;
}

function hostname(url?: string) {
  if (!url) return "";
  try { return new URL(url).hostname.toLowerCase(); } catch { return ""; }
}

function assetLinks(assets: Asset[]): MapLink[] {
  const links: MapLink[] = [];
  const seen = new Set<string>();
  const add = (from: Asset, to: Asset, relation: string) => {
    if (from.id === to.id) return;
    const key = `${from.id}:${to.id}:${relation}`;
    if (!seen.has(key)) { seen.add(key); links.push({ from: String(from.id), to: String(to.id), relation }); }
  };
  const domains = assets.filter(a => a.type === "root_domain" || a.type === "subdomain");
  const ips = assets.filter(a => a.type === "ip");
  const services = assets.filter(a => a.type === "service");
  const apps = assets.filter(a => a.type === "app");
  const endpoints = assets.filter(a => a.type === "endpoint");
  for (const child of domains.filter(a => a.type === "subdomain")) {
    const name = (child.domain || "").toLowerCase();
    for (const root of domains.filter(a => a.type === "root_domain")) {
      const base = (root.root_domain || root.domain || "").toLowerCase();
      if (base && name.endsWith(`.${base}`)) add(root, child, "has subdomain");
    }
  }
  for (const ip of ips) for (const name of ip.bound_domains ?? []) {
    const domain = domains.find(a => (a.domain || a.root_domain || "").toLowerCase() === name.toLowerCase());
    if (domain) add(domain, ip, "resolves to");
  }
  for (const service of services) {
    const ip = ips.find(a => a.ip && a.ip === service.ip);
    if (ip) add(ip, service, "runs");
    const host = hostname(service.url) || (service.domain || "").toLowerCase();
    const domain = domains.find(a => (a.domain || a.root_domain || "").toLowerCase() === host);
    if (domain) add(domain, service, "exposes");
  }
  for (const app of apps) {
    const host = hostname(app.url);
    const parent = services.find(s => hostname(s.url) === host && host) || domains.find(d => (d.domain || d.root_domain || "").toLowerCase() === host && host);
    if (parent) add(parent, app, "serves");
  }
  for (const endpoint of endpoints) {
    const host = hostname(endpoint.url);
    if (!host) continue;
    const parent = apps.find(a => hostname(a.url) === host) || services.find(s => hostname(s.url) === host) || domains.find(d => (d.domain || d.root_domain || "").toLowerCase() === host);
    if (parent) add(parent, endpoint, "has endpoint");
  }
  return links;
}

export default function InframapPage() {
  const [assets, setAssets] = React.useState<Asset[]>([]);
  const [query, setQuery] = React.useState("");
  const [selectedId, setSelectedId] = React.useState<string | null>(null);
  const [loading, setLoading] = React.useState(true);
  React.useEffect(() => { loadAllAssets().then(setAssets).catch(e => toast.error((e as Error).message)).finally(() => setLoading(false)); }, []);
  const visible = React.useMemo(() => assets.filter(a => `${assetLabel(a)} ${a.type} ${a.url || ""} ${a.technologies?.join(" ") || ""}`.toLowerCase().includes(query.toLowerCase())), [assets, query]);
  const nodes = React.useMemo<MapNode[]>(() => visible.map(a => ({ id: String(a.id), label: assetLabel(a), type: a.type, detail: a.url || a.ip || a.domain })), [visible]);
  const links = React.useMemo(() => assetLinks(visible), [visible]);
  const selected = assets.find(a => String(a.id) === selectedId);
  const counts = React.useMemo(() => Object.entries(Object.groupBy(assets, a => a.type)).map(([type, list]) => [type, list?.length ?? 0] as const), [assets]);

  return <div className="flex flex-col gap-5 p-4 lg:p-6">
    <div className="flex flex-wrap items-start justify-between gap-3">
      <div><div className="flex items-center gap-2"><Network className="size-5 text-primary"/><h1 className="text-2xl font-semibold">Inframap</h1></div><p className="mt-1 text-sm text-muted-foreground">An interactive map of observed domains, hosts, services, applications, and endpoints.</p></div>
      <Button asChild variant="outline" size="sm"><Link href="/function/assets">Open asset library</Link></Button>
    </div>
    <div className="flex flex-wrap gap-2">{counts.map(([type, count]) => <Badge variant="outline" key={type} className="capitalize">{type.replaceAll("_", " ")} · {count}</Badge>)}</div>
    <div className="relative max-w-md"><Search className="pointer-events-none absolute left-3 top-1/2 size-4 -translate-y-1/2 text-muted-foreground"/><Input className="pl-9" aria-label="Filter infrastructure" value={query} onChange={e => setQuery(e.target.value)} placeholder="Search hosts, services, endpoints…"/></div>
    <div className="grid gap-4 xl:grid-cols-[minmax(0,1fr)_300px]">
      <div className="min-w-0"><MapScene variant="infra" nodes={nodes} links={links} onSelect={setSelectedId}/><p className="mt-2 text-xs text-muted-foreground">{loading ? "Loading assets…" : `${visible.length} visible assets · ${links.length} observed or inferred links`} · Drag to orbit, scroll to zoom, click a node to inspect.</p></div>
      <Card className="min-w-0"><CardHeader className="flex-row items-center justify-between"><CardTitle className="text-base">{selected ? "Asset details" : "Objects"}</CardTitle>{selected && <Button variant="ghost" size="icon" aria-label="Clear selection" onClick={() => setSelectedId(null)}><X className="size-4"/></Button>}</CardHeader><CardContent className="space-y-3">
        {selected ? <div className="space-y-3 text-sm"><Badge variant="secondary" className="capitalize">{selected.type.replaceAll("_", " ")}</Badge><div className="break-all font-medium">{assetLabel(selected)}</div>{selected.url && <div className="break-all text-muted-foreground">{selected.url}</div>}{selected.ip && <div>IP: <span className="font-mono">{selected.ip}</span></div>}{selected.port && <div>Port: {selected.port}</div>}{selected.technologies?.length ? <div>Technologies: {selected.technologies.join(", ")}</div> : null}{selected.open_ports?.length ? <div>Open ports: {selected.open_ports.map(p => p.port).join(", ")}</div> : null}<div className="text-xs text-muted-foreground">Last seen {selected.last_seen ? new Date(selected.last_seen).toLocaleString() : "unknown"}</div></div> : <div className="max-h-[57vh] space-y-1 overflow-auto">{visible.slice(0, 300).map(a => <button key={a.id} type="button" onClick={() => setSelectedId(String(a.id))} className="flex w-full items-start gap-2 rounded px-2 py-1.5 text-left text-sm hover:bg-muted"><span className="shrink-0 text-xs capitalize text-muted-foreground">{a.type.replaceAll("_", " ")}</span><span className="min-w-0 truncate">{assetLabel(a)}</span></button>)}{!loading && !visible.length && <p className="text-sm text-muted-foreground">No matching assets. Add assets or clear the search.</p>}</div>}
      </CardContent></Card>
    </div>
  </div>;
}
