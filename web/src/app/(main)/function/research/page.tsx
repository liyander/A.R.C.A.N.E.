"use client";

import * as React from "react";

import {
  BinaryIcon,
  ChevronDownIcon,
  ChevronRightIcon,
  Loader2Icon,
  MicroscopeIcon,
  ScanSearchIcon,
  ShieldCheckIcon,
  Trash2Icon,
} from "lucide-react";
import { toast } from "sonner";

import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { api } from "@/lib/api";
import type { BinaryProfile, SecObservation, SecurityAnalysis } from "@/lib/types";
import { cn } from "@/lib/utils";

const severityTone: Record<string, string> = {
  critical: "bg-red-600/15 text-red-600",
  high: "bg-orange-500/15 text-orange-500",
  medium: "bg-amber-500/15 text-amber-600",
  low: "bg-sky-500/15 text-sky-600",
  info: "bg-muted text-muted-foreground",
};

function SevBadge({ s }: { s: string }) {
  return <Badge className={cn("rounded-sm", severityTone[s.toLowerCase()] ?? severityTone.info)}>{s}</Badge>;
}

function MitigationPill({ on, label }: { on: boolean; label: string }) {
  return (
    <span
      className={cn(
        "num rounded-sm border px-1.5 py-0.5 text-[11px]",
        on ? "border-primary/40 text-primary" : "border-destructive/40 text-destructive",
      )}
      title={on ? `${label}: present` : `${label}: missing`}
    >
      {label} {on ? "✓" : "✗"}
    </span>
  );
}

function BinaryCard({ p }: { p: BinaryProfile }) {
  return (
    <div className="rounded-md border p-3">
      <div className="flex items-center gap-2">
        <BinaryIcon className="size-4 text-muted-foreground" />
        <span className="num font-medium text-sm">{p.name}</span>
        <span className="eyebrow">
          {p.format} · {p.arch} · {p.bits}-bit
        </span>
      </div>
      <div className="mt-2 flex flex-wrap gap-1.5">
        <MitigationPill on={p.nx} label="NX" />
        <MitigationPill on={p.pie} label="PIE/ASLR" />
        <MitigationPill on={p.relro === "full"} label={`RELRO:${p.relro}`} />
        <MitigationPill on={p.canary} label="Canary" />
        <MitigationPill on={p.fortify} label="FORTIFY" />
      </div>
    </div>
  );
}

function ObservationRow({ o }: { o: SecObservation }) {
  const [open, setOpen] = React.useState(false);
  return (
    <div className="border-b last:border-b-0">
      <button
        type="button"
        onClick={() => setOpen((v) => !v)}
        className="flex w-full items-center gap-3 px-3 py-2.5 text-left hover:bg-muted/40"
      >
        {open ? <ChevronDownIcon className="size-4 shrink-0" /> : <ChevronRightIcon className="size-4 shrink-0" />}
        <SevBadge s={o.severity} />
        <span className="eyebrow w-14 shrink-0">{o.kind}</span>
        <span className="min-w-0 flex-1 truncate text-sm">{o.title}</span>
        <span className="num hidden shrink-0 text-muted-foreground text-xs sm:block">{o.cwe}</span>
        <span className="num hidden max-w-[32%] shrink-0 truncate text-muted-foreground text-xs md:block">
          {o.file}
          {o.line > 0 ? `:${o.line}` : ""}
        </span>
      </button>
      {open && (
        <div className="space-y-3 bg-muted/20 px-10 py-3 text-sm">
          <p>{o.detail}</p>
          {o.evidence && (
            <pre className="num overflow-x-auto rounded-sm border bg-background p-2 text-xs">{o.evidence}</pre>
          )}
          {o.exploit && (
            <p>
              <span className="eyebrow mr-1">Exploitability</span>
              {o.exploit}
            </p>
          )}
          {o.mitigation && (
            <p className="text-primary">
              <span className="eyebrow mr-1 text-primary">Fix</span>
              {o.mitigation}
            </p>
          )}
        </div>
      )}
    </div>
  );
}

