"use client";

import * as React from "react";

import {
  ArrowUpIcon,
  BotIcon,
  ExternalLinkIcon,
  ListOrderedIcon,
  Loader2Icon,
  PlusIcon,
  SlashIcon,
  SquareIcon,
  XIcon,
} from "lucide-react";
import { toast } from "sonner";

import { Transcript } from "@/components/transcript";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { Textarea } from "@/components/ui/textarea";
import { mergeActivities } from "@/lib/activity-merge";
import { api, type QueuedMessage } from "@/lib/api";
import { getLocalStorageValue, setLocalStorageValue } from "@/lib/local-storage.client";
import type { Activity, SkillItem, Task } from "@/lib/types";
import { cn } from "@/lib/utils";

export const REVERSER_AGENT = "reverser";
const CONV_MAP_KEY = "arcane.reverse.conversations";
const TASK_KEY = "arcane.reverse.task";

// Built-in commands expand into full instructions before sending, so the
// transcript shows exactly what the agent was asked.
const COMMANDS: { name: string; hint: string; prompt: (file: string) => string }[] = [
  {
    name: "triage",
    hint: "First look: what this file is and where to dig",
    prompt: (f) =>
      `Triage ${f}: run re_analyze, then tell me what it is, how it was built, its hardening, the most interesting strings and imports, and the 3-5 places most worth reverse engineering next, with addresses or function names.`,
  },
  {
    name: "secrets",
    hint: "Hunt for keys, tokens, passwords and endpoints",
    prompt: (f) =>
      `Hunt for hardcoded secrets in ${f}: API keys, tokens, passwords, private keys, credentials in URLs, and internal or undocumented endpoints. Use re_strings with categories and searches, confirm each hit, and say where it is used if you can find the code that references it.`,
  },
  {
    name: "vulns",
    hint: "Look for exploitable weaknesses",
    prompt: (f) =>
      `Review ${f} for exploitable weaknesses: dangerous calls with attacker-controlled input, weak or homemade crypto, authentication, license or integrity checks that can be bypassed, missing hardening, and (for Android) exported components, deep links and WebView bridges. Rank what you find by impact and give the evidence for each.`,
  },
  {
    name: "explain",
    hint: "Explain the function on screen",
    prompt: () =>
      "Explain the function I am looking at (see the page context): what it does, its inputs and outputs, the branches that matter and the calls it makes. Then write short pseudo-code for it.",
  },
  {
    name: "auth",
    hint: "Find authentication / license / integrity checks",
    prompt: (f) =>
      `Find the authentication, license, root/jailbreak or integrity checks in ${f}. For each: where it is (function and address), what it compares against, and how it could be bypassed or patched.`,
  },
  {
    name: "network",
    hint: "Map the network surface: hosts, APIs, protocols",
    prompt: (f) =>
      `Map the network behaviour of ${f}: hosts, URLs and API paths, protocols and libraries used, headers or auth schemes, certificate pinning, and where requests are built. Produce a list of endpoints I can test.`,
  },
];

function readMap(): Record<string, number> {
  try {
    return JSON.parse(getLocalStorageValue(CONV_MAP_KEY) ?? "{}") as Record<string, number>;
  } catch {
    return {};
  }
}

function writeMap(m: Record<string, number>) {
  setLocalStorageValue(CONV_MAP_KEY, JSON.stringify(m));
}

export interface ReverseAIPanelProps {
  file: { path: string; name: string };
  /** What the page shows right now; sent to the agent only (never in the transcript). */
  context: () => string;
  /** A prompt from an "Ask AI" button on the page. Changing `n` sends `text`. */
  ask?: { text: string; n: number } | null;
}

