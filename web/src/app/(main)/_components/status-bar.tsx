"use client";

import Link from "next/link";
import * as React from "react";

import { api } from "@/lib/api";
import type { Stats } from "@/lib/types";
import { cn } from "@/lib/utils";
import { startVisiblePolling } from "@/lib/visible-polling";

const ENGINE_LABEL: Record<Stats["engine_mode"], string> = {
  exploring: "Engine exploring",
  paused: "Engine paused",
  stalled: "Engine stalled",
  idle: "Engine idle",
};

const ENGINE_DOT: Record<Stats["engine_mode"], string> = {
  exploring: "bg-emerald-500",
  paused: "bg-amber-500",
  stalled: "bg-red-500",
  idle: "bg-muted-foreground/60",
};

// StatusBar is the IDE-style strip at the bottom of every page: backend
// reachability, engine state, model and rules readiness, and waiting approvals.
export function StatusBar() {
  const [online, setOnline] = React.useState<boolean | null>(null);
  const [version, setVersion] = React.useState("");
  const [stats, setStats] = React.useState<Stats | null>(null);
  const [pending, setPending] = React.useState(0);

  React.useEffect(() => {
    let live = true;
    const stop = startVisiblePolling(async () => {
      const [health, nextStats, approvals] = await Promise.allSettled([
        api.health(),
        api.stats(),
        api.interceptPending(),
      ]);
      if (!live) return;
      setOnline(health.status === "fulfilled" && health.value.ok);
      if (health.status === "fulfilled") setVersion(health.value.version);
      if (nextStats.status === "fulfilled") setStats(nextStats.value);
      if (approvals.status === "fulfilled") setPending(approvals.value.length);
    }, 15000);
    return () => {
      live = false;
      stop();
    };
  }, []);

  return (
    <footer
      className="sticky bottom-0 z-30 mt-auto flex min-h-7 flex-wrap items-center gap-x-4 gap-y-0.5 border-t bg-sidebar px-3 py-1 text-[13px] text-sidebar-foreground/75 sm:px-5 lg:px-6"
    >
      <span className="inline-flex items-center gap-1.5">
        <span
          aria-hidden="true"
          className={cn(
            "size-1.5 rounded-full",
            online === null ? "bg-muted-foreground/50" : online ? "bg-emerald-500" : "bg-red-500",
          )}
        />
        {online === null ? "Connecting…" : online ? "Backend connected" : "Backend unreachable"}
      </span>
      {stats && (
        <>
          <span className="inline-flex items-center gap-1.5">
            <span aria-hidden="true" className={cn("size-1.5 rounded-full", ENGINE_DOT[stats.engine_mode])} />
            {ENGINE_LABEL[stats.engine_mode]}
            {stats.active_task?.name ? <span className="text-sidebar-foreground/55">· {stats.active_task.name}</span> : null}
          </span>
          <Link href="/system/llm" className="hover:text-sidebar-foreground hover:underline">
            {stats.llm_configured ? "Model ready" : "No model configured"}
          </Link>
          <Link href="/function/engagement-rules" className="hidden hover:text-sidebar-foreground hover:underline sm:inline">
            Engagement rules {stats.roe_enabled ? "on" : "off"}
          </Link>
          <span className="hidden num sm:inline">{stats.assets} assets</span>
        </>
      )}
      {pending > 0 && (
        <Link
          href="/system/intercept/approvals"
          className="inline-flex items-center gap-1.5 font-medium text-amber-700 hover:underline dark:text-amber-400"
        >
          {pending} {pending === 1 ? "approval" : "approvals"} waiting
        </Link>
      )}
      {version && (
        <span className="ml-auto num text-sidebar-foreground/55">
          {/^\d/.test(version) ? `v${version}` : version}
        </span>
      )}
    </footer>
  );
}
