"use client";

import * as React from "react";

import {
  CircleAlertIcon,
  GavelIcon,
  HandHelpingIcon,
  ListChecksIcon,
  MessagesSquareIcon,
  ShieldCheckIcon,
  UsersIcon,
} from "lucide-react";
import { toast } from "sonner";

import { Markdown } from "@/components/markdown";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardFooter, CardHeader, CardTitle } from "@/components/ui/card";
import { Checkbox } from "@/components/ui/checkbox";
import { Empty, EmptyDescription, EmptyHeader, EmptyTitle } from "@/components/ui/empty";
import { Label } from "@/components/ui/label";
import { NativeSelect, NativeSelectOption } from "@/components/ui/native-select";
import { Skeleton } from "@/components/ui/skeleton";
import { Switch } from "@/components/ui/switch";
import { api } from "@/lib/api";
import type { CouncilMessage, LLMProfile, TaskCouncilConfig } from "@/lib/types";

const POLL_MS = 4000;

const EMPTY_CONFIG: TaskCouncilConfig = {
  enabled: false,
  member_profile_ids: [],
  moderator_profile_id: null,
  debate_rounds: 2,
  cross_check: true,
  peer_help: true,
  plan_debate: true,
};

type ThreadFilter = "all" | "plan" | "finding" | "peer";

const FILTERS: { value: ThreadFilter; label: string; icon: React.ComponentType<{ className?: string }> }[] = [
  { value: "all", label: "Everything", icon: MessagesSquareIcon },
  { value: "plan", label: "Planning", icon: ListChecksIcon },
  { value: "finding", label: "Cross-checks", icon: ShieldCheckIcon },
  { value: "peer", label: "Help requests", icon: HandHelpingIcon },
];

const KIND_LABEL: Record<string, string> = {
  proposal: "Proposal",
  critique: "Critique",
  decision: "Decision",
  question: "Question",
  answer: "Answer",
  review: "Review",
  rebuttal: "Response",
  verdict: "Verdict",
  error: "Error",
};

const VERDICT_STYLE: Record<string, { label: string; className: string }> = {
  confirmed: { label: "Confirmed", className: "bg-emerald-500/15 text-emerald-700 dark:text-emerald-300" },
  rejected: { label: "Rejected (false positive)", className: "bg-destructive/10 text-destructive" },
  needs_retest: { label: "Needs retest", className: "bg-amber-500/15 text-amber-700 dark:text-amber-300" },
};

// A small fixed palette so each member keeps one colour across the whole discussion.
const MEMBER_COLORS = [
  "border-l-sky-500",
  "border-l-violet-500",
  "border-l-emerald-500",
  "border-l-amber-500",
  "border-l-rose-500",
  "border-l-cyan-500",
  "border-l-lime-500",
  "border-l-fuchsia-500",
];

function roundHint(n: number) {
  if (n === 2) return "(light, recommended)";
  if (n >= 4) return "(thorough)";
  return "";
}

function threadKind(thread: string): ThreadFilter {
  if (thread === "plan") return "plan";
  if (thread.startsWith("finding:")) return "finding";
  return "peer";
}

function threadTitle(thread: string, first?: CouncilMessage) {
  if (thread === "plan") return "Planning debate";
  if (thread.startsWith("finding:")) return `Cross-check · finding #${thread.slice("finding:".length)}`;
  return first ? `Help request from ${first.author}` : "Help request";
}

function timeOf(iso: string) {
  const d = new Date(iso);
  return Number.isNaN(d.getTime())
    ? ""
    : d.toLocaleTimeString([], { hour: "2-digit", minute: "2-digit", second: "2-digit" });
}

export function CouncilTab({ taskId }: { taskId: string }) {
  return (
    <div className="flex flex-col gap-6">
      <CouncilSettings taskId={taskId} />
      <CouncilDiscussion taskId={taskId} />
    </div>
  );
}

// ---- Settings ----------------------------------------------------------------

