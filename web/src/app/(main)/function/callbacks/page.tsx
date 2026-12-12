"use client";

import * as React from "react";

import Link from "next/link";

import { CopyIcon, PlusIcon, RadioTowerIcon, RefreshCwIcon, Trash2Icon } from "lucide-react";
import { toast } from "sonner";

import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Switch } from "@/components/ui/switch";
import { api, type HuntSettings, type OOBHit, type OOBToken } from "@/lib/api";
import { cn } from "@/lib/utils";

function fmtTime(s?: string): string {
  if (!s) return "";
  const d = new Date(s);
  return Number.isNaN(d.getTime()) ? "" : d.toLocaleString();
}

function copy(text: string) {
  void navigator.clipboard.writeText(text).then(() => toast.success("Copied"));
}

export default function CallbacksPage() {
  const [data, setData] = React.useState<{
    tokens: OOBToken[];
    hits: OOBHit[];
    public_base: string;
    domain: string;
  } | null>(null);
  const [selected, setSelected] = React.useState<string | null>(null);
  const [openHit, setOpenHit] = React.useState<number | null>(null);
  const [label, setLabel] = React.useState("");

  const load = React.useCallback(async () => {
    try {
      setData(await api.callbacks());
    } catch (e) {
      toast.error((e as Error).message);
    }
  }, []);

  React.useEffect(() => {
    void load();
    const t = window.setInterval(() => void load(), 5000);
    return () => window.clearInterval(t);
  }, [load]);

  const base = data?.public_base ?? "";
  const domain = data?.domain ?? "";
  const urlFor = (token: string) => (base ? `${base}/${token}` : domain ? `http://${token}.${domain}/` : token);
  const hits = (data?.hits ?? []).filter((h) => !selected || h.token === selected);
  const tokenLabel = new Map((data?.tokens ?? []).map((t) => [t.token, t]));

  async function create(e: React.FormEvent) {
    e.preventDefault();
    try {
      const r = await api.createCallback(label.trim() || "manual");
      setLabel("");
      copy(urlFor(r.token));
      await load();
      setSelected(r.token);
    } catch (err) {
      toast.error((err as Error).message);
    }
  }

  async function remove(token: string) {
    try {
      await api.deleteCallback(token);
      if (selected === token) setSelected(null);
      await load();
    } catch (err) {
      toast.error((err as Error).message);
    }
  }

  return (
    <div className="flex min-w-0 flex-1 flex-col gap-4">
      <header className="page-header">
        <div>
          <h1 className="page-title">Callbacks</h1>
          <p className="page-description">
            Out-of-band callback URLs that catch blind bugs: blind SSRF, blind XSS, XXE and command injection without
            output. Agents create them with <code className="text-xs">oob_new_url</code> and read hits with{" "}
            <code className="text-xs">oob_check</code>; every hit also lands in the task's activity and your alert
            channels.
          </p>
        </div>
        <Button variant="outline" onClick={() => void load()}>
          <RefreshCwIcon aria-hidden="true" />
          Refresh
        </Button>
      </header>

      <CallbackSettings onSaved={() => void load()} />

      <div className="grid min-w-0 gap-4 lg:grid-cols-[24rem_minmax(0,1fr)]">
        <aside aria-label="Callback URLs" className="flex min-w-0 flex-col gap-2">
          <form onSubmit={create} className="flex gap-2">
            <Input
              value={label}
              onChange={(e) => setLabel(e.target.value)}
              placeholder="Label, e.g. profile avatar url"
              aria-label="New callback label"
            />
            <Button
              type="submit"
              disabled={!base && !domain}
              title={!base && !domain ? "Set a public URL first" : undefined}
            >
              <PlusIcon aria-hidden="true" />
              New
            </Button>
          </form>
          <button
            type="button"
            onClick={() => setSelected(null)}
            aria-pressed={selected === null}
            className={cn(
              "rounded-md px-3 py-2 text-left text-sm hover:bg-accent",
              selected === null && "bg-card font-medium shadow-[inset_3px_0_0_var(--primary)]",
            )}
          >
            All callbacks
          </button>
          {data === null ? (
            <p className="text-sm text-muted-foreground">Loading…</p>
          ) : data.tokens.length === 0 ? (
            <div className="rounded-lg border border-dashed px-4 py-8 text-center text-sm text-muted-foreground">
              No callback URLs yet. Agents create one per injection point when they test for blind bugs.
            </div>
          ) : (
            <ul className="flex flex-col gap-1">
              {data.tokens.map((t) => (
                <li key={t.token}>
                  <div
                    className={cn(
                      "group flex items-center gap-2 rounded-md border border-transparent px-3 py-2 hover:bg-accent",
                      selected === t.token && "border-border bg-card shadow-[inset_3px_0_0_var(--primary)]",
                    )}
                  >
                    <button type="button" className="min-w-0 flex-1 text-left" onClick={() => setSelected(t.token)}>
                      <span className="block truncate font-medium">{t.label || t.token}</span>
                      <span className="mt-0.5 flex items-center gap-2 text-xs text-muted-foreground">
                        <span className="num">{t.token}</span>
                        {t.task_id ? <span>task #{t.task_id}</span> : <span>manual</span>}
                      </span>
                    </button>
                    {t.hits > 0 ? (
                      <Badge className="bg-destructive text-white">
                        {t.hits} hit{t.hits === 1 ? "" : "s"}
                      </Badge>
                    ) : (
                      <span className="text-xs text-muted-foreground">no hits</span>
                    )}
                    <Button
                      size="icon"
                      variant="ghost"
                      className="size-7"
                      aria-label={`Copy URL for ${t.label || t.token}`}
                      onClick={() => copy(urlFor(t.token))}
                    >
                      <CopyIcon aria-hidden="true" />
                    </Button>
                    <Button
                      size="icon"
                      variant="ghost"
                      className="size-7"
                      aria-label={`Delete ${t.label || t.token}`}
                      onClick={() => void remove(t.token)}
                    >
                      <Trash2Icon aria-hidden="true" />
                    </Button>
                  </div>
                </li>
              ))}
            </ul>
          )}
        </aside>

        <section aria-label="Interactions" className="min-w-0 rounded-lg border bg-card">
          <div className="flex items-center gap-2 border-b px-4 py-3">
            <RadioTowerIcon aria-hidden="true" className="size-4 text-primary" />
            <h2 className="text-sm font-semibold">Interactions</h2>
            {selected && <code className="truncate text-xs text-muted-foreground">{urlFor(selected)}</code>}
            <span className="ml-auto text-xs text-muted-foreground">Auto-refreshes every 5 s</span>
          </div>
          {hits.length === 0 ? (
            <p className="px-4 py-10 text-center text-sm text-muted-foreground">
              No interactions yet. A hit means the target made an outbound request to your callback.
            </p>
          ) : (
            <ul className="divide-y">
              {hits.map((h) => {
                const t = tokenLabel.get(h.token);
                const open = openHit === h.id;
                return (
                  <li key={h.id}>
                    <button
                      type="button"
                      aria-expanded={open}
                      onClick={() => setOpenHit(open ? null : h.id)}
                      className="flex w-full items-center gap-3 px-4 py-2.5 text-left text-sm hover:bg-accent"
                    >
                      <Badge variant="outline" className="num">
                        {h.method}
                      </Badge>
                      <span className="min-w-0 flex-1 truncate font-mono text-xs">{h.path}</span>
                      <span className="hidden text-xs text-muted-foreground md:inline">{t?.label}</span>
                      <span className="num text-xs text-muted-foreground">{h.remote_addr}</span>
                      <span className="text-xs text-muted-foreground">{fmtTime(h.created_at)}</span>
                    </button>
                    {open && (
                      <div className="grid gap-3 bg-muted/40 px-4 py-3">
                        <div className="flex flex-wrap gap-x-6 gap-y-1 text-xs">
                          <span>
                            Host: <code>{h.host}</code>
                          </span>
                          <span>
                            Token: <code>{h.token}</code>
                          </span>
                          {t?.task_id ? (
                            <Link
                              className="text-primary hover:underline"
                              href={`/function/tasks/detail?id=${t.task_id}`}
                            >
                              Task #{t.task_id}
                              {t.intent_id ? ` · intent #${t.intent_id}` : ""}
                            </Link>
                          ) : null}
                        </div>
                        <pre className="max-h-64 overflow-auto rounded-md border bg-background p-3 font-mono text-xs whitespace-pre-wrap">
                          {`${h.method} ${h.path}\n${h.headers}${h.body ? `\n${h.body}` : ""}`}
                        </pre>
                      </div>
                    )}
                  </li>
                );
              })}
            </ul>
          )}
        </section>
      </div>
    </div>
  );
}

function CallbackSettings({ onSaved }: { onSaved: () => void }) {
  const [s, setS] = React.useState<HuntSettings | null>(null);
  const [saving, setSaving] = React.useState(false);
  const uid = React.useId();

  React.useEffect(() => {
    api
      .huntSettings()
      .then(setS)
      .catch((e: Error) => toast.error(e.message));
  }, []);

  if (!s) return null;
  const configured = Boolean(s.oob_public_base || s.oob_domain);

  async function save(e: React.FormEvent) {
    e.preventDefault();
    if (!s) return;
    setSaving(true);
    try {
      setS(await api.saveHuntSettings(s));
      toast.success("Saved. A changed listen address applies after a restart.");
      onSaved();
    } catch (err) {
      toast.error((err as Error).message);
    } finally {
      setSaving(false);
    }
  }

  return (
    <form onSubmit={save} className="rounded-lg border bg-card p-4">
      <div className="mb-3 flex flex-wrap items-center gap-2">
        <h2 className="text-sm font-semibold">Callback server</h2>
        {configured ? (
          <Badge variant="secondary">Ready</Badge>
        ) : (
          <Badge className="bg-amber-500/15 text-amber-700 dark:text-amber-300">Needs a public address</Badge>
        )}
        <p className="w-full text-xs text-muted-foreground">
          The server listens on <code>{s.oob_listen}</code> on this machine. Targets must be able to reach it: put the
          public IP and port (or a tunnel URL that forwards to it) below. A wildcard DNS name pointing here is optional
          and lets agents use host-based payloads.
        </p>
      </div>
      <div className="grid gap-3 md:grid-cols-[1fr_1fr_10rem_auto] md:items-end">
        <div className="grid gap-1.5">
          <Label htmlFor={`${uid}-base`}>Public URL</Label>
          <Input
            id={`${uid}-base`}
            value={s.oob_public_base}
            onChange={(e) => setS({ ...s, oob_public_base: e.target.value })}
            placeholder="http://203.0.113.7:8790"
          />
        </div>
        <div className="grid gap-1.5">
          <Label htmlFor={`${uid}-domain`}>Wildcard domain (optional)</Label>
          <Input
            id={`${uid}-domain`}
            value={s.oob_domain}
            onChange={(e) => setS({ ...s, oob_domain: e.target.value })}
            placeholder="oob.example.com"
          />
        </div>
        <div className="grid gap-1.5">
          <Label htmlFor={`${uid}-listen`}>Listen on</Label>
          <Input
            id={`${uid}-listen`}
            value={s.oob_listen}
            onChange={(e) => setS({ ...s, oob_listen: e.target.value })}
            placeholder=":8790"
          />
        </div>
        <Button type="submit" disabled={saving}>
          {saving ? "Saving…" : "Save"}
        </Button>
      </div>
      <div className="mt-3 flex items-center gap-2 border-t pt-3">
        <Switch
          id={`${uid}-alerts`}
          checked={s.operator_alerts}
          onCheckedChange={(v) => {
            const next = { ...s, operator_alerts: v };
            setS(next);
            void api.saveHuntSettings({ operator_alerts: v }).catch((e: Error) => toast.error(e.message));
          }}
        />
        <Label htmlFor={`${uid}-alerts`} className="text-sm font-normal">
          Send operator alerts (callback hits, approvals waiting, budget reached, surface changes) to my{" "}
          <Link href="/system/notify" className="text-primary hover:underline">
            notification channels
          </Link>
        </Label>
      </div>
    </form>
  );
}
