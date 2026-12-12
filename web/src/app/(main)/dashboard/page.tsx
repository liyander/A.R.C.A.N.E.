"use client";

import * as React from "react";

import dynamic from "next/dynamic";
import Link from "next/link";

import { ActivityIcon, NetworkIcon, ZapIcon } from "lucide-react";

import { StatusBadge } from "@/components/status-badge";
import { Button } from "@/components/ui/button";
import { Card } from "@/components/ui/card";
import type { ChartConfig } from "@/components/ui/chart";
import { Progress } from "@/components/ui/progress";
import { api } from "@/lib/api";
import type {
  Activity,
  ConvTokenSummary,
  Finding,
  FindingStats,
  InterceptPending,
  LLMProfile,
  Settings,
  Stats,
  Task,
  TokenTotal,
  TrafficExchange,
  UsageStats,
} from "@/lib/types";
import { cn } from "@/lib/utils";
import { startVisiblePolling } from "@/lib/visible-polling";

// ── chart constants ───────────────────────────────────────────────────────────

const TokenTrendChart = dynamic(() => import("./_components/token-trend-chart"), {
  loading: () => (
    <div
      role="status"
      className="grid h-[200px] place-items-center rounded-lg bg-muted/30 text-sm text-muted-foreground"
    >
      Loading chart…
    </div>
  ),
});

const dailyTrendConfig = {
  input: { label: "Input", color: "hsl(217 91% 60%)" },
  output: { label: "Output", color: "hsl(263 70% 60%)" },
  cacheRead: { label: "Cache read", color: "hsl(160 60% 45%)" },
} satisfies ChartConfig;

// ── helpers ──────────────────────────────────────────────────────────────────

function fmtRel(ts?: string | number): string {
  if (!ts) return "—";
  const ms = Date.now() - (typeof ts === "number" ? ts * 1000 : Date.parse(ts));
  if (!Number.isFinite(ms)) return "—";
  if (ms < 1000) return "Just now";
  const s = Math.floor(ms / 1000);
  if (s < 60) return `${s}s ago`;
  const m = Math.floor(s / 60);
  if (m < 60) return `${m}m ago`;
  const h = Math.floor(m / 60);
  if (h < 24) return `${h}h ago`;
  return `${Math.floor(h / 24)}d ago`;
}

function fmtTokens(n: number): string {
  if (n >= 1_000_000) return (n / 1_000_000).toFixed(1) + "M";
  if (n >= 1000) return (n / 1000).toFixed(1) + "k";
  return String(n);
}

const ASSET_TYPE_LABELS: Record<string, string> = {
  root_domain: "Root domain",
  ip: "IP",
  subdomain: "Subdomain",
  app: "Application",
  service: "Service",
  endpoint: "Endpoint",
};

const ASSET_COLORS: Record<string, string> = {
  root_domain: "bg-blue-500",
  ip: "bg-indigo-400",
  subdomain: "bg-violet-500",
  app: "bg-orange-400",
  service: "bg-cyan-500",
  endpoint: "bg-emerald-500",
};

function statusColor(code: number): string {
  if (code < 300) return "text-emerald-700 dark:text-emerald-400";
  if (code < 400) return "text-blue-700 dark:text-blue-400";
  if (code < 500) return "text-amber-700 dark:text-amber-400";
  return "text-red-700 dark:text-red-400";
}

function statusBg(code: number): string {
  if (code < 300) return "bg-emerald-500";
  if (code < 400) return "bg-blue-400";
  if (code < 500) return "bg-amber-400";
  return "bg-red-400";
}

// ── sub-components ────────────────────────────────────────────────────────────

type PollState = "loading" | "ready" | "stale" | "unavailable";

function afterPollError(previous: PollState): PollState {
  return previous === "ready" || previous === "stale" ? "stale" : "unavailable";
}

function panelMessage(state: PollState, empty: string) {
  if (state === "loading") return "Loading…";
  if (state === "unavailable") return "Data unavailable";
  return empty;
}

function metricValue(state: PollState, value: string | number) {
  return state === "ready" || state === "stale" ? value : "—";
}

const severityBreakdown = [
  { key: "critical", label: "Critical", color: "bg-rose-500" },
  { key: "high", label: "High", color: "bg-orange-500" },
  { key: "medium", label: "Medium", color: "bg-amber-400" },
  { key: "low", label: "Low", color: "bg-sky-500" },
] as const;

function FindingBreakdown({ stats, state }: { stats: FindingStats | null; state: PollState }) {
  const severityTotal = severityBreakdown.reduce((total, { key }) => total + (stats?.[key] ?? 0), 0);
  return (
    <section aria-labelledby="severity-title" className="min-w-0">
      <PanelHeading id="severity-title" meta={metricValue(state, `${severityTotal} total`)}>
        Findings by severity
      </PanelHeading>
      <div className="flex h-2 gap-px overflow-hidden rounded-sm bg-muted" aria-hidden="true">
        {severityTotal > 0 &&
          severityBreakdown.map(({ key, color }) =>
            stats?.[key] ? <span key={key} className={color} style={{ flexGrow: stats[key] }} /> : null,
          )}
      </div>
      <dl className="mt-3 grid grid-cols-4 gap-2">
        {severityBreakdown.map(({ key, label, color }) => (
          <div key={key} className="min-w-0">
            <dt className="flex items-center gap-1.5 text-xs text-muted-foreground">
              <span aria-hidden="true" className={cn("size-2 shrink-0 rounded-[2px]", color)} />
              {label}
            </dt>
            <dd className="overview-value mt-0.5 text-lg">{metricValue(state, stats?.[key] ?? 0)}</dd>
          </div>
        ))}
      </dl>
    </section>
  );
}

function PanelHeading({
  id,
  children,
  meta,
  action,
}: {
  id?: string;
  children: React.ReactNode;
  meta?: React.ReactNode;
  action?: React.ReactNode;
}) {
  return (
    <div className="mb-2.5 flex flex-wrap items-baseline gap-x-2.5 gap-y-1">
      <h2 id={id} className="text-[14px] font-semibold">
        {children}
      </h2>
      {meta !== undefined && <span className="num text-xs text-muted-foreground">{meta}</span>}
      {action && <div className="ml-auto text-xs">{action}</div>}
    </div>
  );
}

