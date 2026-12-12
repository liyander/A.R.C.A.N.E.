"use client";

import * as React from "react";

import { KeyRoundIcon, LightbulbIcon, PlusIcon, Trash2Icon, UserRoundIcon } from "lucide-react";
import { toast } from "sonner";

import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Switch } from "@/components/ui/switch";
import { Textarea } from "@/components/ui/textarea";
import { api, type TaskAccount, type TaskAccountInput, type TaskBudget, type TaskHint } from "@/lib/api";
import { cn } from "@/lib/utils";

const EMPTY: TaskAccountInput = {
  label: "",
  role: "",
  username: "",
  password: "",
  login_url: "",
  headers: {},
  notes: "",
};

function headersToText(h: Record<string, string>): string {
  return Object.entries(h)
    .map(([k, v]) => `${k}: ${v}`)
    .join("\n");
}

function textToHeaders(t: string): Record<string, string> {
  const out: Record<string, string> = {};
  for (const line of t.split("\n")) {
    const i = line.indexOf(":");
    if (i <= 0) continue;
    const k = line.slice(0, i).trim();
    const v = line.slice(i + 1).trim();
    if (k && v) out[k] = v;
  }
  return out;
}

function fmtTokens(n: number): string {
  if (n >= 1_000_000) return `${(n / 1_000_000).toFixed(n >= 10_000_000 ? 0 : 1)}M`;
  if (n >= 1_000) return `${(n / 1_000).toFixed(n >= 10_000 ? 0 : 1)}k`;
  return String(n);
}

// AccessTab: the task's test accounts (used by the agents for authenticated and
// access-control testing) and its token budget.
export function AccessTab({ taskId }: { taskId: string }) {
  return (
    <div className="grid min-w-0 gap-8 px-4 py-5 lg:grid-cols-[minmax(0,1fr)_22rem] lg:px-6">
      <div className="grid min-w-0 content-start gap-8">
        <HintsSection taskId={taskId} />
        <AccountsSection taskId={taskId} />
      </div>
      <BudgetSection taskId={taskId} />
    </div>
  );
}

function HintsSection({ taskId }: { taskId: string }) {
  const [hints, setHints] = React.useState<TaskHint[] | null>(null);
  const [text, setText] = React.useState("");
  const [saving, setSaving] = React.useState(false);

  const load = React.useCallback(async () => {
    try {
      setHints(await api.taskHints(taskId));
    } catch (e) {
      toast.error((e as Error).message);
      setHints([]);
    }
  }, [taskId]);

  React.useEffect(() => {
    void load();
  }, [load]);

  async function add(e: React.FormEvent) {
    e.preventDefault();
    if (!text.trim()) return;
    setSaving(true);
    try {
      await api.addTaskHint(taskId, text.trim());
      setText("");
      toast.success("Hint sent. The planner and new workers pick it up on their next step.");
      await load();
    } catch (err) {
      toast.error((err as Error).message);
    } finally {
      setSaving(false);
    }
  }

  async function toggle(h: TaskHint, active: boolean) {
    setHints((prev) => prev?.map((x) => (x.id === h.id ? { ...x, active } : x)) ?? prev);
    await api.setTaskHintActive(taskId, h.id, active).catch((e: Error) => {
      toast.error(e.message);
      void load();
    });
  }

  async function remove(h: TaskHint) {
    setHints((prev) => prev?.filter((x) => x.id !== h.id) ?? prev);
    await api.deleteTaskHint(taskId, h.id).catch((e: Error) => {
      toast.error(e.message);
      void load();
    });
  }

  return (
    <section aria-labelledby="hints-title" className="min-w-0">
      <h2 id="hints-title" className="mb-1 flex items-center gap-2 text-base font-semibold">
        <LightbulbIcon aria-hidden="true" className="size-4 text-primary" />
        Hints for the agents
      </h2>
      <p className="mb-3 text-sm text-muted-foreground">
        Steer a running task without restarting it: “try the /v2 API, v1 is patched”, “the admin panel is at
        /backoffice”. Active hints are added to the planner's and every new worker's instructions.
      </p>
      <form onSubmit={add} className="flex gap-2">
        <Textarea
          value={text}
          onChange={(e) => setText(e.target.value)}
          onKeyDown={(e) => {
            if (e.key === "Enter" && (e.ctrlKey || e.metaKey)) void add(e);
          }}
          rows={2}
          maxLength={2000}
          placeholder="Write a hint…"
          aria-label="New hint"
          className="min-h-0"
        />
        <Button type="submit" disabled={saving || !text.trim()} className="self-end">
          Send
        </Button>
      </form>
      {hints && hints.length > 0 && (
        <ul className="mt-3 divide-y rounded-lg border bg-card">
          {hints.map((h) => (
            <li key={h.id} className="flex items-start gap-3 px-3 py-2.5">
              <p
                className={cn(
                  "min-w-0 flex-1 text-sm whitespace-pre-wrap",
                  !h.active && "text-muted-foreground line-through",
                )}
              >
                {h.text}
              </p>
              <Switch
                checked={h.active}
                onCheckedChange={(v) => void toggle(h, v)}
                aria-label={h.active ? "Turn hint off" : "Turn hint on"}
              />
              <Button
                size="icon"
                variant="ghost"
                className="size-7"
                aria-label="Delete hint"
                onClick={() => void remove(h)}
              >
                <Trash2Icon aria-hidden="true" />
              </Button>
            </li>
          ))}
        </ul>
      )}
    </section>
  );
}

