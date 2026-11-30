"use client";

import * as React from "react";
import { toast } from "sonner";
import { ExternalLink, FileCode2, Search, X } from "lucide-react";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { MapScene, type MapLink, type MapNode } from "@/components/map-scene";
import { post } from "@/lib/http";

type SourceEvidence = { kind: "file" | "route" | "function" | "infrastructure"; name: string; file: string; line: number; detail?: string; size_bytes?: number; lines_of_code?: number };
type SourceEdge = { from: string; to: string; relation: string; file: string; line: number };
type Scan = { records: SourceEvidence[]; edges: SourceEdge[]; files_scanned: number; truncated: boolean };

function fileType(file: string, routeCount: number) {
  if (routeCount) return "route";
  const extension = file.split(".").pop()?.toLowerCase();
  if (["ts", "tsx", "js", "jsx", "mjs", "cjs", "py", "go", "java", "kt", "php", "rb", "cs", "rs", "c", "cpp", "h"].includes(extension || "")) return "code";
  if (["yaml", "yml", "json", "toml", "tf", "sql", "xml", "sh"].includes(extension || "")) return "config";
  if (["md", "txt"].includes(extension || "")) return "docs";
  return "other";
}

function resolveImport(from: string, target: string, paths: Set<string>) {
  if (!target.startsWith(".")) return "";
  const stack = from.split("/").slice(0, -1);
  for (const part of target.split("/")) {
    if (part === "..") stack.pop();
    else if (part !== "." && part) stack.push(part);
  }
  const base = stack.join("/");
  const candidates = [base, ...[".ts", ".tsx", ".js", ".jsx", ".py", ".go", ".json"].map(ext => base + ext), ...["index.ts", "index.tsx", "index.js", "index.jsx"].map(name => `${base}/${name}`)];
  return candidates.find(path => paths.has(path)) || "";
}