function SectionTitle({
  children,
  sub,
}: {
  icon?: React.ElementType;
  children: React.ReactNode;
  sub?: React.ReactNode;
}) {
  return (
    <div className="flex flex-wrap items-center justify-between gap-2">
      <h2 className="text-[14px] font-semibold">{children}</h2>
      {sub && <div className="text-xs text-muted-foreground">{sub}</div>}
    </div>
  );
}

type Attention = {
  key: string;
  tone: "red" | "amber" | "blue";
  title: string;
  detail: string;
  href: string;
  action: string;
};

const TONE_BAR: Record<Attention["tone"], string> = {
  red: "bg-red-500",
  amber: "bg-amber-500",
  blue: "bg-primary",
};

// ── page ─────────────────────────────────────────────────────────────────────

export default function DashboardPage() {
  const [taskState, setTaskState] = React.useState<PollState>("loading");
  const [overviewState, setOverviewState] = React.useState<PollState>("loading");
  const [insightsState, setInsightsState] = React.useState<PollState>("loading");
  // data state
  const [tasks, setTasks] = React.useState<Task[]>([]);
  const [findings, setFindings] = React.useState<Finding[]>([]);
  const [findingStats, setFindingStats] = React.useState<FindingStats | null>(null);
  const [stats, setStats] = React.useState<Stats | null>(null);
  const [settings, setSettings] = React.useState<Settings | null>(null);
  const [pending, setPending] = React.useState<InterceptPending[]>([]);
  const [activity, setActivity] = React.useState<Activity[]>([]);
  const [tokens, setTokens] = React.useState<TokenTotal | null>(null);
  const [convTokens, setConvTokens] = React.useState<ConvTokenSummary[]>([]);
  const [usageStats, setUsageStats] = React.useState<UsageStats | null>(null);
  const [usageState, setUsageState] = React.useState<PollState>("loading");
  const [showTokenTrend, setShowTokenTrend] = React.useState(false);
  const tokenPanel = React.useRef<HTMLDivElement>(null);
  const [assetCounts, setAssetCounts] = React.useState<Record<string, number>>({});
  const [traffic, setTraffic] = React.useState<TrafficExchange[]>([]);
  const [llmProfiles, setLLMProfiles] = React.useState<LLMProfile[]>([]);

  // The task list is the most expensive dashboard source. Poll it independently
  // so a large history cannot hold back every other dashboard panel.
  React.useEffect(() => {
    let alive = true;
    let signature = "";
    const load = async () => {
      try {
        const tr = await api.tasks();
        if (!alive) return;
        const nextSignature = JSON.stringify(tr.tasks);
        if (nextSignature !== signature) {
          signature = nextSignature;
          setTasks(tr.tasks);
        }
        setTaskState("ready");
      } catch {
        if (alive) setTaskState(afterPollError);
      }
    };
    const stop = startVisiblePolling(load, 10_000);
    return () => {
      alive = false;
      stop();
    };
  }, []);

  // The remaining fast sources stay batched so one poll causes a single render.
  React.useEffect(() => {
    let alive = true;
    const load = async () => {
      try {
        const [recent, counts, stats, settings, pending, activity, tokens, conversationTokens] = await Promise.all([
          api.findingsPage({ page: 1, pageSize: 8, sort: "time" }),
          api.findingStats(),
          api.stats(),
          api.settings(),
          api.interceptPending(),
          api.activity(undefined, { limit: 30 }),
          api.tokenStats(),
          api.conversationTokens(),
        ]);
        if (!alive) return;
        setFindings(recent.items ?? []);
        setFindingStats(counts);
        setStats(stats);
        setSettings(settings);
        setPending(pending);
        setActivity(activity.items);
        setTokens(tokens.total ?? null);
        setConvTokens(conversationTokens);
        setOverviewState("ready");
      } catch {
        if (alive) setOverviewState(afterPollError);
      }
    };
    const stop = startVisiblePolling(load, 10_000);
    return () => {
      alive = false;
      stop();
    };
  }, []);

  // Lower-frequency reads for inventory and configuration.
  React.useEffect(() => {
    let alive = true;
    const load = async () => {
      try {
        const [traf, counts, profileList] = await Promise.all([
          api.traffic(0, 50),
          api.assetCounts(),
          api.llmProfiles(),
        ]);
        if (!alive) return;
        setTraffic(traf.exchanges ?? []);
        setAssetCounts(counts ?? {});
        setLLMProfiles(profileList);
        setInsightsState("ready");
      } catch {
        if (alive) setInsightsState(afterPollError);
      }
    };
    const stop = startVisiblePolling(load, 30_000);
    return () => {
      alive = false;
      stop();
    };
  }, []);

  // ── derived ───────────────────────────────────────────────────────────────

  const tasksByStatus = React.useMemo(() => {
    const m: Record<string, number> = {};
    for (const t of tasks) m[t.status] = (m[t.status] ?? 0) + 1;
    return m;
  }, [tasks]);

  const sortedTasks = React.useMemo(
    () =>
      [...tasks]
        .sort((a, b) => (b.last_activity_unix ?? b.created_unix ?? 0) - (a.last_activity_unix ?? a.created_unix ?? 0))
        .slice(0, 5),
    [tasks],
  );

  const recentActivity = React.useMemo(
    () =>
      [...activity]
        .filter((a) => a.kind !== "usage")
        .sort((a, b) => b.seq - a.seq)
        .slice(0, 8),
    [activity],
  );

  const totalAssets = React.useMemo(() => Object.values(assetCounts).reduce((a, b) => a + b, 0), [assetCounts]);

  // asset type breakdown
  const assetByType = React.useMemo(() => {
    return Object.entries(assetCounts)
      .filter(([, n]) => n > 0)
      .sort(([, a], [, b]) => b - a)
      .slice(0, 8);
  }, [assetCounts]);

  const assetMax = assetByType[0]?.[1] ?? 1;

  // traffic status code breakdown
  const trafficByCodes = React.useMemo(() => {
    const m: Record<number, number> = {};
    for (const e of traffic) {
      const bucket = Math.floor(e.status / 100) * 100;
      m[bucket] = (m[bucket] ?? 0) + 1;
    }
    return Object.entries(m)
      .sort(([a], [b]) => Number(a) - Number(b))
      .map(([code, n]) => ({ code: Number(code), n }));
  }, [traffic]);

  const trafficMax = Math.max(...trafficByCodes.map((x) => x.n), 1);
  const recentTraffic = [...traffic].sort((a, b) => Date.parse(b.ts) - Date.parse(a.ts)).slice(0, 5);

  // system
  const activeProfile = llmProfiles.find((p) => p.is_default);
  const pendingCount = pending.length;

  // ── token stats per LLM profile ──────────────────────────────────────────
  // tasks whose llm_profile_id is null/undefined used the active default profile
  const defaultProfileId = activeProfile ? Number(activeProfile.id) : null;

  // Data source toggle: legacy = activity (task.tokens + conversations), new = the llm_usage metering ledger.
  const [tokenVersion, setTokenVersion] = React.useState<"old" | "new">("old");
  // selected profile tab: "all" = all; number = specific profile id
  const [tokenTab, setTokenTab] = React.useState<number | null | "all">("all");
  // day range for the daily bar chart
  const [tokenDays, setTokenDays] = React.useState<7 | 30 | 90 | 180 | 365>(30);

  React.useEffect(() => {
    const panel = tokenPanel.current;
    if (!panel || showTokenTrend) return;
    if (typeof IntersectionObserver === "undefined") {
      setShowTokenTrend(true);
      return;
    }
    const observer = new IntersectionObserver(
      ([entry]) => {
        if (entry.isIntersecting) setShowTokenTrend(true);
      },
      { rootMargin: "280px" },
    );
    observer.observe(panel);
    return () => observer.disconnect();
  }, [showTokenTrend]);

  React.useEffect(() => {
    if (!showTokenTrend || tokenVersion !== "new") return;
    let active = true;
    const stop = startVisiblePolling(async () => {
      try {
        const usage = await api.usageStats(365);
        if (active) {
          setUsageStats(usage);
          setUsageState("ready");
        }
      } catch {
        if (active) setUsageState(afterPollError);
      }
    }, 60_000);
    return () => {
      active = false;
      stop();
    };
  }, [showTokenTrend, tokenVersion]);

  // profile name → id, used to map llm_usage profile_name onto the existing profile tabs.
  const profileIdByName = React.useMemo(() => {
    const m = new Map<string, number>();
    for (const p of llmProfiles) m.set(p.name, Number(p.id));
    return m;
  }, [llmProfiles]);

  type Bucket = { input: number; output: number; cacheRead: number; cacheWrite: number; taskCount: number };

  // Legacy: bucket by profile (task.tokens + conversation usage from activity).
  const tokenByProfileOld = React.useMemo<Map<number | null, Bucket>>(() => {
    const m = new Map<number | null, Bucket>();
    const fold = (key: number | null, inp: number, out: number, cr: number, cw: number, addTask: boolean) => {
      const prev = m.get(key) ?? { input: 0, output: 0, cacheRead: 0, cacheWrite: 0, taskCount: 0 };
      m.set(key, {
        input: prev.input + inp,
        output: prev.output + out,
        cacheRead: prev.cacheRead + cr,
        cacheWrite: prev.cacheWrite + cw,
        taskCount: prev.taskCount + (addTask ? 1 : 0),
      });
    };
    for (const t of tasks) {
      fold(
        t.llm_profile_id ?? defaultProfileId,
        t.tokens?.input_tokens ?? 0,
        t.tokens?.output_tokens ?? 0,
        t.tokens?.cache_read_tokens ?? 0,
        t.tokens?.cache_write_tokens ?? 0,
        true,
      );
    }
    for (const c of convTokens) {
      fold(
        c.llm_profile_id ?? defaultProfileId,
        c.input_tokens,
        c.output_tokens,
        c.cache_read_tokens,
        c.cache_write_tokens,
        false,
      );
    }
    return m;
  }, [tasks, convTokens, defaultProfileId]);

  // New: bucket by profile (from the global llm_usage aggregate, exact per call).
  const tokenByProfileNew = React.useMemo<Map<number | null, Bucket>>(() => {
    const m = new Map<number | null, Bucket>();
    for (const p of usageStats?.by_profile ?? []) {
      // No matching profile (renamed/deleted/empty name) → goes to the default bucket, still counted in "All".
      const key = profileIdByName.get(p.profile_name) ?? defaultProfileId;
      const prev = m.get(key) ?? { input: 0, output: 0, cacheRead: 0, cacheWrite: 0, taskCount: 0 };
      m.set(key, {
        input: prev.input + p.input_tokens,
        output: prev.output + p.output_tokens,
        cacheRead: prev.cacheRead + p.cache_read_tokens,
        cacheWrite: prev.cacheWrite + p.cache_write_tokens,
        taskCount: prev.taskCount + p.tasks,
      });
    }
    return m;
  }, [usageStats, profileIdByName, defaultProfileId]);

  const tokenByProfile = tokenVersion === "new" ? tokenByProfileNew : tokenByProfileOld;

  const displayedTokens = React.useMemo(() => {
    if (tokenTab === "all") {
      let input = 0,
        output = 0,
        cacheRead = 0,
        cacheWrite = 0,
        taskCount = 0;
      for (const v of tokenByProfile.values()) {
        input += v.input;
        output += v.output;
        cacheRead += v.cacheRead;
        cacheWrite += v.cacheWrite;
        taskCount += v.taskCount;
      }
      return { input, output, cacheRead, cacheWrite, taskCount };
    }
    const v = tokenByProfile.get(tokenTab as number | null);
    return v
      ? { input: v.input, output: v.output, cacheRead: v.cacheRead, cacheWrite: v.cacheWrite, taskCount: v.taskCount }
      : { input: 0, output: 0, cacheRead: 0, cacheWrite: 0, taskCount: 0 };
  }, [tokenTab, tokenByProfile]);

  // Legacy daily: bucket task/conversation totals by creation date (approximate, not real daily usage).
  const dailyTokenDataOld = React.useMemo(() => {
    const now = new Date();
    now.setDate(now.getDate() - tokenDays);
    const cutoff = now.toISOString().slice(0, 10);
    const m = new Map<string, { input: number; output: number; cacheRead: number }>();
    const fold = (date: string, inp: number, out: number, cr: number) => {
      if (date < cutoff) return;
      const prev = m.get(date) ?? { input: 0, output: 0, cacheRead: 0 };
      m.set(date, { input: prev.input + inp, output: prev.output + out, cacheRead: prev.cacheRead + cr });
    };
    for (const t of tasks) {
      if (tokenTab !== "all" && (t.llm_profile_id ?? defaultProfileId) !== tokenTab) continue;
      fold(
        t.created_at.slice(0, 10),
        t.tokens?.input_tokens ?? 0,
        t.tokens?.output_tokens ?? 0,
        t.tokens?.cache_read_tokens ?? 0,
      );
    }
    for (const c of convTokens) {
      if (tokenTab !== "all" && (c.llm_profile_id ?? defaultProfileId) !== tokenTab) continue;
      fold(c.created_at.slice(0, 10), c.input_tokens, c.output_tokens, c.cache_read_tokens);
    }
    return [...m.entries()].sort(([a], [b]) => a.localeCompare(b)).map(([date, v]) => ({ date: date.slice(5), ...v }));
  }, [tasks, convTokens, tokenDays, tokenTab, defaultProfileId]);

  // New daily: real daily usage from llm_usage (ts is the actual call time).
  const dailyTokenDataNew = React.useMemo(() => {
    const now = new Date();
    now.setDate(now.getDate() - tokenDays);
    const cutoff = now.toISOString().slice(0, 10);
    const m = new Map<string, { input: number; output: number; cacheRead: number }>();
    for (const d of usageStats?.daily ?? []) {
      if (d.date < cutoff) continue;
      if (tokenTab !== "all" && (profileIdByName.get(d.profile_name) ?? defaultProfileId) !== tokenTab) continue;
      const prev = m.get(d.date) ?? { input: 0, output: 0, cacheRead: 0 };
      m.set(d.date, {
        input: prev.input + d.input_tokens,
        output: prev.output + d.output_tokens,
        cacheRead: prev.cacheRead + d.cache_read_tokens,
      });
    }
    return [...m.entries()].sort(([a], [b]) => a.localeCompare(b)).map(([date, v]) => ({ date: date.slice(5), ...v }));
  }, [usageStats, tokenDays, tokenTab, profileIdByName, defaultProfileId]);

  const dailyTokenData = tokenVersion === "new" ? dailyTokenDataNew : dailyTokenDataOld;

  // activity kind label
  function kindLabel(a: Activity): string {
    if (a.kind === "tool_use") return a.tool ?? "tool_use";
    if (a.kind === "tool_result") return "tool_result";
    return a.kind;
  }

  function workerText(w: string): string {
    if (w === "planner") return "text-violet-700 dark:text-violet-300";
    if (w === "mainagent") return "text-cyan-700 dark:text-cyan-300";
    return "text-foreground/80";
  }

  const pollStates = [taskState, overviewState, insightsState];
  const syncState =
    (["unavailable", "stale", "loading"] as const).find((state) => pollStates.includes(state)) ?? "ready";
  const syncLabel = {
    ready: "Live updates",
    loading: "Loading workspace data",
    stale: "Some data may be out of date",
    unavailable: "Some data is unavailable",
  }[syncState];
  const tokenState = tokenVersion === "new" ? usageState : overviewState;

  // Real signals that ask for the operator, most urgent first.
  const attention: Attention[] = [];
  for (const p of pending.slice(0, 3)) {
    attention.push({
      key: `approval-${p.id}`,
      tone: "amber",
      title: `${p.agent_name} wants to run ${p.tool_name}`,
      detail: "Held by command intercept until you approve or block it.",
      href: "/system/intercept/approvals",
      action: "Review",
    });
  }
  for (const t of tasks.filter((x) => x.engine_mode === "stalled").slice(0, 2)) {
    attention.push({
      key: `stalled-${t.id}`,
      tone: "red",
      title: `${t.name || `Task #${t.id}`} has stalled`,
      detail: "No worker is making progress. Open the run to add a hint or rerun blocked intents.",
      href: `/function/tasks/detail?id=${encodeURIComponent(t.id)}`,
      action: "Open run",
    });
  }
  if (stats && !stats.llm_configured) {
    attention.push({
      key: "llm",
      tone: "red",
      title: "No model profile is configured",
      detail: "Agents cannot plan or act until a model profile is active.",
      href: "/system/llm",
      action: "Add model",
    });
  }
  if ((findingStats?.pending ?? 0) > 0) {
    attention.push({
      key: "findings",
      tone: "blue",
      title: `${findingStats?.pending} ${findingStats?.pending === 1 ? "finding waits" : "findings wait"} for review`,
      detail: "Retest or give a verdict so each one counts as confirmed or rejected.",
      href: "/function/findings",
      action: "Triage",
    });
  }
  for (const t of tasks.filter((x) => x.status === "paused").slice(0, 2)) {
    attention.push({
      key: `paused-${t.id}`,
      tone: "amber",
      title: `${t.name || `Task #${t.id}`} is paused`,
      detail: "Resume it when you are ready for workers to continue.",
      href: `/function/tasks/detail?id=${encodeURIComponent(t.id)}`,
      action: "Open",
    });
  }

  return (
    <div className="overview-layout mx-auto flex w-full max-w-screen-2xl flex-1 flex-col gap-5 pb-6">
      <section aria-labelledby="overview-title" className="flex flex-wrap items-center gap-x-4 gap-y-2">
        <h1 id="overview-title" className="overview-title">
          Overview
        </h1>
        <div role="status" className="inline-flex items-center gap-2 text-xs text-muted-foreground">
          <span
            aria-hidden="true"
            className={cn("size-1.5 rounded-full", syncState === "ready" ? "bg-emerald-500" : "bg-amber-500")}
          />
          {syncLabel}
        </div>
        <div className="ml-auto flex flex-wrap items-center gap-2">
          <Button asChild variant="outline" size="sm">
            <Link href="/function/findings">Findings</Link>
          </Button>
          <Button asChild size="sm">
            <Link href="/function/tasks">New task</Link>
          </Button>
        </div>
      </section>

      <p className="-mt-2 flex flex-wrap gap-x-5 gap-y-1 text-[14px] text-muted-foreground">
        <Link href="/function/tasks" className="hover:text-foreground">
          <span className="num text-foreground">{metricValue(taskState, tasksByStatus.running ?? 0)}</span> running of{" "}
          <span className="num">{tasks.length}</span> tasks
        </Link>
        <Link href="/function/findings" className="hover:text-foreground">
          <span className="num text-foreground">{metricValue(overviewState, findingStats?.total ?? 0)}</span> findings,{" "}
          <span className="num">{findingStats?.pending ?? 0}</span> to review
        </Link>
        <Link href="/function/assets" className="hover:text-foreground">
          <span className="num text-foreground">{metricValue(insightsState, totalAssets)}</span> assets
        </Link>
        <Link href="/function/traffic" className="hover:text-foreground">
          <span className="num text-foreground">{metricValue(insightsState, traffic.length)}</span> requests captured
        </Link>
        <a href="#token-usage" className="hover:text-foreground">
          <span className="num text-foreground">
            {metricValue(tokenState, fmtTokens(displayedTokens.input + displayedTokens.output))}
          </span>{" "}
          tokens
        </a>
      </p>

      <div className="grid min-w-0 items-start gap-6 @5xl:grid-cols-[minmax(0,1fr)_22rem]">
        <div className="flex min-w-0 flex-col gap-6">
          <div className="flex min-w-0 flex-col gap-6">
            <section aria-labelledby="attention-title">
              <PanelHeading id="attention-title" meta={attention.length}>
                Needs you
              </PanelHeading>
              {attention.length === 0 ? (
                <p className="rounded-lg border border-dashed px-4 py-4 text-sm text-muted-foreground">
                  {overviewState === "loading"
                    ? "Checking approvals, tasks and findings…"
                    : "Nothing is waiting on you. Approvals, stalled tasks and findings to review show up here."}
                </p>
              ) : (
                <ul className="divide-y overflow-hidden rounded-lg border bg-card">
                  {attention.map((item) => (
                    <li key={item.key} className="flex flex-wrap items-center gap-x-4 gap-y-2 px-4 py-3">
                      <span
                        aria-hidden="true"
                        className={cn("w-[3px] self-stretch rounded-full", TONE_BAR[item.tone])}
                      />
                      <div className="min-w-48 flex-1">
                        <div className="font-semibold">{item.title}</div>
                        <div className="text-xs text-muted-foreground">{item.detail}</div>
                      </div>
                      <Button asChild variant="outline" size="sm">
                        <Link href={item.href}>{item.action}</Link>
                      </Button>
                    </li>
                  ))}
                </ul>
              )}
            </section>

            <section aria-labelledby="tasks-title" className="@container/task-list min-w-0">
              <PanelHeading
                id="tasks-title"
                meta={tasks.length}
                action={
                  <Link href="/function/tasks" className="font-medium text-primary hover:underline">
                    All tasks
                  </Link>
                }
              >
                Tasks
              </PanelHeading>
              <div className="overflow-hidden rounded-lg border bg-card">
                {sortedTasks.length === 0 && (
                  <p className="px-4 py-6 text-sm text-muted-foreground">
                    {taskState === "ready" ? (
                      <>
                        No tasks yet.{" "}
                        <Link href="/function/tasks" className="font-medium text-primary hover:underline">
                          Start one
                        </Link>{" "}
                        with a goal and an authorised scope.
                      </>
                    ) : (
                      panelMessage(taskState, "No tasks yet")
                    )}
                  </p>
                )}
                {sortedTasks.length > 0 && (
                  <ul className="divide-y @3xl/task-list:hidden">
                    {sortedTasks.map((task) => (
                      <li key={task.id} className="px-4 py-3">
                        <div className="flex items-start justify-between gap-3">
                          <Link
                            href={`/function/tasks/detail?id=${encodeURIComponent(task.id)}`}
                            className="min-w-0 wrap-anywhere rounded-sm font-medium hover:underline focus-visible:outline-2"
                          >
                            {task.name || task.description || `Task #${task.id}`}
                          </Link>
                          <StatusBadge domain="task" value={task.status} dot className="shrink-0" />
                        </div>
                        <div className="mt-1 flex flex-wrap items-center gap-x-3 gap-y-1 text-xs text-muted-foreground">
                          {task.goals_total ? (
                            <span>
                              {task.goals_met ?? 0}/{task.goals_total} goals met
                            </span>
                          ) : null}
                          <span>{fmtRel(task.last_activity_unix ?? task.created_unix)}</span>
                        </div>
                      </li>
                    ))}
                  </ul>
                )}
                {sortedTasks.length > 0 && (
                  <>
                    {/* biome-ignore-start lint/a11y/noNoninteractiveTabindex: The table may need keyboard scrolling when zoomed. */}
                    <section
                      aria-label="Recent tasks table"
                      tabIndex={0}
                      className="hidden min-w-0 overflow-x-auto focus-visible:outline-2 focus-visible:-outline-offset-2 @3xl/task-list:block"
                    >
                      <table className="w-full min-w-[40rem] border-collapse text-[14px]">
                        <thead>
                          <tr className="border-b">
                            {["Task", "Status", "Engine", "Goals", "In flight", "Last activity"].map((h) => (
                              <th
                                key={h}
                                scope="col"
                                className="whitespace-nowrap px-4 py-2 text-left text-xs font-medium text-muted-foreground"
                              >
                                {h}
                              </th>
                            ))}
                          </tr>
                        </thead>
                        <tbody>
                          {sortedTasks.map((t) => {
                            const goalsPct = t.goals_total
                              ? Math.round(((t.goals_met ?? 0) / t.goals_total) * 100)
                              : null;
                            return (
                              <tr key={t.id} className="border-b last:border-0 transition-colors hover:bg-accent/40">
                                <td className="max-w-xs px-4 py-2.5">
                                  <Link
                                    href={`/function/tasks/detail?id=${t.id}`}
                                    className="group flex items-baseline gap-2"
                                  >
                                    <span className="truncate font-medium group-hover:underline">
                                      {t.name || t.description || `Task #${t.id}`}
                                    </span>
                                    <span className="num shrink-0 text-xs text-muted-foreground">#{t.id}</span>
                                  </Link>
                                </td>
                                <td className="px-4 py-2.5">
                                  <StatusBadge domain="task" value={t.status} dot />
                                </td>
                                <td className="px-4 py-2.5">
                                  <StatusBadge domain="engine" value={t.engine_mode ?? "idle"} />
                                </td>
                                <td className="px-4 py-2.5">
                                  {goalsPct !== null ? (
                                    <div className="flex items-center gap-2">
                                      <Progress aria-label="Goal progress" value={goalsPct} className="h-1 w-14" />
                                      <span className="num text-muted-foreground">
                                        {t.goals_met ?? 0}/{t.goals_total}
                                      </span>
                                    </div>
                                  ) : (
                                    <span className="text-muted-foreground">—</span>
                                  )}
                                </td>
                                <td className="num px-4 py-2.5">
                                  {(t.in_flight ?? 0) > 0 ? (
                                    t.in_flight
                                  ) : (
                                    <span className="text-muted-foreground">—</span>
                                  )}
                                </td>
                                <td className="num px-4 py-2.5 text-muted-foreground">
                                  {fmtRel(t.last_activity_unix ?? t.created_unix)}
                                </td>
                              </tr>
                            );
                          })}
                        </tbody>
                      </table>
                    </section>
                    {/* biome-ignore-end lint/a11y/noNoninteractiveTabindex: End of scrollable table. */}
                  </>
                )}
              </div>
            </section>

            <section aria-labelledby="recent-findings-title">
              <PanelHeading
                id="recent-findings-title"
                meta={findingStats?.total ?? undefined}
                action={
                  <Link href="/function/findings" className="font-medium text-primary hover:underline">
                    Triage queue
                  </Link>
                }
              >
                Latest findings
              </PanelHeading>
              <div className="overflow-hidden rounded-lg border bg-card">
                {findings.length === 0 ? (
                  <p className="px-4 py-6 text-sm text-muted-foreground">
                    {overviewState === "ready"
                      ? "No findings yet. They appear here as soon as a worker proves one."
                      : panelMessage(overviewState, "No findings yet")}
                  </p>
                ) : (
                  <ul className="divide-y">
                    {findings.map((f) => (
                      <li key={f.id} className="flex items-start gap-3 px-4 py-2.5">
                        <StatusBadge domain="severity" value={f.severity} className="mt-0.5 shrink-0" />
                        <div className="min-w-0 flex-1">
                          {f.finding_id ? (
                            <Link
                              href={`/function/findings/detail?id=${encodeURIComponent(f.finding_id)}`}
                              className="rounded-sm font-semibold hover:text-primary hover:underline focus-visible:outline-2"
                            >
                              {f.name || f.vulnclass || "Finding"}
                            </Link>
                          ) : (
                            <span className="font-semibold">{f.name || f.vulnclass || "Finding"}</span>
                          )}
                          <div className="mt-0.5 line-clamp-1 text-xs text-muted-foreground">{f.summary}</div>
                        </div>
                        <span className="num shrink-0 text-xs text-muted-foreground">{fmtRel(f.ts)}</span>
                      </li>
                    ))}
                  </ul>
                )}
              </div>
            </section>
          </div>

          <Card ref={tokenPanel} id="token-usage" className="scroll-mt-20 rounded-lg p-4 sm:p-5">
            {/* Header */}
            <div className="mb-4 flex flex-wrap items-center justify-between gap-2">
              <div className="flex flex-wrap items-center gap-2">
                <SectionTitle icon={ZapIcon}>LLM token usage</SectionTitle>
                {/* Data source toggle: legacy = activity stats (includes past tasks), new = llm_usage metering ledger (more accurate, only covers data since it was enabled) */}
                <fieldset className="flex min-w-0 gap-0.5 rounded-md border bg-muted/30 p-0.5">
                  <legend className="sr-only">Token data source</legend>
                  {(
                    [
                      { v: "old", label: "Legacy" },
                      { v: "new", label: "New" },
                    ] as const
                  ).map(({ v, label }) => (
                    <button
                      type="button"
                      key={v}
                      onClick={() => setTokenVersion(v)}
                      aria-pressed={tokenVersion === v}
                      title={
                        v === "new"
                          ? "New: from the llm_usage metering ledger, exact per call and includes interrupted runs; only covers data since it was enabled"
                          : "Legacy: from activity stats (includes past tasks); excludes interrupted runs and cannot break down by model"
                      }
                      className={cn(
                        "rounded-sm px-2.5 py-1 text-xs font-medium transition-colors focus-visible:outline-2",
                        tokenVersion === v
                          ? "bg-background text-foreground shadow-sm"
                          : "text-muted-foreground hover:text-foreground",
                      )}
                    >
                      {label}
                    </button>
                  ))}
                </fieldset>
              </div>
              {/* Profile tabs */}
              <fieldset className="flex min-w-0 flex-wrap items-center gap-1">
                <legend className="sr-only">Model profile</legend>
                <button
                  type="button"
                  onClick={() => setTokenTab("all")}
                  aria-pressed={tokenTab === "all"}
                  className={cn(
                    "rounded-md px-2.5 py-1 text-xs font-medium transition-colors focus-visible:outline-2",
                    tokenTab === "all"
                      ? "bg-foreground text-background"
                      : "bg-muted/30 text-muted-foreground hover:text-foreground",
                  )}
                >
                  All profiles
                </button>
                {llmProfiles.map((p) => {
                  const key = Number(p.id);
                  const hasData = tokenByProfile.has(key) || (p.is_default && tokenByProfile.has(defaultProfileId));
                  const resolvedKey = tokenByProfile.has(key) ? key : p.is_default ? defaultProfileId : key;
                  return (
                    <button
                      type="button"
                      key={p.id}
                      onClick={() => setTokenTab(resolvedKey)}
                      aria-pressed={tokenTab === resolvedKey}
                      className={cn(
                        "flex items-center gap-1 rounded-md px-2.5 py-1 text-xs font-medium transition-colors focus-visible:outline-2",
                        tokenTab === resolvedKey
                          ? "bg-foreground text-background"
                          : "bg-muted/30 text-muted-foreground hover:text-foreground",
                        !hasData && "opacity-40",
                      )}
                    >
                      {p.name}
                      {p.is_default && (
                        <span
                          className={cn(
                            "rounded px-1 py-0 text-[10px]",
                            tokenTab === resolvedKey
                              ? "bg-background/20 text-background"
                              : "bg-emerald-500/20 text-emerald-700 dark:text-emerald-400",
                          )}
                        >
                          Default
                        </span>
                      )}
                    </button>
                  );
                })}
              </fieldset>
            </div>

            {/* Body: metrics left + bar chart right */}
            <div className="grid grid-cols-1 gap-6 @3xl:grid-cols-[200px_minmax(0,1fr)]">
              {/* Left: key metrics */}
              <div className="flex flex-col gap-4">
                {/* Total */}
                <div>
                  <div className="text-[11px] text-muted-foreground">Total (input + output)</div>
                  <div className="mt-0.5 text-3xl font-bold tabular-nums tracking-tight">
                    {metricValue(tokenState, fmtTokens(displayedTokens.input + displayedTokens.output))}
                  </div>
                  <div className="mt-0.5 text-xs text-muted-foreground">
                    {panelMessage(tokenState, `${displayedTokens.taskCount} tasks`)}
                  </div>
                </div>

                {/* Per-type bars */}
                <div className="space-y-3">
                  {(() => {
                    // input already includes cache; split into three non-overlapping parts: uncached input + cache hits + output = total.
                    const total = displayedTokens.input + displayedTokens.output;
                    return [
                      {
                        label: "Input (uncached)",
                        value: displayedTokens.input - displayedTokens.cacheRead,
                        barColor: dailyTrendConfig.input.color!,
                        text: "text-blue-700 dark:text-blue-400",
                      },
                      {
                        label: "Cache hits",
                        value: displayedTokens.cacheRead,
                        barColor: dailyTrendConfig.cacheRead.color!,
                        text: "text-emerald-700 dark:text-emerald-400",
                      },
                      {
                        label: "Output",
                        value: displayedTokens.output,
                        barColor: dailyTrendConfig.output.color!,
                        text: "text-violet-700 dark:text-violet-400",
                      },
                    ].map(({ label, value, barColor, text }) => {
                      const pct = total > 0 ? (value / total) * 100 : 0;
                      return (
                        <div key={label}>
                          <div className="mb-1 flex items-center justify-between text-[11px]">
                            <span className="text-muted-foreground">{label}</span>
                            <span className={cn("font-mono font-semibold tabular-nums", text)}>{fmtTokens(value)}</span>
                          </div>
                          <div className="h-1.5 overflow-hidden rounded-full bg-muted">
                            <div
                              className="h-full rounded-full transition-all duration-500"
                              style={{ width: `${pct}%`, background: barColor }}
                            />
                          </div>
                        </div>
                      );
                    });
                  })()}
                </div>

                {/* Cache hit rate */}
                {(() => {
                  // input already includes cache → hit rate = cache hits / total input.
                  const denominator = displayedTokens.input;
                  const hitPct = denominator > 0 ? Math.round((displayedTokens.cacheRead / denominator) * 100) : 0;
                  return (
                    <div className="flex items-center justify-between rounded-lg border bg-muted/20 px-3 py-2 text-[11px]">
                      <span className="text-muted-foreground">Cache hit rate</span>
                      <span
                        className={cn(
                          "font-semibold tabular-nums",
                          hitPct > 50 ? "text-emerald-700 dark:text-emerald-400" : "text-amber-700 dark:text-amber-400",
                        )}
                      >
                        {hitPct}%
                      </span>
                    </div>
                  );
                })()}
              </div>

              {/* Right: daily bar chart */}
              <div className="flex min-h-0 min-w-0 flex-col">
                <div className="mb-2 flex flex-wrap items-center justify-between gap-2">
                  <div className="flex flex-wrap gap-3 text-xs text-muted-foreground">
                    {(["input", "output", "cacheRead"] as const).map((k) => (
                      <span key={k} className="flex items-center gap-1">
                        <span
                          className="inline-block size-2 rounded-sm"
                          style={{ background: dailyTrendConfig[k].color }}
                        />
                        {dailyTrendConfig[k].label}
                      </span>
                    ))}
                  </div>
                  <fieldset className="flex min-w-0 flex-wrap gap-0.5 rounded-md border bg-muted/30 p-0.5">
                    <legend className="sr-only">Date range</legend>
                    {(
                      [
                        { days: 7, label: "7d" },
                        { days: 30, label: "30d" },
                        { days: 90, label: "3mo" },
                        { days: 180, label: "6mo" },
                        { days: 365, label: "1y" },
                      ] as const
                    ).map(({ days, label }) => (
                      <button
                        type="button"
                        key={days}
                        onClick={() => setTokenDays(days)}
                        aria-pressed={tokenDays === days}
                        className={cn(
                          "rounded-sm px-2 py-1 text-xs font-medium transition-colors focus-visible:outline-2",
                          tokenDays === days
                            ? "bg-background text-foreground shadow-sm"
                            : "text-muted-foreground hover:text-foreground",
                        )}
                      >
                        {label}
                      </button>
                    ))}
                  </fieldset>
                </div>

                {!showTokenTrend ? (
                  <div aria-hidden="true" className="h-[200px] rounded-lg bg-muted/20" />
                ) : dailyTokenData.length === 0 ? (
                  <div
                    className="flex flex-1 items-center justify-center rounded-lg border bg-muted/10 text-xs text-muted-foreground"
                    style={{ minHeight: 180 }}
                  >
                    {panelMessage(tokenState, "No usage data for this period")}
                  </div>
                ) : (
                  <TokenTrendChart data={dailyTokenData} config={dailyTrendConfig} formatTokens={fmtTokens} />
                )}
              </div>
            </div>
          </Card>

          <div className="grid min-w-0 gap-4 @3xl:grid-cols-2">
            {/* Asset distribution */}
            <Card className="min-w-0 rounded-xl p-4 sm:p-5">
              <SectionTitle icon={NetworkIcon}>Asset distribution</SectionTitle>

              {assetByType.length === 0 ? (
                <div className="py-6 text-center text-sm text-muted-foreground">
                  {panelMessage(insightsState, "No asset data yet")}
                </div>
              ) : (
                <div className="flex flex-col gap-2">
                  {assetByType.map(([type, count]) => (
                    <div key={type} className="flex items-center gap-2 text-xs">
                      <span className="w-22 shrink-0 break-words text-xs text-muted-foreground">
                        {ASSET_TYPE_LABELS[type] ?? type}
                      </span>
                      <div className="h-1.5 flex-1 overflow-hidden rounded-full bg-muted">
                        <div
                          className={cn("h-full rounded-full", ASSET_COLORS[type] ?? "bg-slate-400")}
                          style={{ width: `${(count / assetMax) * 100}%` }}
                        />
                      </div>
                      <span className="min-w-6 text-right tabular-nums">{count}</span>
                    </div>
                  ))}
                </div>
              )}

              {metricValue(insightsState, totalAssets) !== "—" && (
                <div className="border-t pt-3 text-xs text-muted-foreground">{totalAssets} nodes total</div>
              )}
            </Card>

            {/* Traffic status codes */}
            <Card className="min-w-0 rounded-xl p-4 sm:p-5">
              <SectionTitle icon={ActivityIcon} sub={panelMessage(insightsState, `${traffic.length} requests`)}>
                Traffic status codes
              </SectionTitle>

              {/* bar chart */}
              {trafficByCodes.length === 0 ? (
                <div className="py-6 text-center text-sm text-muted-foreground">
                  {panelMessage(insightsState, "No traffic data yet")}
                </div>
              ) : (
                <>
                  <div className="mb-3 flex items-end gap-2" style={{ height: 52 }}>
                    {trafficByCodes.map(({ code, n }) => (
                      <div key={code} className="flex flex-1 flex-col items-center gap-1">
                        <span className="text-[10px] tabular-nums text-muted-foreground">{n}</span>
                        <div
                          className={cn("w-full min-h-1 rounded-sm", statusBg(code), "opacity-80")}
                          style={{ height: Math.max(4, (n / trafficMax) * 36) }}
                        />
                        <span className={cn("text-[10px] font-mono", statusColor(code))}>{code}</span>
                      </div>
                    ))}
                  </div>

                  <div className="border-t pt-2.5">
                    <div className="mb-1.5 text-[11px] text-muted-foreground">Recent requests</div>
                    <div className="flex flex-col gap-1.5">
                      {recentTraffic.map((e) => (
                        <div key={e.id} className="flex items-center gap-1.5 text-[11px]">
                          <span
                            className={cn(
                              "shrink-0 rounded border px-1 py-0 font-mono text-[10px]",
                              e.method === "GET"
                                ? "border-emerald-500/30 bg-emerald-500/10 text-emerald-700 dark:text-emerald-400"
                                : "border-blue-500/30 bg-blue-500/10 text-blue-700 dark:text-blue-400",
                            )}
                          >
                            {e.method}
                          </span>
                          <span className="min-w-0 flex-1 truncate text-muted-foreground">
                            {e.host}
                            {e.url.replace(/^https?:\/\/[^/]+/, "").substring(0, 30)}
                          </span>
                          <span className={cn("shrink-0 font-mono text-[10px]", statusColor(e.status))}>
                            {e.status}
                          </span>
                        </div>
                      ))}
                    </div>
                  </div>
                </>
              )}
            </Card>
          </div>
        </div>
        <aside aria-label="Activity and system" className="flex min-w-0 flex-col gap-6 @5xl:sticky @5xl:top-4">
          <section aria-labelledby="activity-title">
            <PanelHeading
              id="activity-title"
              meta={panelMessage(overviewState, `${activity.filter((a) => a.kind !== "usage").length} events`)}
            >
              Activity
            </PanelHeading>
            {recentActivity.length === 0 ? (
              <p className="text-sm text-muted-foreground">{panelMessage(overviewState, "No activity yet")}</p>
            ) : (
              <ol className="divide-y border-y">
                {recentActivity.map((a) => (
                  <li key={a.seq} className="grid grid-cols-[4.25rem_minmax(0,1fr)] gap-x-2 py-2 text-xs">
                    <span className={cn("num truncate", workerText(a.worker))}>{a.worker}</span>
                    <div className="min-w-0">
                      <div className="flex items-baseline gap-2">
                        <span className="truncate font-medium text-foreground">{kindLabel(a)}</span>
                        <span className="num ml-auto shrink-0 text-muted-foreground">{fmtRel(a.ts)}</span>
                      </div>
                      <div className="truncate text-muted-foreground">{a.summary}</div>
                    </div>
                  </li>
                ))}
              </ol>
            )}
          </section>

          <FindingBreakdown stats={findingStats} state={overviewState} />

          <section aria-labelledby="system-title">
            <PanelHeading id="system-title">System</PanelHeading>
            {overviewState === "loading" || overviewState === "unavailable" ? (
              <p className="text-sm text-muted-foreground">{panelMessage(overviewState, "")}</p>
            ) : (
              <dl className="divide-y rounded-lg border bg-card text-[14px]">
                <div className="flex items-center justify-between gap-3 px-3 py-2">
                  <dt className="text-muted-foreground">Model</dt>
                  <dd
                    className={cn("num truncate text-xs", !stats?.llm_configured && "text-red-600 dark:text-red-400")}
                  >
                    {stats?.llm_configured ? (activeProfile?.model ?? "Configured") : "Not configured"}
                  </dd>
                </div>
                <div className="flex items-center justify-between gap-3 px-3 py-2">
                  <dt className="text-muted-foreground">Traffic capture</dt>
                  <dd>{settings?.traffic_capture ? "On" : "Off"}</dd>
                </div>
                <div className="flex items-center justify-between gap-3 px-3 py-2">
                  <dt className="text-muted-foreground">Engagement rules</dt>
                  <dd>{stats?.roe_enabled ? "Enforced" : "Off"}</dd>
                </div>
                <div className="flex items-center justify-between gap-3 px-3 py-2">
                  <dt className="text-muted-foreground">Approvals waiting</dt>
                  <dd className={cn("num", pendingCount > 0 && "font-semibold text-amber-700 dark:text-amber-400")}>
                    {pendingCount}
                  </dd>
                </div>
              </dl>
            )}
          </section>
        </aside>
      </div>
    </div>
  );
}