function AccountsSection({ taskId }: { taskId: string }) {
  const [accounts, setAccounts] = React.useState<TaskAccount[] | null>(null);
  const [editing, setEditing] = React.useState<TaskAccount | "new" | null>(null);

  const load = React.useCallback(async () => {
    try {
      setAccounts(await api.taskAccounts(taskId));
    } catch (e) {
      toast.error((e as Error).message);
      setAccounts([]);
    }
  }, [taskId]);

  React.useEffect(() => {
    void load();
  }, [load]);

  async function remove(a: TaskAccount) {
    if (!window.confirm(`Delete the account "${a.label}"?`)) return;
    try {
      await api.deleteTaskAccount(taskId, a.id);
      toast.success("Account deleted");
      void load();
    } catch (e) {
      toast.error((e as Error).message);
    }
  }

  return (
    <section aria-labelledby="accounts-title" className="min-w-0">
      <div className="mb-1 flex flex-wrap items-center gap-3">
        <h2 id="accounts-title" className="text-base font-semibold">
          Test accounts
        </h2>
        {accounts && <span className="num text-sm text-muted-foreground">{accounts.length}</span>}
        <Button size="sm" className="ml-auto" onClick={() => setEditing("new")} disabled={editing === "new"}>
          <PlusIcon aria-hidden="true" />
          Add account
        </Button>
      </div>
      <p className="mb-4 max-w-[70ch] text-sm text-muted-foreground">
        Agents read these with <code className="text-xs">list_test_accounts</code> to test behind the login, and use two
        or more of them with <code className="text-xs">compare_access</code> to find IDOR and broken access control. Add
        at least two accounts of the same role (for example two customers) and one of a higher role if there is one.
      </p>

      {editing === "new" && (
        <AccountForm
          taskId={taskId}
          onDone={() => {
            setEditing(null);
            void load();
          }}
          onCancel={() => setEditing(null)}
        />
      )}

      {accounts === null ? (
        <p className="text-sm text-muted-foreground">Loading…</p>
      ) : accounts.length === 0 && editing !== "new" ? (
        <div className="rounded-lg border border-dashed px-4 py-8 text-center text-sm text-muted-foreground">
          No test accounts yet. Without them the agents can only test what is reachable without logging in.
        </div>
      ) : (
        <ul className="flex flex-col gap-2">
          {accounts.map((a) =>
            editing !== "new" && editing?.id === a.id ? (
              <li key={a.id}>
                <AccountForm
                  taskId={taskId}
                  account={a}
                  onDone={() => {
                    setEditing(null);
                    void load();
                  }}
                  onCancel={() => setEditing(null)}
                />
              </li>
            ) : (
              <li
                key={a.id}
                className="flex flex-wrap items-center gap-x-4 gap-y-2 rounded-lg border bg-card px-4 py-3"
              >
                <UserRoundIcon aria-hidden="true" className="size-4 shrink-0 text-muted-foreground" />
                <div className="min-w-0 flex-1">
                  <div className="flex flex-wrap items-center gap-2">
                    <span className="font-semibold">{a.label}</span>
                    {a.role && <Badge variant="secondary">{a.role}</Badge>}
                    {Object.keys(a.headers).length > 0 ? (
                      <Badge variant="outline" className="border-emerald-500/40 text-emerald-700 dark:text-emerald-400">
                        session saved
                      </Badge>
                    ) : (
                      <Badge variant="outline" className="text-muted-foreground">
                        no session yet
                      </Badge>
                    )}
                  </div>
                  <div className="mt-0.5 truncate text-sm text-muted-foreground">
                    {a.username || "no username"}
                    {a.has_password ? " · password set" : ""}
                    {a.login_url ? ` · ${a.login_url}` : ""}
                  </div>
                </div>
                <div className="flex gap-1">
                  <Button size="sm" variant="outline" onClick={() => setEditing(a)}>
                    Edit
                  </Button>
                  <Button size="icon" variant="ghost" aria-label={`Delete ${a.label}`} onClick={() => void remove(a)}>
                    <Trash2Icon aria-hidden="true" />
                  </Button>
                </div>
              </li>
            ),
          )}
        </ul>
      )}
    </section>
  );
}