export default function SourceMapPage() {
  const [dir, setDir] = React.useState("@project");
  const [scan, setScan] = React.useState<Scan | null>(null);
  const [query, setQuery] = React.useState("");
  const [selectedId, setSelectedId] = React.useState<string | null>(null);
  const [loading, setLoading] = React.useState(false);
  React.useEffect(() => {
    setLoading(true);
    post<Scan>("/workspace/source-map", { dir: "@project" }).then(setScan).catch(() => setDir(".")).finally(() => setLoading(false));
  }, []);
  const run = async () => {
    setLoading(true);
    try { const result = await post<Scan>("/workspace/source-map", { dir }); setScan(result); setSelectedId(null); }
    catch (error) { toast.error((error as Error).message); }
    finally { setLoading(false); }
  };
  const files = React.useMemo(() => scan?.records.filter(r => r.kind === "file") ?? [], [scan]);
  const routes = React.useMemo(() => scan?.records.filter(r => r.kind === "route") ?? [], [scan]);
  const functions = React.useMemo(() => scan?.records.filter(r => r.kind === "function") ?? [], [scan]);
  const routeCounts = React.useMemo(() => { const result = new Map<string, number>(); for (const route of routes) result.set(route.file, (result.get(route.file) || 0) + 1); return result; }, [routes]);
  const visible = React.useMemo(() => files.filter(file => file.file.toLowerCase().includes(query.toLowerCase())), [files, query]);
  const nodes = React.useMemo<MapNode[]>(() => visible.map(file => ({ id: file.file, label: file.name, type: fileType(file.file, routeCounts.get(file.file) || 0), size: file.size_bytes || 0, lines: file.lines_of_code || 0, routes: routeCounts.get(file.file) || 0 })), [visible, routeCounts]);
  const links = React.useMemo<MapLink[]>(() => {
    const paths = new Set(visible.map(file => file.file));
    return (scan?.edges ?? []).filter(e => e.relation === "imports").map(e => ({ from: e.from, to: resolveImport(e.from, e.to, paths), relation: e.relation })).filter(e => e.to && paths.has(e.from));
  }, [scan, visible]);
  const selected = files.find(file => file.file === selectedId);
  const totalLines = files.reduce((sum, file) => sum + (file.lines_of_code || 0), 0);
  const relatedRoutes = routes.filter(route => route.file === selectedId);
  const relatedFunctions = functions.filter(fn => fn.file === selectedId);
  const relatedImports = scan?.edges.filter(edge => edge.file === selectedId && edge.relation === "imports") ?? [];

  return <div className="flex flex-col gap-5 p-4 lg:p-6">
    <div className="flex flex-wrap items-start justify-between gap-3"><div className="flex items-center gap-2"><FileCode2 className="size-5 text-primary"/><div><h1 className="text-2xl font-semibold">Source map</h1><p className="text-sm text-muted-foreground">Explore a repository as a file landscape. Tower height shows lines of code, footprint shows file size, and bridges show detected imports.</p></div></div><a href="https://github.com/liyander/A.R.C.A.N.E." target="_blank" rel="noopener noreferrer" className="inline-flex items-center gap-1.5 rounded-md border px-3 py-1.5 text-xs font-medium text-muted-foreground transition-colors hover:bg-muted hover:text-foreground focus-visible:outline-2 focus-visible:outline-ring" aria-label="Open A.R.C.A.N.E. source repository on GitHub">GitHub source<ExternalLink aria-hidden="true" className="size-3.5"/></a></div>
    <Card><CardContent className="flex flex-wrap items-end gap-3 pt-4"><div className="min-w-64 flex-1"><label className="mb-1 block text-xs font-medium" htmlFor="source-dir">Repository directory</label><Input id="source-dir" value={dir} onChange={e => setDir(e.target.value)} placeholder="@project or a workspace-relative directory"/></div><Button disabled={!dir.trim() || loading} onClick={() => void run()}>{loading ? "Scanning…" : "Build source map"}</Button></CardContent></Card>
    {scan ? <>
      <div className="flex flex-wrap gap-2"><Badge variant="outline">{files.length} files</Badge><Badge variant="outline">{totalLines.toLocaleString()} lines</Badge><Badge variant="outline">{routes.length} routes</Badge><Badge variant="outline">{links.length} import bridges</Badge>{scan.truncated && <Badge variant="secondary">Scan limit reached</Badge>}</div>
      <div className="relative max-w-md"><Search className="pointer-events-none absolute left-3 top-1/2 size-4 -translate-y-1/2 text-muted-foreground"/><Input className="pl-9" aria-label="Filter source files" value={query} onChange={e => setQuery(e.target.value)} placeholder="Filter paths and files…"/></div>
      <div className="grid gap-4 xl:grid-cols-[minmax(0,1fr)_300px]">
        <div className="min-w-0"><MapScene variant="source" nodes={nodes} links={links} onSelect={setSelectedId}/><p className="mt-2 text-xs text-muted-foreground">Source relationships are inferred from static patterns. Dynamic imports and generated routes may be absent.</p></div>
        <Card className="min-w-0"><CardHeader className="flex-row items-center justify-between"><CardTitle className="text-base">{selected ? "File details" : "Files"}</CardTitle>{selected && <Button variant="ghost" size="icon" aria-label="Clear selection" onClick={() => setSelectedId(null)}><X className="size-4"/></Button>}</CardHeader><CardContent>
          {selected ? <div className="space-y-3 text-sm"><div className="break-all font-mono text-xs">{selected.file}</div><div className="flex gap-2"><Badge variant="secondary">{selected.lines_of_code || 0} lines</Badge><Badge variant="secondary">{(selected.size_bytes || 0).toLocaleString()} bytes</Badge></div>{relatedRoutes.length > 0 && <section><div className="font-medium">Routes</div><div className="max-h-32 overflow-auto text-xs">{relatedRoutes.map((route, i) => <div key={i} className="break-all py-1">{route.name} · line {route.line}</div>)}</div></section>}{relatedFunctions.length > 0 && <section><div className="font-medium">Functions</div><div className="max-h-32 overflow-auto text-xs">{relatedFunctions.map((fn, i) => <div key={i} className="break-all py-1">{fn.name} · line {fn.line}</div>)}</div></section>}{relatedImports.length > 0 && <section><div className="font-medium">Imports</div><div className="max-h-32 overflow-auto text-xs">{relatedImports.map((edge, i) => <div key={i} className="break-all py-1">{edge.to} · line {edge.line}</div>)}</div></section>}</div> : <div className="max-h-[57vh] space-y-1 overflow-auto">{visible.slice(0, 350).map(file => <button key={file.file} type="button" onClick={() => setSelectedId(file.file)} className="flex w-full items-center justify-between gap-2 rounded px-2 py-1.5 text-left text-xs hover:bg-muted"><span className="min-w-0 truncate font-mono">{file.file}</span><span className="shrink-0 text-muted-foreground">{file.lines_of_code || 0}</span></button>)}{visible.length === 0 && <p className="text-sm text-muted-foreground">No matching source files.</p>}</div>}
        </CardContent></Card>
      </div>
    </> : <Card><CardHeader><CardTitle className="text-base">No source map yet</CardTitle></CardHeader><CardContent className="text-sm text-muted-foreground">Enter a repository folder in the workspace and build the map to inspect its files, routes, functions, and imports.</CardContent></Card>}
  </div>;
}
