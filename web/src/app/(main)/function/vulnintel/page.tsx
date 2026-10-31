"use client";

import * as React from "react";

import { CloudDownloadIcon, FolderSearchIcon, Loader2Icon, RadarIcon, UploadIcon } from "lucide-react";
import { toast } from "sonner";

import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { api } from "@/lib/api";
import type { VulnFeedStatus, VulnMatch, VulnPriority, VulnScanResult } from "@/lib/types";
import { cn } from "@/lib/utils";

const PRIORITY: Record<VulnPriority, { label: string; tone: string }> = {
  act_now: { label: "Act now", tone: "bg-red-600/15 text-red-600" },
  high: { label: "High", tone: "bg-orange-500/15 text-orange-500" },
  medium: { label: "Medium", tone: "bg-amber-500/15 text-amber-600" },
  low: { label: "Low", tone: "bg-sky-500/15 text-sky-600" },
};

const FEEDS: { feed: VulnFeedStatus["feed"]; title: string; about: string; accept: string }[] = [
  {
    feed: "osv",
    title: "OSV advisories",
    about: "Affected packages and version ranges (osv.dev).",
    accept: ".json,.zip",
  },
  { feed: "kev", title: "CISA KEV", about: "Vulnerabilities known to be exploited in the wild.", accept: ".json" },
  { feed: "epss", title: "EPSS scores", about: "Probability of exploitation in the next 30 days.", accept: ".csv,.gz" },
];

function ago(iso: string): string {
  if (!iso) return "never";
  const d = (Date.now() - new Date(iso).getTime()) / 86_400_000;
  if (d < 1) return "today";
  if (d < 2) return "yesterday";
  return `${Math.floor(d)} days ago`;
}

function FeedCard({ s, meta, onDone }: { s?: VulnFeedStatus; meta: (typeof FEEDS)[number]; onDone: () => void }) {
  const [busy, setBusy] = React.useState(false);
  const [eco, setEco] = React.useState("npm");
  const fileRef = React.useRef<HTMLInputElement>(null);
  const stale = !s?.updated || Date.now() - new Date(s.updated).getTime() > 7 * 86_400_000;

  async function run(fn: () => Promise<{ imported: number }>) {
    setBusy(true);
    try {
      const r = await fn();
      toast.success(`${meta.title}: imported ${r.imported.toLocaleString()} records`);
      onDone();
    } catch (e) {
      toast.error((e as Error).message);
    } finally {
      setBusy(false);
    }
  }

  return (
    <Card className="gap-3 p-4">
      <div className="flex items-start justify-between gap-2">
        <div>
          <p className="font-medium text-sm">{meta.title}</p>
          <p className="text-muted-foreground text-xs">{meta.about}</p>
        </div>
        <span className={cn("eyebrow shrink-0", stale && "text-amber-600")} title={s?.updated}>
          {ago(s?.updated ?? "")}
        </span>
      </div>
      <div className="num font-semibold text-xl">{(s?.count ?? 0).toLocaleString()}</div>
      <div className="flex flex-wrap items-center gap-2">
        {meta.feed === "osv" && (
          <Input
            value={eco}
            onChange={(e) => setEco(e.target.value)}
            className="num h-8 w-24"
            aria-label="OSV ecosystem"
            title="Ecosystem to download: npm, PyPI, Go, Maven, crates.io, …"
          />
        )}
        <Button
          size="sm"
          variant="outline"
          disabled={busy}
          onClick={() => run(() => api.vulnFetchFeed(meta.feed, meta.feed === "osv" ? { ecosystem: eco } : {}))}
          title="Download the latest public feed on the server"
        >
          {busy ? <Loader2Icon className="size-4 animate-spin" /> : <CloudDownloadIcon className="size-4" />} Update
        </Button>
        <Button
          size="sm"
          variant="ghost"
          disabled={busy}
          onClick={() => fileRef.current?.click()}
          title="Import a file you downloaded"
        >
          <UploadIcon className="size-4" /> Import file
        </Button>
        <input
          ref={fileRef}
          type="file"
          accept={meta.accept}
          className="hidden"
          onChange={(e) => {
            const f = e.target.files?.[0];
            e.target.value = "";
            if (f) void run(() => api.vulnImportFeed(meta.feed, f));
          }}
        />
      </div>
    </Card>
  );
}

