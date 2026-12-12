"use client";

import * as React from "react";

import { toast } from "sonner";

import { Button } from "@/components/ui/button";
import { Textarea } from "@/components/ui/textarea";
import { api } from "@/lib/api";
import type { Activity, Edge, TaskNode } from "@/lib/types";
import { cn } from "@/lib/utils";
import { startVisiblePolling } from "@/lib/visible-polling";

// Text fields the agents write into each node's JSON payload, in order of preference.
const SUMMARY_FIELDS: Partial<Record<TaskNode["type"], string[]>> = {
  goal: ["text"],
  intent: ["summary"],
  fact: ["summary"],
  finding: ["name", "summary"],
  hint: ["text", "summary"],
};

function nodeText(n: TaskNode): string {
  const raw = n.payload ?? "";
  for (const field of SUMMARY_FIELDS[n.type] ?? []) {
    try {
      const value = (JSON.parse(raw) as Record<string, unknown>)[field];
      if (typeof value === "string" && value.trim()) return value.trim();
    } catch {
      return raw;
    }
  }
  return raw;
}

const STATE_TONE: Record<string, string> = {
  running: "text-primary",
  open: "text-muted-foreground",
  done: "text-emerald-600 dark:text-emerald-400",
  met: "text-emerald-600 dark:text-emerald-400",
  confirmed: "text-emerald-600 dark:text-emerald-400",
  blocked: "text-red-600 dark:text-red-400",
  exhausted: "text-amber-700 dark:text-amber-400",
  paused: "text-amber-700 dark:text-amber-400",
  stopped: "text-muted-foreground",
  abandoned: "text-muted-foreground",
  dismissed: "text-muted-foreground",
};

const STATE_BORDER: Record<string, string> = {
  running: "border-primary/50",
  blocked: "border-red-500/40",
};

const INTENT_ORDER: Record<string, number> = { running: 0, blocked: 1, open: 2, paused: 3, exhausted: 4, done: 5, stopped: 6 };

function fmtClock(ts: string) {
  const d = new Date(ts);
  return Number.isNaN(d.getTime()) ? "" : d.toLocaleTimeString("en-GB", { hour12: false });
}

