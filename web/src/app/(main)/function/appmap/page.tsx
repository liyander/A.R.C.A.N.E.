"use client";

import * as React from "react";
import Link from "next/link";
import { toast } from "sonner";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import type { Asset } from "@/lib/types";
import { loadAllAssets } from "../_map-data";
import { SourceMapPanel } from "../_source-map";

export default function AppmapPage() {
  const [assets, setAssets] = React.useState<Asset[]>([]);
  const [query, setQuery] = React.useState("");
  const [loading, setLoading] = React.useState(true);
  React.useEffect(() => { loadAllAssets().then(setAssets).catch(e => toast.error((e as Error).message)).finally(() => setLoading(false)); }, []);
  const applications = assets.filter(a => a.type === "app");
  const endpoints = assets.filter(a => a.type === "endpoint" || (a.url && a.method));
  const visible = endpoints.filter(a => `${a.method} ${a.url} ${a.page_title} ${a.technologies?.join(" ")}`.toLowerCase().includes(query.toLowerCase()));
  const groups = Map.groupBy(visible, a => { try { return new URL(a.url ?? "").host; } catch { return "Other endpoints"; } });
  return <div className="flex flex-col gap-5 p-4 lg:p-6">
    <div><h1 className="text-2xl font-semibold">Appmap</h1><p className="text-sm text-muted-foreground">Applications, observed endpoints, methods, parameters, and technologies from the asset graph.</p></div>
    <div className="grid gap-4 sm:grid-cols-2"><Card><CardHeader><CardTitle>Applications and sites</CardTitle></CardHeader><CardContent className="space-y-2 text-sm">{applications.map(a => <div key={a.id} className="rounded border p-2"><div className="font-medium break-all">{a.app_name || a.page_title || a.url || `Asset #${a.id}`}</div><div className="text-muted-foreground">{a.technologies?.join(", ")}</div></div>)}{!applications.length && "No applications recorded"}</CardContent></Card><Card><CardHeader><CardTitle>Coverage</CardTitle></CardHeader><CardContent className="text-sm">{endpoints.length} observed endpoints across {groups.size} hosts. <Link className="underline" href="/function/sast">Open code security for source routes</Link></CardContent></Card></div>
    <SourceMapPanel kind="application" />
    <Input aria-label="Filter endpoints" value={query} onChange={e => setQuery(e.target.value)} placeholder="Filter endpoint, method, or technology…" />
    <p className="text-sm text-muted-foreground">{loading ? "Loading application assets…" : `${visible.length} of ${endpoints.length} endpoints`}</p>
    {Array.from(groups, ([host, items]) => <Card key={host}><CardHeader><CardTitle>{host}</CardTitle></CardHeader><CardContent className="space-y-2">{items.map(a => <div key={a.id} className="rounded border p-3 text-sm"><div className="font-mono break-all"><span className="mr-2 font-semibold">{a.method || "GET"}</span>{a.url}</div>{a.params?.length ? <div className="text-xs text-muted-foreground">Parameters {a.params.map(p => String(p.name ?? p.key ?? "parameter")).join(", ")}</div> : null}{a.auth?.length ? <div className="text-xs text-muted-foreground">Authentication recorded</div> : null}{a.technologies?.length ? <div className="text-xs text-muted-foreground">{a.technologies.join(", ")}</div> : null}</div>)}</CardContent></Card>)}
  </div>;
}
