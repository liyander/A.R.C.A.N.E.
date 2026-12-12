"use client";

import * as React from "react";

import Link from "next/link";

import { BookMarkedIcon, PlusIcon, SearchIcon, Trash2Icon } from "lucide-react";
import { toast } from "sonner";

import { Markdown } from "@/components/markdown";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Textarea } from "@/components/ui/textarea";
import { api, type Playbook, type PlaybookInput } from "@/lib/api";
import { cn } from "@/lib/utils";

const BLANK: PlaybookInput = {
  title: "",
  vulnclass: "",
  tags: [],
  when_to_use: "",
  steps: "1. \n2. \n3. \n\n**Success indicator:** ",
};

function fmtDate(s: string): string {
  const d = new Date(s);
  return Number.isNaN(d.getTime()) ? "" : d.toLocaleDateString();
}

export default function PlaybooksPage() {
  const [items, setItems] = React.useState<Playbook[] | null>(null);
  const [query, setQuery] = React.useState("");
  const [selected, setSelected] = React.useState<number | "new" | null>(null);
  const [editing, setEditing] = React.useState(false);

  const load = React.useCallback(async (q: string) => {
    try {
      setItems(await api.playbooks(q));
    } catch (e) {
      toast.error((e as Error).message);
      setItems([]);
    }
  }, []);

  React.useEffect(() => {
    const id = Number(new URLSearchParams(window.location.search).get("id"));
    if (id > 0) setSelected(id);
  }, []);

  React.useEffect(() => {
    const t = window.setTimeout(() => void load(query), 200);
    return () => window.clearTimeout(t);
  }, [load, query]);

  React.useEffect(() => {
    if (selected === null && items && items.length > 0) setSelected(items[0].id);
  }, [items, selected]);

  const current = typeof selected === "number" ? items?.find((p) => p.id === selected) : undefined;

  async function remove(p: Playbook) {
    if (!window.confirm(`Delete the playbook "${p.title}"?`)) return;
    try {
      await api.deletePlaybook(p.id);
      toast.success("Playbook deleted");
      setSelected(null);
      void load(query);
    } catch (e) {
      toast.error((e as Error).message);
    }
  }

  return (
    <div className="flex min-w-0 flex-1 flex-col gap-4">
      <header className="page-header">
        <div>
          <h1 className="page-title">Playbooks</h1>
          <p className="page-description">
            Techniques that proved real vulnerabilities. Agents search this library with{" "}
            <code className="text-xs">find_playbooks</code> before testing an area, and save new ones with{" "}
            <code className="text-xs">save_playbook</code> when something works. Use “Save as playbook” on a finding to add
            one yourself.
          </p>
        </div>
        <Button
          onClick={() => {
            setSelected("new");
            setEditing(true);
          }}
        >
          <PlusIcon aria-hidden="true" />
          New playbook
        </Button>
      </header>

      <div className="grid min-h-0 min-w-0 flex-1 gap-4 lg:grid-cols-[22rem_minmax(0,1fr)]">
        <aside aria-label="Playbook list" className="flex min-w-0 flex-col gap-2">
          <div className="relative">
            <SearchIcon
              aria-hidden="true"
              className="pointer-events-none absolute top-1/2 left-3 size-4 -translate-y-1/2 text-muted-foreground"
            />
            <Input
              type="search"
              value={query}
              onChange={(e) => setQuery(e.target.value)}
              placeholder="Search: idor, jwt, wordpress…"
              aria-label="Search playbooks"
              className="pl-9"
            />
          </div>
          {items === null ? (
            <p className="text-sm text-muted-foreground">Loading…</p>
          ) : items.length === 0 ? (
            <div className="rounded-lg border border-dashed px-4 py-8 text-center text-sm text-muted-foreground">
              {query ? "No playbook matches." : "No playbooks yet. They appear as agents prove techniques, or when you save a finding as one."}
            </div>
          ) : (
            <ul className="flex flex-col gap-1">
              {items.map((p) => (
                <li key={p.id}>
                  <button
                    type="button"
                    onClick={() => {
                      setSelected(p.id);
                      setEditing(false);
                    }}
                    aria-current={selected === p.id ? "true" : undefined}
                    className={cn(
                      "w-full rounded-md border border-transparent px-3 py-2.5 text-left transition-colors hover:bg-accent focus-visible:outline-2",
                      selected === p.id && "border-border bg-card shadow-[inset_3px_0_0_var(--primary)]",
                    )}
                  >
                    <span className="block truncate font-medium">{p.title}</span>
                    <span className="mt-0.5 flex items-center gap-2 text-xs text-muted-foreground">
                      {p.vulnclass && <span className="num">{p.vulnclass}</span>}
                      <span>used {p.uses}×</span>
                      <span className="ml-auto">{p.created_by}</span>
                    </span>
                  </button>
                </li>
              ))}
            </ul>
          )}
        </aside>

        <section aria-label="Playbook" className="min-w-0 rounded-lg border bg-card p-5">
          {selected === "new" || (editing && current) ? (
            <PlaybookEditor
              playbook={selected === "new" ? undefined : current}
              onSaved={(p) => {
                setEditing(false);
                setSelected(p.id);
                void load(query);
              }}
              onCancel={() => {
                setEditing(false);
                if (selected === "new") setSelected(null);
              }}
            />
          ) : current ? (
            <article>
              <div className="flex flex-wrap items-start gap-3">
                <BookMarkedIcon aria-hidden="true" className="mt-1 size-5 text-primary" />
                <div className="min-w-0 flex-1">
                  <h2 className="record-title">{current.title}</h2>
                  <div className="mt-1 flex flex-wrap items-center gap-2 text-sm text-muted-foreground">
                    {current.vulnclass && <Badge variant="secondary">{current.vulnclass}</Badge>}
                    {current.tags.map((t) => (
                      <Badge key={t} variant="outline">
                        {t}
                      </Badge>
                    ))}
                    <span>
                      by {current.created_by} · {fmtDate(current.created_at)} · used {current.uses}×
                    </span>
                    {current.source_finding_id ? (
                      <Link
                        className="text-primary hover:underline"
                        href={`/function/findings/detail?id=${current.source_finding_id}`}
                      >
                        from finding #{current.source_finding_id}
                      </Link>
                    ) : null}
                  </div>
                </div>
                <div className="flex gap-1">
                  <Button size="sm" variant="outline" onClick={() => setEditing(true)}>
                    Edit
                  </Button>
                  <Button size="icon" variant="ghost" aria-label="Delete playbook" onClick={() => void remove(current)}>
                    <Trash2Icon aria-hidden="true" />
                  </Button>
                </div>
              </div>
              {current.when_to_use && (
                <div className="mt-5">
                  <h3 className="mb-1 text-sm font-semibold">When to use</h3>
                  <p className="text-sm text-muted-foreground">{current.when_to_use}</p>
                </div>
              )}
              <div className="mt-5">
                <h3 className="mb-2 text-sm font-semibold">Steps</h3>
                <Markdown text={current.steps} />
              </div>
            </article>
          ) : (
            <p className="text-sm text-muted-foreground">Select a playbook to read its steps.</p>
          )}
        </section>
      </div>
    </div>
  );
}