function MatchRow({ m }: { m: VulnMatch }) {
  const p = PRIORITY[m.priority];
  return (
    <TableRow>
      <TableCell>
        <Badge className={cn("rounded-sm", p.tone)}>{p.label}</Badge>
      </TableCell>
      <TableCell>
        <div className="num text-sm">
          {m.component.name} <span className="text-muted-foreground">{m.component.version}</span>
        </div>
        {m.component.source && <div className="num text-muted-foreground text-xs">{m.component.source}</div>}
      </TableCell>
      <TableCell className="min-w-72 max-w-md whitespace-normal">
        <div className="num text-xs">{m.advisory.cves[0] ?? m.advisory.id}</div>
        <div className="truncate text-sm" title={m.advisory.summary}>
          {m.advisory.summary || "—"}
        </div>
        <div className="mt-0.5 text-muted-foreground text-xs">{m.reasons.join(" · ")}</div>
      </TableCell>
      <TableCell className="num text-right text-sm">{m.epss != null ? `${(m.epss * 100).toFixed(1)}%` : "—"}</TableCell>
      <TableCell className="num text-right text-sm">{m.advisory.cvss || "—"}</TableCell>
      <TableCell className="num text-sm">{m.fixed_in || <span className="text-muted-foreground">none</span>}</TableCell>
    </TableRow>
  );
}