// RunTab is the default view of a task: what the agents are pursuing (goal → intent → what each intent
// yielded) beside the live activity stream, with a box to message the task's main agent.
export function RunTab({ taskId, onOpenSessions }: { taskId: string; onOpenSessions: () => void }) {
  const [nodes, setNodes] = React.useState<TaskNode[]>([]);
  const [edges, setEdges] = React.useState<Edge[]>([]);
  const [graphLoaded, setGraphLoaded] = React.useState(false);
  const [activity, setActivity] = React.useState<Activity[]>([]);
  const [message, setMessage] = React.useState("");
  const [sending, setSending] = React.useState(false);
  const [showDone, setShowDone] = React.useState(false);

  React.useEffect(() => {
    let live = true;
    const stopGraph = startVisiblePolling(async () => {
      const g = await api.explorationGraph(taskId);
      if (!live) return;
      setNodes(g.nodes ?? []);
      setEdges(g.edges ?? []);
      setGraphLoaded(true);
    }, 10000);
    const stopActivity = startVisiblePolling(async () => {
      const rows = await api.activity(taskId, { limit: 40 });
      if (live) setActivity(rows.items.filter((a) => a.kind !== "usage").sort((a, b) => b.seq - a.seq));
    }, 4000);
    return () => {
      live = false;
      stopGraph();
      stopActivity();
    };
  }, [taskId]);

  const byId = React.useMemo(() => new Map(nodes.map((n) => [n.id, n])), [nodes]);
  const goals = nodes.filter((n) => n.type === "goal");
  const intents = React.useMemo(
    () =>
      nodes
        .filter((n) => n.type === "intent" && n.state !== "deleted")
        .sort((a, b) => (INTENT_ORDER[a.state] ?? 9) - (INTENT_ORDER[b.state] ?? 9) || b.ts.localeCompare(a.ts)),
    [nodes],
  );
  const yields = React.useMemo(() => {
    const m = new Map<string, TaskNode[]>();
    for (const e of edges) {
      if (e.rel !== "yields") continue;
      const dst = byId.get(e.dst);
      if (!dst) continue;
      m.set(e.src, [...(m.get(e.src) ?? []), dst]);
    }
    return m;
  }, [edges, byId]);
  const provenBy = React.useMemo(() => {
    const m = new Map<string, TaskNode[]>();
    for (const e of edges) {
      if (e.rel !== "proves") continue;
      const src = byId.get(e.src);
      if (src) m.set(e.dst, [...(m.get(e.dst) ?? []), src]);
    }
    return m;
  }, [edges, byId]);

  const counts = {
    intents: intents.length,
    facts: nodes.filter((n) => n.type === "fact" && n.state !== "origin").length,
    findings: nodes.filter((n) => n.type === "finding").length,
  };
  const settled = new Set(["done", "stopped", "exhausted"]);
  const visibleIntents = showDone ? intents : intents.filter((n) => !settled.has(n.state));
  const hiddenCount = intents.length - visibleIntents.length;

  async function send(event: React.FormEvent) {
    event.preventDefault();
    const text = message.trim();
    if (!text || sending) return;
    setSending(true);
    try {
      await api.chat(text, taskId);
      setMessage("");
      toast.success("Sent to the main agent");
    } catch (e) {
      toast.error(`Send failed: ${(e as Error).message}`);
    } finally {
      setSending(false);
    }
  }

  return (
    <div className="grid min-w-0 items-start gap-6 xl:grid-cols-[minmax(0,1fr)_26rem]">
      <section aria-labelledby="lineage-title" className="min-w-0">
        <div className="mb-2.5 flex flex-wrap items-baseline gap-x-3 gap-y-1">
          <h2 id="lineage-title" className="text-[14px] font-semibold">
            Lineage
          </h2>
          <span className="text-xs text-muted-foreground">goal → intents → facts and findings</span>
          <span className="num ml-auto text-xs text-muted-foreground">
            {counts.intents} intents · {counts.facts} facts · {counts.findings} findings
          </span>
        </div>

        {!graphLoaded ? (
          <p className="text-sm text-muted-foreground">Loading the exploration graph…</p>
        ) : goals.length === 0 && intents.length === 0 ? (
          <p className="rounded-lg border border-dashed px-4 py-4 text-sm text-muted-foreground">
            The planner has not set goals yet. They appear here once the first planning round finishes.
          </p>
        ) : (
          <div className="rounded-lg border bg-card p-4">
            <ul className="flex flex-col gap-2">
              {goals.map((g) => (
                <li key={g.id} className="flex flex-wrap items-baseline gap-x-2.5 gap-y-1">
                  <span className="num rounded-[3px] bg-foreground/85 px-1.5 text-[12px] font-medium text-background">
                    GOAL
                  </span>
                  <span className="min-w-0 flex-1 font-semibold">{nodeText(g)}</span>
                  <span className={cn("text-xs", STATE_TONE[g.state])}>{g.state}</span>
                  {(provenBy.get(g.id) ?? []).map((f) => (
                    <span key={f.id} className="w-full pl-12 text-xs text-muted-foreground">
                      proven by <span className="font-medium text-foreground">{nodeText(f)}</span>
                    </span>
                  ))}
                </li>
              ))}
            </ul>

            {intents.length > 0 && (
              <ul className="mt-3 ml-1.5 flex flex-col gap-2 border-l pl-4">
                {visibleIntents.map((n) => {
                  const kids = yields.get(n.id) ?? [];
                  return (
                    <li key={n.id} className="relative">
                      <span aria-hidden="true" className="absolute top-4 -left-4 h-px w-3 bg-border" />
                      <div className={cn("rounded-md border bg-background/60 px-3 py-2", STATE_BORDER[n.state])}>
                        <div className="flex flex-wrap items-baseline gap-x-2 gap-y-0.5">
                          <span className="num text-xs text-muted-foreground">#{n.id}</span>
                          <span className="min-w-0 flex-1 font-medium">{nodeText(n)}</span>
                          <span className={cn("text-xs", STATE_TONE[n.state])}>{n.state}</span>
                        </div>
                        {kids.length > 0 && (
                          <ul className="mt-1.5 flex flex-col gap-1 border-l pl-3">
                            {kids.slice(0, 6).map((k) => (
                              <li key={k.id} className="flex gap-2 text-xs">
                                <span
                                  className={cn(
                                    "num w-14 shrink-0",
                                    k.type === "finding" ? "text-orange-600 dark:text-orange-400" : "text-primary",
                                  )}
                                >
                                  {k.type}
                                </span>
                                <span className="min-w-0 text-foreground/85">{nodeText(k)}</span>
                              </li>
                            ))}
                            {kids.length > 6 && (
                              <li className="text-xs text-muted-foreground">{kids.length - 6} more</li>
                            )}
                          </ul>
                        )}
                      </div>
                    </li>
                  );
                })}
              </ul>
            )}
            {hiddenCount > 0 || showDone ? (
              <button
                type="button"
                onClick={() => setShowDone(!showDone)}
                className="mt-3 text-xs font-medium text-primary hover:underline"
              >
                {showDone ? "Hide settled intents" : `Show ${hiddenCount} settled intents`}
              </button>
            ) : null}
          </div>
        )}
      </section>

      <aside aria-labelledby="feed-title" className="flex min-w-0 flex-col rounded-lg border bg-card xl:sticky xl:top-28">
        <div className="flex items-center gap-2 border-b px-4 py-2.5">
          <h2 id="feed-title" className="text-[14px] font-semibold">
            Live activity
          </h2>
          <button
            type="button"
            onClick={onOpenSessions}
            className="ml-auto text-xs font-medium text-primary hover:underline"
          >
            Full transcripts
          </button>
        </div>
        <ol className="max-h-[52vh] min-h-40 divide-y overflow-y-auto">
          {activity.length === 0 ? (
            <li className="px-4 py-4 text-sm text-muted-foreground">No activity recorded for this task yet.</li>
          ) : (
            activity.map((a) => (
              <li key={a.seq} className="px-4 py-2 text-xs">
                <div className="flex items-baseline gap-2">
                  <span className="num text-muted-foreground">{fmtClock(a.ts)}</span>
                  <span className="num font-medium">{a.worker}</span>
                  <span className={cn("num truncate", a.is_error ? "text-red-600 dark:text-red-400" : "text-primary")}>
                    {a.tool ?? a.kind}
                  </span>
                  {a.is_error && <span className="ml-auto text-red-600 dark:text-red-400">failed</span>}
                </div>
                {a.summary && <div className="mt-0.5 line-clamp-2 text-foreground/80">{a.summary}</div>}
              </li>
            ))
          )}
        </ol>
        <form onSubmit={send} className="flex flex-col gap-2 border-t p-3">
          <label htmlFor={`run-message-${taskId}`} className="text-xs text-muted-foreground">
            Message the main agent
          </label>
          <Textarea
            id={`run-message-${taskId}`}
            rows={2}
            value={message}
            onChange={(e) => setMessage(e.target.value)}
            onKeyDown={(e) => {
              if (e.key === "Enter" && !e.shiftKey) {
                e.preventDefault();
                e.currentTarget.form?.requestSubmit();
              }
            }}
            placeholder="Give a hint, ask why, or redirect the work…"
            className="min-h-0 resize-none"
          />
          <div className="flex items-center gap-2">
            <span className="text-xs text-muted-foreground">Enter to send · Shift+Enter for a new line</span>
            <Button type="submit" size="sm" className="ml-auto" disabled={!message.trim() || sending}>
              {sending ? "Sending…" : "Send"}
            </Button>
          </div>
        </form>
      </aside>
    </div>
  );
}