function PlaybookEditor({
  playbook,
  onSaved,
  onCancel,
}: {
  playbook?: Playbook;
  onSaved: (p: Playbook) => void;
  onCancel: () => void;
}) {
  const [form, setForm] = React.useState<PlaybookInput>(() =>
    playbook
      ? {
          title: playbook.title,
          vulnclass: playbook.vulnclass,
          tags: playbook.tags,
          when_to_use: playbook.when_to_use,
          steps: playbook.steps,
        }
      : BLANK,
  );
  const [tags, setTags] = React.useState(() => (playbook?.tags ?? []).join(", "));
  const [saving, setSaving] = React.useState(false);
  const uid = React.useId();

  async function save(e: React.FormEvent) {
    e.preventDefault();
    setSaving(true);
    try {
      const p = await api.savePlaybook(
        {
          ...form,
          tags: tags
            .split(",")
            .map((t) => t.trim())
            .filter(Boolean),
        },
        playbook?.id,
      );
      toast.success("Playbook saved");
      onSaved(p);
    } catch (err) {
      toast.error((err as Error).message);
    } finally {
      setSaving(false);
    }
  }

  return (
    <form onSubmit={save} className="grid gap-4">
      <h2 className="text-base font-semibold">{playbook ? "Edit playbook" : "New playbook"}</h2>
      <div className="grid gap-4 sm:grid-cols-2">
        <div className="grid gap-1.5 sm:col-span-2">
          <Label htmlFor={`${uid}-title`}>Title</Label>
          <Input
            id={`${uid}-title`}
            value={form.title}
            onChange={(e) => setForm({ ...form, title: e.target.value })}
            placeholder="IDOR via sequential invoice ids"
            autoFocus
          />
        </div>
        <div className="grid gap-1.5">
          <Label htmlFor={`${uid}-class`}>Vulnerability class</Label>
          <Input
            id={`${uid}-class`}
            value={form.vulnclass}
            onChange={(e) => setForm({ ...form, vulnclass: e.target.value })}
            placeholder="idor"
          />
        </div>
        <div className="grid gap-1.5">
          <Label htmlFor={`${uid}-tags`}>Tags (comma separated)</Label>
          <Input
            id={`${uid}-tags`}
            value={tags}
            onChange={(e) => setTags(e.target.value)}
            placeholder="rest api, billing"
          />
        </div>
        <div className="grid gap-1.5 sm:col-span-2">
          <Label htmlFor={`${uid}-when`}>When to use</Label>
          <Textarea
            id={`${uid}-when`}
            rows={2}
            value={form.when_to_use}
            onChange={(e) => setForm({ ...form, when_to_use: e.target.value })}
            placeholder="Object ids in URLs or JSON bodies that look sequential or guessable."
          />
        </div>
        <div className="grid gap-1.5 sm:col-span-2">
          <Label htmlFor={`${uid}-steps`}>Steps (Markdown)</Label>
          <Textarea
            id={`${uid}-steps`}
            rows={14}
            value={form.steps}
            onChange={(e) => setForm({ ...form, steps: e.target.value })}
            className="font-mono text-sm"
          />
        </div>
      </div>
      <div className="flex gap-2">
        <Button type="submit" disabled={saving}>
          {saving ? "Saving…" : "Save playbook"}
        </Button>
        <Button type="button" variant="ghost" onClick={onCancel}>
          Cancel
        </Button>
      </div>
    </form>
  );
}