function AccountForm({
  taskId,
  account,
  onDone,
  onCancel,
}: {
  taskId: string;
  account?: TaskAccount;
  onDone: () => void;
  onCancel: () => void;
}) {
  const [form, setForm] = React.useState<TaskAccountInput>(() =>
    account
      ? {
          label: account.label,
          role: account.role,
          username: account.username,
          password: "",
          login_url: account.login_url,
          headers: account.headers,
          notes: account.notes,
        }
      : EMPTY,
  );
  const [headersText, setHeadersText] = React.useState(() => headersToText(account?.headers ?? {}));
  const [saving, setSaving] = React.useState(false);
  const uid = React.useId();
  const set = (k: keyof TaskAccountInput) => (e: React.ChangeEvent<HTMLInputElement | HTMLTextAreaElement>) =>
    setForm((f) => ({ ...f, [k]: e.target.value }));

  async function save(e: React.FormEvent) {
    e.preventDefault();
    if (!form.label.trim()) {
      toast.error("Give the account a label, for example customer-a");
      return;
    }
    setSaving(true);
    try {
      await api.saveTaskAccount(taskId, { ...form, headers: textToHeaders(headersText) }, account?.id);
      toast.success(account ? "Account updated" : "Account added");
      onDone();
    } catch (err) {
      toast.error((err as Error).message);
    } finally {
      setSaving(false);
    }
  }

  return (
    <form onSubmit={save} className="mb-3 grid gap-3 rounded-lg border border-primary/40 bg-card p-4 sm:grid-cols-2">
      <div className="grid gap-1.5">
        <Label htmlFor={`${uid}-label`}>Label</Label>
        <Input id={`${uid}-label`} value={form.label} onChange={set("label")} placeholder="customer-a" autoFocus />
      </div>
      <div className="grid gap-1.5">
        <Label htmlFor={`${uid}-role`}>Role</Label>
        <Input id={`${uid}-role`} value={form.role} onChange={set("role")} placeholder="customer, admin, viewer…" />
      </div>
      <div className="grid gap-1.5">
        <Label htmlFor={`${uid}-user`}>Username or email</Label>
        <Input id={`${uid}-user`} value={form.username} onChange={set("username")} autoComplete="off" />
      </div>
      <div className="grid gap-1.5">
        <Label htmlFor={`${uid}-pass`}>Password</Label>
        <Input
          id={`${uid}-pass`}
          type="password"
          value={form.password}
          onChange={set("password")}
          autoComplete="new-password"
          placeholder={account?.has_password ? "Leave blank to keep the saved password" : ""}
        />
      </div>
      <div className="grid gap-1.5 sm:col-span-2">
        <Label htmlFor={`${uid}-login`}>Login page</Label>
        <Input
          id={`${uid}-login`}
          value={form.login_url}
          onChange={set("login_url")}
          placeholder="https://app.example.com/login"
        />
      </div>
      <div className="grid gap-1.5 sm:col-span-2">
        <Label htmlFor={`${uid}-headers`}>Session headers (optional)</Label>
        <Textarea
          id={`${uid}-headers`}
          value={headersText}
          onChange={(e) => setHeadersText(e.target.value)}
          rows={3}
          className="font-mono text-sm"
          placeholder={"Cookie: session=…\nAuthorization: Bearer …"}
        />
        <p className="text-xs text-muted-foreground">
          One header per line. Agents fill this in themselves after logging in; paste a session here to skip the login.
        </p>
      </div>
      <div className="grid gap-1.5 sm:col-span-2">
        <Label htmlFor={`${uid}-notes`}>Notes for the agents</Label>
        <Textarea
          id={`${uid}-notes`}
          value={form.notes}
          onChange={set("notes")}
          rows={2}
          placeholder="Owns order #1042 and invoice INV-77. MFA code is always 000000 in staging."
        />
      </div>
      <div className="flex gap-2 sm:col-span-2">
        <Button type="submit" disabled={saving}>
          <KeyRoundIcon aria-hidden="true" />
          {saving ? "Saving…" : account ? "Save account" : "Add account"}
        </Button>
        <Button type="button" variant="ghost" onClick={onCancel}>
          Cancel
        </Button>
      </div>
    </form>
  );
}

const BUDGET_PRESETS = [500_000, 2_000_000, 5_000_000, 20_000_000];

