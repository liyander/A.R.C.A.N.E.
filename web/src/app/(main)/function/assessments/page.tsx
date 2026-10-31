"use client";

import * as React from "react";

import { CameraIcon, CopyIcon, GitCompareIcon, Loader2Icon, Trash2Icon } from "lucide-react";
import { toast } from "sonner";

import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { api } from "@/lib/api";
import type { AssessDiff, AssessItem, AssessSnapshot } from "@/lib/types";
import { cn } from "@/lib/utils";

const severityTone: Record<string, string> = {
  critical: "bg-red-600/15 text-red-600",
  high: "bg-orange-500/15 text-orange-500",
  medium: "bg-amber-500/15 text-amber-600",
  low: "bg-sky-500/15 text-sky-600",
};

function ItemList({ title, items, tone }: { title: string; items: AssessItem[]; tone: string }) {
  return (
    <Card className="gap-0 overflow-hidden p-0">
      <div className={cn("flex items-center justify-between border-b px-3 py-2", tone)}>
        <span className="eyebrow text-inherit">{title}</span>
        <span className="num font-semibold text-sm">{items.length}</span>
      </div>
      {items.length === 0 ? (
        <p className="px-3 py-4 text-muted-foreground text-sm">None.</p>
      ) : (
        items.map((it) => (
          <div key={it.key} className="flex items-center gap-2 border-b px-3 py-2 text-sm last:border-b-0">
            <Badge className={cn("rounded-sm", severityTone[it.severity?.toLowerCase()] ?? "bg-muted")}>
              {it.severity || "—"}
            </Badge>
            <span className="eyebrow w-12 shrink-0">{it.kind === "static" ? "code" : "runtime"}</span>
            <span className="min-w-0 flex-1 truncate" title={it.title}>
              {it.title}
            </span>
          </div>
        ))
      )}
    </Card>
  );
}

function CISnippet({ task }: { task: string }) {
  const origin = typeof window === "undefined" ? "https://arcane.example" : window.location.origin;
  const snippet = [
    "# Fail the pipeline when an exploit-confirmed static finding of high severity or above appears.",
    `curl -sf -X POST "${origin}/api/ci/gate?task_id=${task || "<task-id>"}&fail_on=high&only_confirmed=1&correlate=1" \\`,
    '  -H "Authorization: Bearer $ARCANE_TOKEN" \\',
    "  --data-binary @results.sarif | tee gate.json",
    "jq -e '.pass' gate.json > /dev/null",
  ].join("\n");
  return (
    <Card className="gap-2 p-4">
      <div className="flex items-center justify-between">
        <p className="eyebrow">CI gate</p>
        <Button
          size="sm"
          variant="ghost"
          onClick={() => navigator.clipboard.writeText(snippet).then(() => toast.success("Copied"))}
        >
          <CopyIcon className="size-4" /> Copy
        </Button>
      </div>
      <p className="text-muted-foreground text-sm">
        Post your scanner's SARIF from CI. The gate imports it, optionally correlates it with runtime findings, and
        returns <code className="num">{"{pass: true|false}"}</code>. Options: <code className="num">fail_on</code>{" "}
        (critical/high/medium/low), <code className="num">only_confirmed=1</code>,{" "}
        <code className="num">only_new=1&amp;baseline=&lt;snapshot&gt;</code>.
      </p>
      <pre className="num overflow-x-auto rounded-sm border bg-muted/30 p-3 text-xs leading-relaxed">{snippet}</pre>
    </Card>
  );
}