function CouncilSettings({ taskId }: { taskId: string }) {
  const [profiles, setProfiles] = React.useState<LLMProfile[] | null>(null);
  const [config, setConfig] = React.useState<TaskCouncilConfig>(EMPTY_CONFIG);
  const [saved, setSaved] = React.useState<TaskCouncilConfig>(EMPTY_CONFIG);
  const [maxMembers, setMaxMembers] = React.useState(8);
  const [maxRounds, setMaxRounds] = React.useState(6);
  const [error, setError] = React.useState("");
  const [saving, setSaving] = React.useState(false);

  React.useEffect(() => {
    let disposed = false;
    Promise.all([api.llmProfiles(), api.taskCouncil(taskId)])
      .then(([ps, state]) => {
        if (disposed) return;
        setProfiles(ps);
        const c: TaskCouncilConfig = {
          ...EMPTY_CONFIG,
          ...state.council,
          member_profile_ids: state.council.member_profile_ids ?? [],
        };
        setConfig(c);
        setSaved(c);
        if (state.max_members) setMaxMembers(state.max_members);
        if (state.max_rounds) setMaxRounds(state.max_rounds);
      })
      .catch((e: unknown) => !disposed && setError(e instanceof Error ? e.message : String(e)));
    return () => {
      disposed = true;
    };
  }, [taskId]);

  const dirty = JSON.stringify(config) !== JSON.stringify(saved);
  const members = config.member_profile_ids;
  const byId = React.useMemo(() => new Map((profiles ?? []).map((p) => [Number(p.id), p])), [profiles]);

  function toggleMember(id: number, on: boolean) {
    setConfig((c) => {
      const next = on
        ? [...c.member_profile_ids, id].slice(0, maxMembers)
        : c.member_profile_ids.filter((m) => m !== id);
      // The moderator is picked from the members, so removing that member clears it.
      const moderator = c.moderator_profile_id && next.includes(c.moderator_profile_id) ? c.moderator_profile_id : null;
      return { ...c, member_profile_ids: next, moderator_profile_id: moderator };
    });
  }

  async function save() {
    if (config.enabled && members.length < 2) {
      toast.error("Pick at least 2 member profiles to enable council mode.");
      return;
    }
    setSaving(true);
    try {
      const state = await api.saveTaskCouncil(taskId, config);
      const c: TaskCouncilConfig = {
        ...EMPTY_CONFIG,
        ...state.council,
        member_profile_ids: state.council.member_profile_ids ?? [],
      };
      setConfig(c);
      setSaved(c);
      toast.success(
        state.active ? "Council saved. Members take over from each worker's next step." : "Council settings saved.",
      );
    } catch (e: unknown) {
      toast.error(e instanceof Error ? e.message : String(e));
    } finally {
      setSaving(false);
    }
  }

  if (error) {
    return (
      <Alert variant="destructive">
        <CircleAlertIcon />
        <AlertTitle>Could not load council settings</AlertTitle>
        <AlertDescription>{error}</AlertDescription>
      </Alert>
    );
  }
  if (!profiles) return <Skeleton className="h-64 w-full" />;

  const usable = profiles.filter((p) => p.api_key_hint || members.includes(Number(p.id)));
  const moderatorChoices = members.map((id) => byId.get(id)).filter((p): p is LLMProfile => !!p);

  return (
    <Card>
      <CardHeader>
        <div className="flex flex-wrap items-start justify-between gap-3">
          <div className="min-w-0">
            <CardTitle className="flex items-center gap-2">
              <UsersIcon className="size-4" aria-hidden="true" /> AI council
            </CardTitle>
            <CardDescription className="mt-1 max-w-2xl">
              Let several models from different providers work this task as a team: they debate the plan and split the
              work, ask each other for help, and cross-check every finding. When they disagree, the moderator makes the
              final call.
            </CardDescription>
          </div>
          <div className="flex items-center gap-2">
            <Label htmlFor="council-enabled" className="text-sm">
              {config.enabled ? "On" : "Off"}
            </Label>
            <Switch
              id="council-enabled"
              checked={config.enabled}
              onCheckedChange={(v) => setConfig((c) => ({ ...c, enabled: v }))}
            />
          </div>
        </div>
      </CardHeader>
      <CardContent className="flex flex-col gap-6">
        <section className="flex flex-col gap-2">
          <h3 className="font-medium text-sm">
            Members{" "}
            <span className="font-normal text-muted-foreground">
              ({members.length} selected · 2–{maxMembers})
            </span>
          </h3>
          {usable.length === 0 ? (
            <p className="text-muted-foreground text-sm">
              No LLM profiles with an API key yet. Add some under System › LLM first.
            </p>
          ) : (
            <div className="grid gap-2 sm:grid-cols-2 xl:grid-cols-3">
              {usable.map((p) => {
                const id = Number(p.id);
                const index = members.indexOf(id);
                const checked = index >= 0;
                return (
                  <label
                    key={p.id}
                    htmlFor={`council-member-${p.id}`}
                    className="flex cursor-pointer items-start gap-3 rounded-lg border p-3 text-sm transition-colors hover:bg-muted/50 has-[[data-state=checked]]:border-primary"
                  >
                    <Checkbox
                      id={`council-member-${p.id}`}
                      checked={checked}
                      disabled={!checked && members.length >= maxMembers}
                      onCheckedChange={(v) => toggleMember(id, v === true)}
                    />
                    <span className="min-w-0 flex-1">
                      <span className="block truncate font-medium">{p.name}</span>
                      <span className="block truncate text-muted-foreground text-xs">
                        {p.model} · {p.format}
                      </span>
                    </span>
                    {checked && <Badge variant="secondary">work#{index + 1}</Badge>}
                  </label>
                );
              })}
            </div>
          )}
          <p className="text-muted-foreground text-xs">
            Worker slots are shared out in this order (work#1 → first member, …). Every member gets at least one worker
            when the task starts.
          </p>
        </section>

        <section className="grid gap-4 sm:grid-cols-2">
          <div className="flex flex-col gap-2">
            <Label htmlFor="council-moderator">Moderator</Label>
            <NativeSelect
              id="council-moderator"
              value={config.moderator_profile_id ? String(config.moderator_profile_id) : ""}
              onChange={(e) =>
                setConfig((c) => ({ ...c, moderator_profile_id: e.target.value ? Number(e.target.value) : null }))
              }
            >
              <NativeSelectOption value="">First member (default)</NativeSelectOption>
              {moderatorChoices.map((p) => (
                <NativeSelectOption key={p.id} value={p.id}>
                  {p.name} · {p.model}
                </NativeSelectOption>
              ))}
            </NativeSelect>
            <p className="text-muted-foreground text-xs">
              Merges the plan and decides disputes the members can't settle.
            </p>
          </div>
          <div className="flex flex-col gap-2">
            <Label htmlFor="council-rounds">Debate rounds</Label>
            <NativeSelect
              id="council-rounds"
              value={String(config.debate_rounds)}
              onChange={(e) => setConfig((c) => ({ ...c, debate_rounds: Number(e.target.value) }))}
            >
              {Array.from({ length: maxRounds }, (_, i) => i + 1).map((n) => (
                <NativeSelectOption key={n} value={String(n)}>
                  {n} {roundHint(n)}
                </NativeSelectOption>
              ))}
            </NativeSelect>
            <p className="text-muted-foreground text-xs">More rounds give better agreement but cost more tokens.</p>
          </div>
        </section>

        <section className="grid gap-3 sm:grid-cols-3">
          <FeatureToggle
            id="council-plan"
            icon={ListChecksIcon}
            title="Planning debate"
            text="Members propose and critique the work split before work starts."
            checked={config.plan_debate}
            onChange={(v) => setConfig((c) => ({ ...c, plan_debate: v }))}
          />
          <FeatureToggle
            id="council-peer"
            icon={HandHelpingIcon}
            title="Ask a peer"
            text="Workers can ask another member's model for help mid-task."
            checked={config.peer_help}
            onChange={(v) => setConfig((c) => ({ ...c, peer_help: v }))}
          />
          <FeatureToggle
            id="council-crosscheck"
            icon={ShieldCheckIcon}
            title="Cross-check findings"
            text="A different model reviews every finding; untriaged ones are marked confirmed or false positive."
            checked={config.cross_check}
            onChange={(v) => setConfig((c) => ({ ...c, cross_check: v }))}
          />
        </section>

        {config.enabled && (
          <Alert>
            <CircleAlertIcon />
            <AlertTitle>Expect higher token use</AlertTitle>
            <AlertDescription>
              Every debate round, peer question and cross-check is an extra model call. With {config.debate_rounds}{" "}
              round
              {config.debate_rounds === 1 ? "" : "s"}, plan on roughly {config.debate_rounds <= 2 ? "1.5–2×" : "2–3×"}{" "}
              the tokens of a normal run.
            </AlertDescription>
          </Alert>
        )}
      </CardContent>
      <CardFooter className="justify-end gap-2">
        <Button variant="ghost" disabled={!dirty || saving} onClick={() => setConfig(saved)}>
          Reset
        </Button>
        <Button disabled={!dirty || saving} onClick={() => void save()}>
          {saving ? "Saving…" : "Save council"}
        </Button>
      </CardFooter>
    </Card>
  );
}

function FeatureToggle(props: {
  id: string;
  icon: React.ComponentType<{ className?: string }>;
  title: string;
  text: string;
  checked: boolean;
  onChange: (v: boolean) => void;
}) {
  const Icon = props.icon;
  return (
    <div className="flex items-start gap-3 rounded-lg border p-3">
      <Icon className="mt-0.5 size-4 shrink-0 text-muted-foreground" aria-hidden="true" />
      <div className="min-w-0 flex-1">
        <Label htmlFor={props.id} className="font-medium text-sm">
          {props.title}
        </Label>
        <p className="mt-0.5 text-muted-foreground text-xs">{props.text}</p>
      </div>
      <Switch id={props.id} checked={props.checked} onCheckedChange={props.onChange} />
    </div>
  );
}

// ---- Discussion ----------------------------------------------------------------

function CouncilDiscussion({ taskId }: { taskId: string }) {
  const [messages, setMessages] = React.useState<CouncilMessage[] | null>(null);
  const [filter, setFilter] = React.useState<ThreadFilter>("all");
  const [error, setError] = React.useState("");
  const lastId = React.useRef(0);

  React.useEffect(() => {
    let disposed = false;
    let timer: ReturnType<typeof setTimeout>;
    lastId.current = 0;
    setMessages(null);
    async function poll() {
      try {
        const batch = await api.councilMessages(taskId, lastId.current);
        if (disposed) return;
        if (batch.length > 0) {
          lastId.current = batch[batch.length - 1].id;
          setMessages((prev) => [...(prev ?? []), ...batch]);
        } else {
          setMessages((prev) => prev ?? []);
        }
        setError("");
      } catch (e: unknown) {
        if (!disposed) setError(e instanceof Error ? e.message : String(e));
      } finally {
        if (!disposed) timer = setTimeout(poll, POLL_MS);
      }
    }
    void poll();
    return () => {
      disposed = true;
      clearTimeout(timer);
    };
  }, [taskId]);

  const colorOf = React.useMemo(() => {
    const map = new Map<string, string>();
    for (const m of messages ?? []) {
      const key = m.profile_id ? `p${m.profile_id}` : m.author;
      if (!map.has(key)) map.set(key, MEMBER_COLORS[map.size % MEMBER_COLORS.length]);
    }
    return (m: CouncilMessage) =>
      m.profile_id || m.kind !== "verdict"
        ? map.get(m.profile_id ? `p${m.profile_id}` : m.author)
        : "border-l-foreground";
  }, [messages]);

  // Group into threads, newest activity first; messages inside a thread stay in order.
  const threads = React.useMemo(() => {
    const groups = new Map<string, CouncilMessage[]>();
    for (const m of messages ?? []) {
      if (filter !== "all" && threadKind(m.thread) !== filter) continue;
      const list = groups.get(m.thread) ?? [];
      list.push(m);
      groups.set(m.thread, list);
    }
    return [...groups.entries()].sort((a, b) => b[1][b[1].length - 1].id - a[1][a[1].length - 1].id);
  }, [messages, filter]);

  const counts = React.useMemo(() => {
    const c: Record<ThreadFilter, Set<string>> = {
      all: new Set(),
      plan: new Set(),
      finding: new Set(),
      peer: new Set(),
    };
    for (const m of messages ?? []) {
      c.all.add(m.thread);
      c[threadKind(m.thread)].add(m.thread);
    }
    return c;
  }, [messages]);

  return (
    <section className="flex flex-col gap-3" aria-labelledby="council-discussion-title">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <h2 id="council-discussion-title" className="flex items-center gap-2 font-semibold text-base">
          <MessagesSquareIcon className="size-4" aria-hidden="true" /> Discussion
        </h2>
        <fieldset className="flex flex-wrap gap-1.5" aria-label="Filter discussion">
          {FILTERS.map((f) => {
            const Icon = f.icon;
            return (
              <Button
                key={f.value}
                size="sm"
                variant={filter === f.value ? "secondary" : "ghost"}
                onClick={() => setFilter(f.value)}
                aria-pressed={filter === f.value}
              >
                <Icon className="size-3.5" aria-hidden="true" />
                {f.label}
                <span className="text-muted-foreground text-xs">{counts[f.value].size}</span>
              </Button>
            );
          })}
        </fieldset>
      </div>

      {error && (
        <Alert variant="destructive">
          <CircleAlertIcon />
          <AlertDescription>{error}</AlertDescription>
        </Alert>
      )}

      {messages === null && <Skeleton className="h-40 w-full" />}
      {messages !== null && threads.length === 0 && (
        <Empty className="border">
          <EmptyHeader>
            <EmptyTitle>{messages.length === 0 ? "No discussion yet" : "Nothing in this view"}</EmptyTitle>
            <EmptyDescription>
              {messages.length === 0
                ? "Once the council is on and the task runs, the planning debate, help requests and finding cross-checks appear here live."
                : "Try another filter."}
            </EmptyDescription>
          </EmptyHeader>
        </Empty>
      )}
      {threads.map(([thread, list]) => (
        <Thread key={thread} thread={thread} messages={list} colorOf={colorOf} />
      ))}
    </section>
  );
}

function Thread({
  thread,
  messages,
  colorOf,
}: {
  thread: string;
  messages: CouncilMessage[];
  colorOf: (m: CouncilMessage) => string | undefined;
}) {
  const verdict = [...messages].reverse().find((m) => m.kind === "verdict")?.metadata?.verdict;
  const decided = messages.some((m) => m.kind === "decision");
  const style = verdict ? VERDICT_STYLE[verdict] : undefined;
  return (
    <Card className="gap-0 py-0">
      <CardHeader className="flex flex-row flex-wrap items-center justify-between gap-2 border-b py-3">
        <CardTitle className="text-sm">{threadTitle(thread, messages[0])}</CardTitle>
        <div className="flex items-center gap-2">
          {style && <Badge className={style.className}>{style.label}</Badge>}
          {thread === "plan" && (
            <Badge variant={decided ? "default" : "outline"}>{decided ? "Plan agreed" : "In debate"}</Badge>
          )}
          <span className="text-muted-foreground text-xs">
            {messages.length} message{messages.length === 1 ? "" : "s"}
          </span>
        </div>
      </CardHeader>
      <CardContent className="flex flex-col gap-3 py-4">
        {messages.map((m) => (
          <article
            key={m.id}
            className={`rounded-md border-l-4 bg-muted/30 px-3 py-2 ${colorOf(m) ?? "border-l-muted-foreground"}`}
          >
            <header className="mb-1 flex flex-wrap items-center gap-x-2 gap-y-1 text-xs">
              <span className="flex items-center gap-1 font-semibold text-foreground">
                {m.kind === "decision" && <GavelIcon className="size-3.5" aria-hidden="true" />}
                {m.author}
              </span>
              <Badge variant={m.kind === "error" ? "destructive" : "outline"} className="h-5 px-1.5 text-[11px]">
                {KIND_LABEL[m.kind] ?? m.kind}
              </Badge>
              {m.round > 0 && <span className="text-muted-foreground">round {m.round}</span>}
              <time className="ml-auto text-muted-foreground" dateTime={m.created_at}>
                {timeOf(m.created_at)}
              </time>
            </header>
            <div className="min-w-0 text-sm [overflow-wrap:anywhere]">
              <Markdown text={m.content} />
            </div>
          </article>
        ))}
      </CardContent>
    </Card>
  );
}