export function ReverseAIPanel({ file, context, ask }: ReverseAIPanelProps) {
  const [convId, setConvId] = React.useState<number | null>(null);
  const [messages, setMessages] = React.useState<Activity[]>([]);
  const [queue, setQueue] = React.useState<QueuedMessage[]>([]);
  const [running, setRunning] = React.useState(false);
  const [input, setInput] = React.useState("");
  const [sending, setSending] = React.useState(false);
  const [error, setError] = React.useState("");
  const [skills, setSkills] = React.useState<SkillItem[]>([]);
  const [tasks, setTasks] = React.useState<Task[]>([]);
  const [taskId, setTaskId] = React.useState<string>(() => getLocalStorageValue(TASK_KEY) ?? "none");
  const [menuIndex, setMenuIndex] = React.useState(0);
  const cursorRef = React.useRef(0);
  const scrollRef = React.useRef<HTMLDivElement>(null);
  const atBottom = React.useRef(true);

  React.useEffect(() => {
    api
      .skills()
      .then(setSkills)
      .catch(() => setSkills([]));
    api
      .tasks()
      .then((r) => setTasks(r.tasks))
      .catch(() => setTasks([]));
  }, []);

  // One conversation per file, remembered in this browser.
  const openConversation = React.useCallback(
    async (fresh: boolean) => {
      setError("");
      setMessages([]);
      setQueue([]);
      setRunning(false);
      cursorRef.current = 0;
      const map = readMap();
      let id = fresh ? undefined : map[file.path];
      if (id) {
        try {
          const r = await api.conversationHistory(id, 0, 200);
          setMessages(r.items);
          cursorRef.current = r.cursor;
          setRunning(r.running);
          setQueue(r.queue);
          setConvId(id);
          return;
        } catch {
          id = undefined; // deleted elsewhere: start a new one
        }
      }
      try {
        const c = await api.createConversation(REVERSER_AGENT, `RE · ${file.name}`);
        map[file.path] = c.id;
        writeMap(map);
        setConvId(c.id);
      } catch (e) {
        setConvId(null);
        setError((e as Error).message);
      }
    },
    [file.path, file.name],
  );

  React.useEffect(() => {
    void openConversation(false);
  }, [openConversation]);

  // Poll while a turn runs or messages wait in the queue.
  React.useEffect(() => {
    if (!convId || (!running && queue.length === 0)) return;
    let live = true;
    let timer: ReturnType<typeof setTimeout>;
    const tick = async () => {
      let keep = true;
      try {
        const r = await api.conversationMessages(convId, cursorRef.current);
        if (!live) return;
        if (r.items.length) setMessages((prev) => mergeActivities(prev, r.items));
        cursorRef.current = Math.max(cursorRef.current, r.cursor);
        setRunning(r.running);
        setQueue(r.queue);
        keep = r.running || r.queue.length > 0;
      } catch {
        /* transient: keep polling */
      } finally {
        if (live && keep) timer = setTimeout(() => void tick(), 1000);
      }
    };
    void tick();
    return () => {
      live = false;
      clearTimeout(timer);
    };
  }, [convId, running, queue.length]);

  // Stick to the bottom unless the user scrolled up.
  // biome-ignore lint/correctness/useExhaustiveDependencies: new messages intentionally re-anchor the scroll.
  React.useLayoutEffect(() => {
    const el = scrollRef.current;
    if (el && atBottom.current) el.scrollTop = el.scrollHeight;
  }, [messages, queue]);

  const linkedTask = tasks.find((t) => t.id === taskId);

  const buildContext = React.useCallback(() => {
    let c = context();
    if (linkedTask) {
      c += `\nLinked task: #${linkedTask.id} ${linkedTask.name || linkedTask.description.slice(0, 80)}. When findings, endpoints or keys matter for this task, use the task tools with task id ${linkedTask.id} (for example add_task_hint or list_task_findings).`;
    }
    return c;
  }, [context, linkedTask]);

  const send = React.useCallback(
    async (raw: string) => {
      let text = raw.trim();
      if (!text || !convId) return;
      if (text === "/new") {
        setInput("");
        void openConversation(true);
        return;
      }
      const cmd = text.match(/^\/([\w-]+)\s*([\s\S]*)$/);
      const builtin = cmd ? COMMANDS.find((c) => c.name === cmd[1]) : undefined;
      if (builtin && cmd) {
        text = builtin.prompt(file.path) + (cmd[2] ? `\n\n${cmd[2]}` : "");
      }
      setSending(true);
      try {
        const r = await api.sendConversationMessage(convId, text, undefined, { queue: true, context: buildContext() });
        setInput("");
        atBottom.current = true;
        if (r.status === "queued") {
          toast.message(`Queued (#${r.position}): runs when the agent finishes`);
          setQueue((q) => [...q, { id: r.queue_id ?? Date.now(), text, created_at: new Date().toISOString() }]);
        } else {
          setRunning(true);
        }
      } catch (e) {
        toast.error((e as Error).message);
      } finally {
        setSending(false);
      }
    },
    [convId, buildContext, file.path, openConversation],
  );

  // "Ask AI" buttons elsewhere on the page.
  const lastAsk = React.useRef(0);
  React.useEffect(() => {
    if (ask && ask.n !== lastAsk.current && convId) {
      lastAsk.current = ask.n;
      void send(ask.text);
    }
  }, [ask, convId, send]);

  async function stop(clear: boolean) {
    if (!convId) return;
    try {
      await api.stopConversation(convId, clear);
      if (clear) setQueue([]);
    } catch (e) {
      toast.error((e as Error).message);
    }
  }

  async function unqueue(qid: number) {
    if (!convId) return;
    try {
      setQueue(await api.deleteQueuedMessage(convId, qid));
    } catch (e) {
      toast.error((e as Error).message);
    }
  }

  // Slash menu: built-in commands, then skills.
  const slash = input.startsWith("/") && !input.includes(" ") ? input.slice(1).toLowerCase() : null;
  const menu =
    slash === null
      ? []
      : [
          ...COMMANDS.map((c) => ({ name: c.name, hint: c.hint, kind: "command" as const })),
          { name: "new", hint: "Start a new conversation for this file", kind: "command" as const },
          ...skills.map((s) => ({ name: s.name, hint: s.description ?? "", kind: "skill" as const })),
        ].filter((m) => m.name.toLowerCase().includes(slash));
  React.useEffect(() => setMenuIndex(0), []);

  function pick(name: string) {
    setInput(`/${name} `);
  }

  return (
    <aside aria-label="AI assistant" className="flex min-h-0 min-w-0 flex-col rounded-lg border bg-card">
      <div className="flex items-center gap-2 border-b px-3 py-2">
        <BotIcon aria-hidden="true" className="size-4 text-primary" />
        <h2 className="font-semibold text-sm">AI assistant</h2>
        {running ? (
          <Badge variant="secondary" className="gap-1">
            <Loader2Icon aria-hidden="true" className="size-3 animate-spin" /> working
          </Badge>
        ) : null}
        <div className="ml-auto flex items-center gap-1">
          <Button
            size="icon"
            variant="ghost"
            className="size-7"
            aria-label="New conversation"
            title="New conversation"
            onClick={() => void openConversation(true)}
          >
            <PlusIcon aria-hidden="true" />
          </Button>
          {convId ? (
            <Button size="icon" variant="ghost" className="size-7" asChild>
              <a href={`/chat?c=${convId}`} aria-label="Open in Chat" title="Open in Chat">
                <ExternalLinkIcon aria-hidden="true" />
              </a>
            </Button>
          ) : null}
        </div>
      </div>

      <div className="flex items-center gap-2 border-b px-3 py-1.5 text-xs">
        <span className="text-muted-foreground">Task</span>
        <Select
          value={taskId}
          onValueChange={(v) => {
            setTaskId(v);
            setLocalStorageValue(TASK_KEY, v);
          }}
        >
          <SelectTrigger size="sm" className="h-7 min-w-0 flex-1 text-xs" aria-label="Linked task">
            <SelectValue placeholder="No task" />
          </SelectTrigger>
          <SelectContent>
            <SelectItem value="none">No linked task</SelectItem>
            {tasks.map((t) => (
              <SelectItem key={t.id} value={t.id}>
                #{t.id} {t.name || t.description.slice(0, 50)}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
      </div>

      <div
        ref={scrollRef}
        className="min-h-0 flex-1 overflow-y-auto px-3 py-3"
        onScroll={(e) => {
          const el = e.currentTarget;
          atBottom.current = el.scrollTop + el.clientHeight >= el.scrollHeight - 60;
        }}
      >
        {error ? (
          <p className="text-destructive text-sm">{error}</p>
        ) : messages.length === 0 && !running ? (
          <div className="grid gap-3 text-muted-foreground text-sm">
            <p>
              Ask about <span className="font-mono text-foreground">{file.name}</span>. The assistant sees what you are
              looking at, uses the <code className="text-xs">re_*</code> tools, the shell, your tasks and every skill.
            </p>
            <div className="grid gap-1.5">
              {COMMANDS.slice(0, 4).map((c) => (
                <button
                  key={c.name}
                  type="button"
                  onClick={() => void send(`/${c.name}`)}
                  className="rounded-md border px-3 py-2 text-left hover:bg-accent"
                >
                  <span className="font-mono text-foreground text-xs">/{c.name}</span>
                  <span className="block text-xs">{c.hint}</span>
                </button>
              ))}
            </div>
            <p className="text-xs">
              Type <kbd className="rounded border px-1">/</kbd> for commands and skills. Messages sent while the agent
              works wait in a queue.
            </p>
          </div>
        ) : convId ? (
          <Transcript
            activity={messages}
            live={running}
            chat
            fetchDetail={(seq) => api.conversationMsgDetail(convId, seq)}
          />
        ) : null}
      </div>

      {queue.length > 0 && (
        <div className="border-t px-3 py-2">
          <div className="mb-1 flex items-center gap-2 text-muted-foreground text-xs">
            <ListOrderedIcon aria-hidden="true" className="size-3.5" />
            Queued ({queue.length})
            <button
              type="button"
              className="ml-auto hover:text-foreground"
              onClick={() => {
                if (convId)
                  void api
                    .clearConversationQueue(convId)
                    .then(() => setQueue([]))
                    .catch((e: Error) => toast.error(e.message));
              }}
            >
              Clear
            </button>
          </div>
          <ol className="grid max-h-28 gap-1 overflow-y-auto">
            {queue.map((q, i) => (
              <li key={q.id} className="flex items-start gap-2 rounded bg-muted/50 px-2 py-1 text-xs">
                <span className="text-muted-foreground">{i + 1}.</span>
                <span className="min-w-0 flex-1 truncate" title={q.text}>
                  {q.text}
                </span>
                <button
                  type="button"
                  aria-label="Remove from queue"
                  className="text-muted-foreground hover:text-foreground"
                  onClick={() => void unqueue(q.id)}
                >
                  <XIcon aria-hidden="true" className="size-3.5" />
                </button>
              </li>
            ))}
          </ol>
        </div>
      )}

      <form
        className="relative border-t p-2"
        onSubmit={(e) => {
          e.preventDefault();
          void send(input);
        }}
      >
        {menu.length > 0 && (
          <ul
            aria-label="Commands and skills"
            className="absolute right-2 bottom-full left-2 z-20 mb-1 max-h-64 overflow-y-auto rounded-md border bg-popover p-1 shadow-md"
          >
            {menu.map((m, i) => (
              <li key={`${m.kind}-${m.name}`}>
                <button
                  type="button"
                  aria-current={i === menuIndex}
                  onMouseDown={(e) => {
                    e.preventDefault();
                    pick(m.name);
                  }}
                  className={cn(
                    "flex w-full items-baseline gap-2 rounded px-2 py-1.5 text-left text-xs hover:bg-accent",
                    i === menuIndex && "bg-accent",
                  )}
                >
                  <span className="font-mono">/{m.name}</span>
                  <span className="min-w-0 flex-1 truncate text-muted-foreground">{m.hint}</span>
                  <span className="text-[10px] text-muted-foreground uppercase">{m.kind}</span>
                </button>
              </li>
            ))}
          </ul>
        )}
        <Textarea
          value={input}
          onChange={(e) => setInput(e.target.value)}
          onKeyDown={(e) => {
            if (menu.length > 0) {
              if (e.key === "ArrowDown" || e.key === "ArrowUp") {
                e.preventDefault();
                setMenuIndex((i) => (i + (e.key === "ArrowDown" ? 1 : menu.length - 1)) % menu.length);
                return;
              }
              if (
                e.key === "Tab" ||
                (e.key === "Enter" && !e.shiftKey && menu[menuIndex] && `/${menu[menuIndex].name}` !== input)
              ) {
                e.preventDefault();
                pick(menu[menuIndex].name);
                return;
              }
            }
            if (e.key === "Enter" && !e.shiftKey && !e.nativeEvent.isComposing) {
              e.preventDefault();
              void send(input);
            }
          }}
          placeholder={
            running
              ? "The agent is working. New messages are queued…"
              : "Ask about this file, or type / for commands and skills"
          }
          aria-label="Message the AI assistant"
          rows={3}
          className="min-h-20 resize-none pr-24 text-sm"
          disabled={!convId}
        />
        <div className="absolute right-4 bottom-4 flex items-center gap-1">
          <Button
            type="button"
            size="icon"
            variant="ghost"
            className="size-7"
            aria-label="Commands and skills"
            title="Commands and skills"
            onClick={() => setInput("/")}
          >
            <SlashIcon aria-hidden="true" />
          </Button>
          {running ? (
            <Button
              type="button"
              size="icon"
              variant="outline"
              className="size-7"
              aria-label="Stop the current reply"
              title="Stop the current reply (queued messages still run)"
              onClick={() => void stop(false)}
            >
              <SquareIcon aria-hidden="true" className="fill-current" />
            </Button>
          ) : null}
          <Button
            type="submit"
            size="icon"
            className="size-7"
            disabled={!input.trim() || sending || !convId}
            aria-label={running ? "Add to queue" : "Send"}
          >
            {sending ? <Loader2Icon aria-hidden="true" className="animate-spin" /> : <ArrowUpIcon aria-hidden="true" />}
          </Button>
        </div>
      </form>
    </aside>
  );
}