export default function AssessmentsPage() {
  const [snapshots, setSnapshots] = React.useState<AssessSnapshot[]>([]);
  const [task, setTask] = React.useState("");
  const [label, setLabel] = React.useState("");
  const [busy, setBusy] = React.useState(false);
  const [from, setFrom] = React.useState<number | null>(null);
  const [to, setTo] = React.useState<number | null>(null);
  const [diff, setDiff] = React.useState<AssessDiff | null>(null);

  const load = React.useCallback(async (t: string) => {
    try {
      setSnapshots(await api.assessSnapshots(t || undefined));
    } catch (e) {
      toast.error((e as Error).message);
    }
  }, []);

  React.useEffect(() => {
    void load("");
  }, [load]);

  async function capture() {
    setBusy(true);
    try {
      const s = await api.createSnapshot(task || undefined, label.trim() || new Date().toLocaleDateString());
      toast.success(`Snapshot captured: ${s.total} open findings`);
      setLabel("");
      await load(task);
    } catch (e) {
      toast.error((e as Error).message);
    } finally {
      setBusy(false);
    }
  }

  async function compare(f: number, t: number | null) {
    setFrom(f);
    setTo(t);
    try {
      setDiff(await api.assessDiff(f, t ?? undefined));
    } catch (e) {
      toast.error((e as Error).message);
    }
  }

  async function remove(id: number) {
    await api.deleteSnapshot(id);
    if (from === id) setDiff(null);
    await load(task);
  }

  return (
    <div className="mx-auto w-full max-w-6xl space-y-6 p-4 md:p-6">
      <header className="space-y-1">
        <div className="flex items-center gap-2">
          <GitCompareIcon className="size-5 text-primary" />
          <h1 className="font-semibold text-xl tracking-tight">Continuous Assessment</h1>
        </div>
        <p className="max-w-3xl text-muted-foreground text-sm">
          Capture a snapshot of a task's open findings after each run, then compare: what is new, what was fixed, what
          is still open. Findings are matched across runs by class, name and affected assets, so a re-test lines up with
          the original.
        </p>
      </header>

      <Card className="gap-3 p-4">
        <p className="eyebrow">Capture snapshot</p>
        <div className="flex flex-wrap gap-2">
          <Input
            value={task}
            onChange={(e) => setTask(e.target.value)}
            onBlur={() => load(task)}
            placeholder="Task id (blank = all)"
            className="num w-44"
            aria-label="Task id"
          />
          <Input
            value={label}
            onChange={(e) => setLabel(e.target.value)}
            placeholder="Label, e.g. After sprint 12 fixes"
            className="w-72"
            aria-label="Snapshot label"
            onKeyDown={(e) => e.key === "Enter" && capture()}
          />
          <Button onClick={capture} disabled={busy}>
            {busy ? <Loader2Icon className="size-4 animate-spin" /> : <CameraIcon className="size-4" />} Capture
          </Button>
        </div>
      </Card>

      <div className="grid gap-6 lg:grid-cols-[320px_1fr]">
        <div className="space-y-1.5">
          <p className="eyebrow mb-1">Snapshots ({snapshots.length})</p>
          {snapshots.length === 0 && (
            <p className="text-muted-foreground text-sm">No snapshots yet. Capture one after a task run.</p>
          )}
          {snapshots.map((s) => (
            <div
              key={s.id}
              className={cn("rounded-md border px-3 py-2 text-sm", from === s.id && "border-primary/50 bg-muted/40")}
            >
              <div className="flex items-center gap-2">
                <span className="min-w-0 flex-1 truncate font-medium">{s.label || `Snapshot #${s.id}`}</span>
                <button
                  type="button"
                  onClick={() => remove(s.id)}
                  className="text-muted-foreground hover:text-destructive"
                  aria-label={`Delete ${s.label || `snapshot ${s.id}`}`}
                >
                  <Trash2Icon className="size-3.5" />
                </button>
              </div>
              <div className="mt-0.5 text-muted-foreground text-xs">
                {new Date(s.created_at).toLocaleString()} · <span className="num">{s.total}</span> open
                {s.task_id ? ` · task #${s.task_id}` : ""}
              </div>
              <div className="mt-1.5 flex flex-wrap gap-1.5">
                <Button size="sm" variant="outline" className="h-7" onClick={() => compare(s.id, null)}>
                  vs. now
                </Button>
                {snapshots
                  .filter((o) => o.id > s.id)
                  .slice(-1)
                  .map((o) => (
                    <Button key={o.id} size="sm" variant="ghost" className="h-7" onClick={() => compare(s.id, o.id)}>
                      vs. next
                    </Button>
                  ))}
              </div>
            </div>
          ))}
        </div>

        <div className="min-w-0 space-y-4">
          {diff ? (
            <>
              <p className="text-muted-foreground text-sm">
                Snapshot <span className="num">#{diff.from}</span> →{" "}
                {to ? (
                  <>
                    snapshot <span className="num">#{diff.to}</span>
                  </>
                ) : (
                  "current state"
                )}
              </p>
              <div className="grid gap-3 md:grid-cols-3">
                <ItemList title="New" items={diff.diff.new} tone="text-red-600" />
                <ItemList title="Fixed" items={diff.diff.fixed} tone="text-primary" />
                <ItemList title="Still open" items={diff.diff.unchanged} tone="text-muted-foreground" />
              </div>
            </>
          ) : (
            <Card className="reg-marks p-10 text-center text-muted-foreground text-sm">
              Pick a snapshot and compare it with the current state or the next snapshot.
            </Card>
          )}
          <CISnippet task={task} />
        </div>
      </div>
    </div>
  );
}