function BudgetSection({ taskId }: { taskId: string }) {
  const [budget, setBudget] = React.useState<TaskBudget | null>(null);
  const [value, setValue] = React.useState("");
  const [saving, setSaving] = React.useState(false);
  const uid = React.useId();

  const load = React.useCallback(async () => {
    try {
      const b = await api.taskBudget(taskId);
      setBudget(b);
      setValue(b.token_budget > 0 ? String(b.token_budget) : "");
    } catch (e) {
      toast.error((e as Error).message);
    }
  }, [taskId]);

  React.useEffect(() => {
    void load();
    const t = window.setInterval(() => {
      api
        .taskBudget(taskId)
        .then(setBudget)
        .catch(() => undefined);
    }, 15000);
    return () => window.clearInterval(t);
  }, [load, taskId]);

  async function save(tokens: number) {
    setSaving(true);
    try {
      const b = await api.setTaskBudget(taskId, tokens);
      setBudget(b);
      setValue(b.token_budget > 0 ? String(b.token_budget) : "");
      toast.success(tokens > 0 ? `Budget set to ${fmtTokens(tokens)} tokens` : "Budget removed");
    } catch (e) {
      toast.error((e as Error).message);
    } finally {
      setSaving(false);
    }
  }

  const used = budget?.tokens_used ?? 0;
  const limit = budget?.token_budget ?? 0;
  const pct = limit > 0 ? Math.min(100, Math.round((used / limit) * 100)) : 0;

  return (
    <section aria-labelledby="budget-title" className="min-w-0">
      <h2 id="budget-title" className="mb-1 text-base font-semibold">
        Token budget
      </h2>
      <p className="mb-4 text-sm text-muted-foreground">
        When the task has used this many tokens it pauses itself, so a stuck run can't burn through your quota. Resume
        it after raising the budget.
      </p>
      <div className="rounded-lg border bg-card p-4">
        <div className="flex items-baseline justify-between gap-3">
          <span className="text-sm text-muted-foreground">Used</span>
          <span className="num text-lg font-semibold">
            {fmtTokens(used)}
            {limit > 0 && <span className="text-sm font-normal text-muted-foreground"> / {fmtTokens(limit)}</span>}
          </span>
        </div>
        {limit > 0 && (
          <div
            className="mt-2 h-2 overflow-hidden rounded-full bg-muted"
            role="progressbar"
            aria-label="Budget used"
            aria-valuenow={pct}
            aria-valuemin={0}
            aria-valuemax={100}
          >
            <div
              className={cn(
                "h-full rounded-full",
                pct >= 100 ? "bg-red-500" : pct >= 80 ? "bg-amber-500" : "bg-primary",
              )}
              style={{ width: `${pct}%` }}
            />
          </div>
        )}
        {budget && budget.tokens_used > 0 && (
          <div className="mt-3 flex items-baseline justify-between gap-3 border-t pt-3">
            <span className="text-sm text-muted-foreground">Per finding</span>
            <span className="num text-sm">
              {budget.findings ? (
                <>
                  {fmtTokens(budget.tokens_per_finding ?? 0)}{" "}
                  <span className="text-muted-foreground">
                    ({budget.findings} finding{budget.findings === 1 ? "" : "s"})
                  </span>
                </>
              ) : (
                <span className="text-muted-foreground">no findings yet</span>
              )}
            </span>
          </div>
        )}
        {budget?.tripped_at && (
          <p className="mt-2 text-sm text-red-700 dark:text-red-400">
            Budget reached — the task was paused. Raise the budget, then resume the task.
          </p>
        )}
        <form
          className="mt-4 grid gap-1.5"
          onSubmit={(e) => {
            e.preventDefault();
            void save(Math.max(0, Math.floor(Number(value) || 0)));
          }}
        >
          <Label htmlFor={`${uid}-budget`}>Limit in tokens (empty = no limit)</Label>
          <div className="flex gap-2">
            <Input
              id={`${uid}-budget`}
              inputMode="numeric"
              value={value}
              onChange={(e) => setValue(e.target.value.replace(/[^0-9]/g, ""))}
              placeholder="No limit"
              className="num"
            />
            <Button type="submit" disabled={saving}>
              Save
            </Button>
          </div>
          <div className="mt-1 flex flex-wrap gap-1.5">
            {BUDGET_PRESETS.map((n) => (
              <Button key={n} type="button" size="sm" variant="outline" disabled={saving} onClick={() => void save(n)}>
                {fmtTokens(n)}
              </Button>
            ))}
            {limit > 0 && (
              <Button type="button" size="sm" variant="ghost" disabled={saving} onClick={() => void save(0)}>
                Remove limit
              </Button>
            )}
          </div>
        </form>
      </div>
    </section>
  );
}