export default function SecurityResearchPage() {
  const [analyses, setAnalyses] = React.useState<SecurityAnalysis[]>([]);
  const [selected, setSelected] = React.useState<SecurityAnalysis | null>(null);
  const [dir, setDir] = React.useState("");
  const [running, setRunning] = React.useState(false);
  const [loading, setLoading] = React.useState(true);

  const refresh = React.useCallback(async () => {
    try {
      const list = await api.secAnalyses();
      setAnalyses(list);
      if (list.length && !selected) {
        setSelected(await api.secAnalysis(list[0].id));
      }
    } catch (e) {
      toast.error(e instanceof Error ? e.message : "Failed to load analyses");
    } finally {
      setLoading(false);
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [selected]);

  React.useEffect(() => {
    void refresh();
  }, [refresh]);

  async function runAnalysis() {
    if (!dir.trim()) {
      toast.error("Enter a workspace path to analyze");
      return;
    }
    setRunning(true);
    try {
      const res = await api.secAnalyze(dir.trim(), { enrich: true });
      toast.success(`Analyzed ${res.files_scanned} files`);
      setSelected(await api.secAnalysis(res.id));
      await refresh();
    } catch (e) {
      toast.error(e instanceof Error ? e.message : "Analysis failed");
    } finally {
      setRunning(false);
    }
  }

  async function open(id: number) {
    setSelected(await api.secAnalysis(id));
  }

  async function remove(id: number) {
    await api.secDelete(id);
    if (selected?.id === id) setSelected(null);
    await refresh();
    toast.success("Analysis deleted");
  }

  const counts = selected?.counts ?? {};

  return (
    <div className="mx-auto w-full max-w-6xl space-y-6 p-4 md:p-6">
      <header className="space-y-1">
        <div className="flex items-center gap-2">
          <MicroscopeIcon className="size-5 text-primary" />
          <h1 className="font-semibold text-xl tracking-tight">Security Research</h1>
        </div>
        <p className="max-w-3xl text-muted-foreground text-sm">
          Analyze source code and reverse-engineer binaries for their security posture: memory-safety weaknesses
          (use-after-free, buffer overflows), injection classes, and binary hardening (NX, PIE/ASLR, RELRO, stack
          canary). Each result explains the risk and how to remediate it. Analysis is read-only — it identifies and
          explains weaknesses, it does not run anything.
        </p>
      </header>

      <Card className="p-4">
        <div className="flex flex-col gap-3 sm:flex-row sm:items-end">
          <div className="flex-1 space-y-1.5">
            <label htmlFor="dir" className="eyebrow">
              Workspace path
            </label>
            <Input
              id="dir"
              value={dir}
              onChange={(e) => setDir(e.target.value)}
              placeholder="e.g. recovered/acme-cms  (a folder in the agent workspace)"
              className="num"
            />
          </div>
          <Button onClick={runAnalysis} disabled={running}>
            {running ? <Loader2Icon className="size-4 animate-spin" /> : <ScanSearchIcon className="size-4" />}
            {running ? "Analyzing…" : "Analyze"}
          </Button>
        </div>
        <p className="mt-2 text-muted-foreground text-xs">
          Point this at source recovered during a task, or at a directory of binaries. Scanning stays within the
          workspace.
        </p>
      </Card>

      {loading ? (
        <div className="flex items-center justify-center py-16 text-muted-foreground">
          <Loader2Icon className="mr-2 size-4 animate-spin" /> Loading…
        </div>
      ) : analyses.length === 0 ? (
        <Card className="reg-marks flex flex-col items-center gap-2 p-10 text-center">
          <ShieldCheckIcon className="size-8 text-muted-foreground" />
          <p className="font-medium text-sm">No analyses yet</p>
          <p className="max-w-md text-muted-foreground text-sm">
            Enter a workspace path above and run an analysis. You will get a ranked list of weaknesses with CWE,
            location and remediation, plus the hardening posture of any binaries found.
          </p>
        </Card>
      ) : (
        <div className="grid gap-6 lg:grid-cols-[260px_1fr]">
          <div className="space-y-1.5">
            <p className="eyebrow mb-1">Runs</p>
            {analyses.map((a) => (
              <button
                key={a.id}
                type="button"
                onClick={() => open(a.id)}
                className={cn(
                  "w-full rounded-md border px-3 py-2 text-left text-sm hover:bg-muted/50",
                  selected?.id === a.id && "border-primary/50 bg-muted/40",
                )}
              >
                <div className="num truncate">{a.target}</div>
                <div className="mt-1 flex items-center gap-1.5 text-muted-foreground text-xs">
                  <span>{a.files_scanned} files</span>
                  {Object.entries(a.counts)
                    .filter(([, n]) => n > 0)
                    .map(([sev, n]) => (
                      <span key={sev} className={cn("rounded-sm px-1", severityTone[sev] ?? "")}>
                        {n} {sev}
                      </span>
                    ))}
                </div>
              </button>
            ))}
          </div>

          {selected && (
            <div className="space-y-5">
              <div className="flex flex-wrap items-center gap-2">
                <h2 className="num font-semibold text-lg">{selected.target}</h2>
                <Button
                  variant="ghost"
                  size="sm"
                  className="ml-auto text-destructive"
                  onClick={() => remove(selected.id)}
                >
                  <Trash2Icon className="size-4" /> Delete
                </Button>
              </div>

              <div className="flex flex-wrap gap-2">
                {(["critical", "high", "medium", "low", "info"] as const).map((sev) => (
                  <div key={sev} className="rounded-md border px-3 py-2">
                    <div className={cn("num font-semibold text-xl", (counts[sev] ?? 0) > 0 && "text-foreground")}>
                      {counts[sev] ?? 0}
                    </div>
                    <div className="eyebrow">{sev}</div>
                  </div>
                ))}
              </div>

              {selected.summary && (
                <Card className="border-primary/30 p-4">
                  <p className="eyebrow mb-1 text-primary">Assessment</p>
                  <p className="whitespace-pre-wrap text-sm leading-relaxed">{selected.summary}</p>
                </Card>
              )}

              {selected.report?.binaries && selected.report.binaries.length > 0 && (
                <div className="space-y-2">
                  <p className="eyebrow">Binary hardening ({selected.report.binaries.length})</p>
                  <div className="grid gap-2 sm:grid-cols-2">
                    {selected.report.binaries.map((p) => (
                      <BinaryCard key={p.name} p={p} />
                    ))}
                  </div>
                </div>
              )}

              <div className="space-y-2">
                <p className="eyebrow">Observations ({selected.report?.observations.length ?? 0})</p>
                <Card className="overflow-hidden p-0">
                  {(selected.report?.observations ?? []).map((o, i) => (
                    <ObservationRow key={`${o.file}-${o.line}-${i}`} o={o} />
                  ))}
                </Card>
              </div>
            </div>
          )}
        </div>
      )}
    </div>
  );
}
