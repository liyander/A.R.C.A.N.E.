"use client";

import * as React from "react";

import Link from "next/link";

import { EyeIcon, PlusIcon, RefreshCwIcon, Trash2Icon } from "lucide-react";
import { toast } from "sonner";

import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Switch } from "@/components/ui/switch";
import { api, type SurfaceChange, type SurfaceWatch } from "@/lib/api";

const INTERVALS = [
  { v: 60, l: "Hourly" },
  { v: 360, l: "Every 6 h" },
  { v: 720, l: "Every 12 h" },
  { v: 1440, l: "Daily" },
];

function ago(s?: string): string {
  if (!s) return "never";
  const d = new Date(s).getTime();
  if (Number.isNaN(d)) return "";
  const m = Math.round((Date.now() - d) / 60000);
  if (m < 1) return "just now";
  if (m < 60) return `${m} min ago`;
  const h = Math.round(m / 60);
  if (h < 48) return `${h} h ago`;
  return `${Math.round(h / 24)} d ago`;
}

export default function WatchPage() {
  const [data, setData] = React.useState<{ watches: SurfaceWatch[]; changes: SurfaceChange[] } | null>(null);
  const [url, setUrl] = React.useState("");
  const [label, setLabel] = React.useState("");
  const [interval, setIntervalMin] = React.useState(360);
  const [busy, setBusy] = React.useState<number | "add" | null>(null);
  const uid = React.useId();

  const load = React.useCallback(async () => {
    try {
      setData(await api.watches());
    } catch (e) {
      toast.error((e as Error).message);
    }
  }, []);

  React.useEffect(() => {
    void load();
  }, [load]);

  async function add(e: React.FormEvent) {
    e.preventDefault();
    setBusy("add");
    try {
      const w = await api.saveWatch({ url: url.trim(), label: label.trim(), interval_min: interval });
      setUrl("");
      setLabel("");
      toast.success("Watching. Taking a baseline now…");
      await api.checkWatch(w.id).catch(() => undefined);
      await load();
    } catch (err) {
      toast.error((err as Error).message);
    } finally {
      setBusy(null);
    }
  }

  async function check(w: SurfaceWatch) {
    setBusy(w.id);
    try {
      const r = await api.checkWatch(w.id);
      toast.success(r.change ? r.change.summary : "No change since the last check");
      await load();
    } catch (err) {
      toast.error((err as Error).message);
    } finally {
      setBusy(null);
    }
  }

  async function toggle(w: SurfaceWatch, enabled: boolean) {
    try {
      await api.saveWatch({ url: w.url, label: w.label, interval_min: w.interval_min, enabled }, w.id);
      await load();
    } catch (err) {
      toast.error((err as Error).message);
    }
  }

  async function remove(w: SurfaceWatch) {
    if (!window.confirm(`Stop watching ${w.url}? Its change history is deleted too.`)) return;
    try {
      await api.deleteWatch(w.id);
      await load();
    } catch (err) {
      toast.error((err as Error).message);
    }
  }

  return (
    <div className="flex min-w-0 flex-1 flex-col gap-4">
      <header className="page-header">
        <div>
          <h1 className="page-title">Surface watch</h1>
          <p className="page-description">
            Re-fetch pages, JavaScript bundles, sitemaps or API specs on a schedule and get alerted when new endpoints
            or URLs appear. New code is where fresh bugs are. Agents add watches with{" "}
            <code className="text-xs">watch_url</code>.
          </p>
        </div>
        <Button variant="outline" onClick={() => void load()}>
          <RefreshCwIcon aria-hidden="true" />
          Refresh
        </Button>
      </header>

      <form
        onSubmit={add}
        className="grid gap-3 rounded-lg border bg-card p-4 md:grid-cols-[2fr_1fr_10rem_auto] md:items-end"
      >
        <div className="grid gap-1.5">
          <Label htmlFor={`${uid}-url`}>URL</Label>
          <Input
            id={`${uid}-url`}
            value={url}
            onChange={(e) => setUrl(e.target.value)}
            placeholder="https://app.example.com/ or …/main.js or …/openapi.json"
            required
          />
        </div>
        <div className="grid gap-1.5">
          <Label htmlFor={`${uid}-label`}>Label</Label>
          <Input id={`${uid}-label`} value={label} onChange={(e) => setLabel(e.target.value)} placeholder="Main app" />
        </div>
        <div className="grid gap-1.5">
          <Label htmlFor={`${uid}-int`}>Check</Label>
          <select
            id={`${uid}-int`}
            value={interval}
            onChange={(e) => setIntervalMin(Number(e.target.value))}
            className="h-9 rounded-md border bg-background px-2 text-sm"
          >
            {INTERVALS.map((i) => (
              <option key={i.v} value={i.v}>
                {i.l}
              </option>
            ))}
          </select>
        </div>
        <Button type="submit" disabled={busy === "add" || !url.trim()}>
          <PlusIcon aria-hidden="true" />
          {busy === "add" ? "Adding…" : "Watch"}
        </Button>
      </form>

      <div className="grid min-w-0 gap-4 xl:grid-cols-[minmax(0,1.3fr)_minmax(0,1fr)]">
        <section aria-label="Watched URLs" className="min-w-0 rounded-lg border bg-card">
          <h2 className="border-b px-4 py-3 text-sm font-semibold">Watched URLs</h2>
          {data === null ? (
            <p className="px-4 py-6 text-sm text-muted-foreground">Loading…</p>
          ) : data.watches.length === 0 ? (
            <p className="px-4 py-10 text-center text-sm text-muted-foreground">Nothing watched yet.</p>
          ) : (
            <ul className="divide-y">
              {data.watches.map((w) => (
                <li key={w.id} className="flex items-start gap-3 px-4 py-3">
                  <EyeIcon aria-hidden="true" className="mt-1 size-4 shrink-0 text-muted-foreground" />
                  <div className="min-w-0 flex-1">
                    <div className="flex flex-wrap items-center gap-2">
                      <span className="font-medium">{w.label || w.url}</span>
                      {w.changes > 0 && <Badge variant="secondary">{w.changes} changes</Badge>}
                      {w.last_error && <Badge className="bg-destructive/15 text-destructive">error</Badge>}
                      {w.task_id ? (
                        <Link
                          href={`/function/tasks/detail?id=${w.task_id}`}
                          className="text-xs text-primary hover:underline"
                        >
                          task #{w.task_id}
                        </Link>
                      ) : null}
                    </div>
                    {w.label && <div className="truncate font-mono text-xs text-muted-foreground">{w.url}</div>}
                    <div className="mt-1 text-xs text-muted-foreground">
                      {w.last_status ? `HTTP ${w.last_status} · ` : ""}
                      {w.last_items.length} items tracked · checked {ago(w.last_checked_at)} · every{" "}
                      {w.interval_min >= 60 ? `${Math.round(w.interval_min / 60)} h` : `${w.interval_min} min`} · by{" "}
                      {w.created_by}
                    </div>
                    {w.last_error && <div className="mt-1 text-xs text-destructive">{w.last_error}</div>}
                  </div>
                  <Switch
                    checked={w.enabled}
                    onCheckedChange={(v) => void toggle(w, v)}
                    aria-label={`${w.enabled ? "Pause" : "Resume"} watching ${w.label || w.url}`}
                  />
                  <Button size="sm" variant="outline" disabled={busy === w.id} onClick={() => void check(w)}>
                    {busy === w.id ? "Checking…" : "Check now"}
                  </Button>
                  <Button
                    size="icon"
                    variant="ghost"
                    aria-label={`Delete watch ${w.label || w.url}`}
                    onClick={() => void remove(w)}
                  >
                    <Trash2Icon aria-hidden="true" />
                  </Button>
                </li>
              ))}
            </ul>
          )}
        </section>

        <section aria-label="Changes" className="min-w-0 rounded-lg border bg-card">
          <h2 className="border-b px-4 py-3 text-sm font-semibold">Recent changes</h2>
          {!data || data.changes.length === 0 ? (
            <p className="px-4 py-10 text-center text-sm text-muted-foreground">
              No changes detected yet. The first check of each URL records a baseline.
            </p>
          ) : (
            <ul className="divide-y">
              {data.changes.map((c) => (
                <li key={c.id} className="px-4 py-3">
                  <div className="flex items-baseline gap-2">
                    <span className="min-w-0 flex-1 truncate text-sm font-medium">{c.url}</span>
                    <span className="shrink-0 text-xs text-muted-foreground">{ago(c.created_at)}</span>
                  </div>
                  <ul className="mt-2 grid gap-0.5 font-mono text-xs">
                    {c.added.slice(0, 30).map((a) => (
                      <li key={`+${a}`} className="truncate text-emerald-700 dark:text-emerald-400">
                        + {a}
                      </li>
                    ))}
                    {c.removed.slice(0, 15).map((a) => (
                      <li key={`-${a}`} className="truncate text-muted-foreground line-through">
                        − {a}
                      </li>
                    ))}
                    {c.added.length > 30 && (
                      <li className="text-muted-foreground">…{c.added.length - 30} more added</li>
                    )}
                  </ul>
                </li>
              ))}
            </ul>
          )}
        </section>
      </div>
    </div>
  );
}