export default function VulnIntelPage() {
  const [feeds, setFeeds] = React.useState<VulnFeedStatus[]>([]);
  const [dir, setDir] = React.useState("");
  const [manual, setManual] = React.useState("");
  const [busy, setBusy] = React.useState(false);
  const [result, setResult] = React.useState<VulnScanResult | null>(null);

  const loadStatus = React.useCallback(async () => {
    try {
      setFeeds((await api.vulnStatus()).feeds);
    } catch (e) {
      toast.error(`Failed to load feed status: ${(e as Error).message}`);
    }
  }, []);

  React.useEffect(() => {
    void loadStatus();
  }, [loadStatus]);

  async function scan() {
    if (!dir.trim()) return toast.error("Enter a workspace path that contains dependency manifests");
    setBusy(true);
    try {
      const r = await api.vulnScan(dir.trim());
      setResult(r);
      toast.success(`${r.components?.length ?? 0} components, ${r.matches.length} known vulnerabilities`);
    } catch (e) {
      toast.error((e as Error).message);
    } finally {
      setBusy(false);
    }
  }

  async function checkManual() {
    const components = manual
      .split("\n")
      .map((l) => l.trim())
      .filter(Boolean)
      .map((l) => {
        const at = l.lastIndexOf("@");
        const [name, version] = at > 0 ? [l.slice(0, at), l.slice(at + 1)] : l.split(/\s+/);
        return { name: name ?? "", version: version ?? "" };
      })
      .filter((c) => c.name && c.version);
    if (components.length === 0) return toast.error("Enter one component per line, e.g. lodash@4.17.20");
    setBusy(true);
    try {
      setResult(await api.vulnMatch(components));
    } catch (e) {
      toast.error((e as Error).message);
    } finally {
      setBusy(false);
    }
  }

  const empty = feeds.every((f) => f.count === 0);

  return (
    <div className="mx-auto w-full max-w-6xl space-y-6 p-4 md:p-6">
      <header className="space-y-1">
        <div className="flex items-center gap-2">
          <RadarIcon className="size-5 text-primary" />
          <h1 className="font-semibold text-xl tracking-tight">Vulnerability Intelligence</h1>
        </div>
        <p className="max-w-3xl text-muted-foreground text-sm">
          Match the software a target runs to known vulnerabilities, then rank them by real-world risk: anything in CISA
          KEV (exploited in the wild) first, then by EPSS exploitation probability, then by CVSS. Use it to decide what
          to patch or verify first.
        </p>
      </header>

      <div className="grid gap-3 md:grid-cols-3">
        {FEEDS.map((meta) => (
          <FeedCard key={meta.feed} meta={meta} s={feeds.find((f) => f.feed === meta.feed)} onDone={loadStatus} />
        ))}
      </div>
      {empty && (
        <p className="text-muted-foreground text-sm">
          Start by updating the three feeds above (or importing files on an offline server). OSV is per ecosystem:
          update it once for each one your targets use.
        </p>
      )}

      <div className="grid gap-3 md:grid-cols-2">
        <Card className="gap-2 p-4">
          <label htmlFor="vi-dir" className="eyebrow">
            Scan a workspace
          </label>
          <div className="flex gap-2">
            <Input
              id="vi-dir"
              value={dir}
              onChange={(e) => setDir(e.target.value)}
              placeholder="recovered/acme-cms"
              className="num"
              onKeyDown={(e) => e.key === "Enter" && scan()}
            />
            <Button onClick={scan} disabled={busy}>
              {busy ? <Loader2Icon className="size-4 animate-spin" /> : <FolderSearchIcon className="size-4" />} Scan
            </Button>
          </div>
          <p className="text-muted-foreground text-xs">
            Reads package-lock.json, package.json (exact versions), requirements.txt (pinned) and go.mod.
          </p>
        </Card>
        <Card className="gap-2 p-4">
          <label htmlFor="vi-manual" className="eyebrow">
            Check components by hand
          </label>
          <textarea
            id="vi-manual"
            value={manual}
            onChange={(e) => setManual(e.target.value)}
            rows={3}
            placeholder={"lodash@4.17.20\ndjango 3.2.1"}
            className="num w-full rounded-md border bg-transparent px-3 py-2 text-sm outline-none focus-visible:ring-2 focus-visible:ring-ring/50"
          />
          <div className="flex justify-end">
            <Button variant="outline" onClick={checkManual} disabled={busy}>
              Check
            </Button>
          </div>
        </Card>
      </div>

      {result && (
        <div className="space-y-3">
          <div className="flex flex-wrap gap-2">
            {(Object.keys(PRIORITY) as VulnPriority[]).map((k) => (
              <div key={k} className="rounded-md border px-3 py-2">
                <div className="num font-semibold text-xl">{result.summary[k] ?? 0}</div>
                <div className="eyebrow">{PRIORITY[k].label}</div>
              </div>
            ))}
            {result.components && (
              <div className="rounded-md border px-3 py-2">
                <div className="num font-semibold text-xl">{result.components.length}</div>
                <div className="eyebrow">Components</div>
              </div>
            )}
          </div>
          {result.matches.length === 0 ? (
            <Card className="reg-marks p-8 text-center text-muted-foreground text-sm">
              No known vulnerabilities for these components in the imported feeds.
            </Card>
          ) : (
            <Card className="overflow-hidden p-0">
              <Table>
                <TableHeader>
                  <TableRow>
                    <TableHead>Priority</TableHead>
                    <TableHead>Component</TableHead>
                    <TableHead>Vulnerability</TableHead>
                    <TableHead className="text-right">EPSS</TableHead>
                    <TableHead className="text-right">CVSS</TableHead>
                    <TableHead>Fixed in</TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {result.matches.map((m) => (
                    <MatchRow key={`${m.advisory.id}-${m.component.name}-${m.component.version}`} m={m} />
                  ))}
                </TableBody>
              </Table>
            </Card>
          )}
        </div>
      )}
    </div>
  );
}
