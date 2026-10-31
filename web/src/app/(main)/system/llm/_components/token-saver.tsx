"use client";

import * as React from "react";

import { Loader2Icon } from "lucide-react";
import { toast } from "sonner";

import { Button } from "@/components/ui/button";
import { Card, CardContent } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Switch } from "@/components/ui/switch";
import { api } from "@/lib/api";
import type { TokenSaverConfig, TokenSaverLevel, TokenSaverState } from "@/lib/types";
import { cn } from "@/lib/utils";

const LEVELS: { value: TokenSaverLevel; label: string; hint: string }[] = [
  { value: "off", label: "Off", hint: "Model writes in its normal style." },
  { value: "lite", label: "Lite", hint: "Concise: no greetings, filler or restating the task. Recommended." },
  { value: "full", label: "Full", hint: "Terse and telegraphic, like the caveman skill. Largest output savings." },
];

function compact(n: number): string {
  if (n >= 1_000_000) return `${(n / 1_000_000).toFixed(1)}M`;
  if (n >= 1_000) return `${(n / 1_000).toFixed(1)}k`;
  return String(n);
}

function Stat({ label, value, hint }: { label: string; value: string; hint?: string }) {
  return (
    <div className="rounded-md border px-3 py-2" title={hint}>
      <div className="num font-semibold text-xl">{value}</div>
      <div className="eyebrow">{label}</div>
    </div>
  );
}

export function TokenSaverPanel() {
  const [state, setState] = React.useState<TokenSaverState | null>(null);
  const [draft, setDraft] = React.useState<TokenSaverConfig | null>(null);
  const [saving, setSaving] = React.useState(false);

  const load = React.useCallback(async () => {
    try {
      const s = await api.tokenSaver();
      setState(s);
      setDraft(s.config);
    } catch (e) {
      toast.error(`Failed to load token saver: ${(e as Error).message}`);
    }
  }, []);

  React.useEffect(() => {
    void load();
  }, [load]);

  async function save() {
    if (!draft || saving) return;
    setSaving(true);
    try {
      const s = await api.saveTokenSaver(draft);
      setState(s);
      setDraft(s.config);
      toast.success("Saved. Applies to the next model call.");
    } catch (e) {
      toast.error(`Save failed: ${(e as Error).message}`);
    } finally {
      setSaving(false);
    }
  }

  if (!state || !draft) {
    return (
      <div className="flex items-center justify-center py-16 text-muted-foreground">
        <Loader2Icon className="mr-2 size-4 animate-spin" /> Loading…
      </div>
    );
  }

  const set = <K extends keyof TokenSaverConfig>(k: K, v: TokenSaverConfig[K]) => setDraft({ ...draft, [k]: v });
  const st = state.stats;
  const pct = st.tool_chars_seen > 0 ? Math.round((st.chars_saved / st.tool_chars_seen) * 100) : 0;

  return (
    <div className="max-w-3xl space-y-4">
      <p className="text-muted-foreground text-sm">
        Cuts the tokens every agent spends per model call. The biggest saving is on input: an agent re-sends its whole
        history each turn, so long tool output is normalized (colour codes stripped, repeated lines folded) and clipped
        to its head and tail. An optional style directive, inspired by the open-source{" "}
        <a
          className="text-primary underline-offset-4 hover:underline"
          href="https://github.com/JuliusBrussee/caveman"
          target="_blank"
          rel="noreferrer"
        >
          caveman
        </a>{" "}
        skill, also trims output. The transforms are deterministic, so prompt caching keeps working.
      </p>

      <div className="flex flex-wrap gap-2">
        <Stat
          label="Est. tokens saved"
          value={compact(st.estimated_tokens_saved)}
          hint="Characters saved ÷ 4, since start"
        />
        <Stat label="Tool output trimmed" value={`${pct}%`} hint="Share of tool-result characters removed" />
        <Stat label="Model calls" value={compact(st.calls)} />
        <Stat label="Results compressed" value={compact(st.tool_results_touched)} />
      </div>

      <Card>
        <CardContent className="space-y-5 px-4">
          <div className="flex items-center justify-between gap-4">
            <div>
              <Label htmlFor="ts-enabled">Enable token saver</Label>
              <p className="text-muted-foreground text-xs">Master switch for everything below.</p>
            </div>
            <Switch id="ts-enabled" checked={draft.enabled} onCheckedChange={(v) => set("enabled", v)} />
          </div>

          <div className={cn("space-y-5", !draft.enabled && "pointer-events-none opacity-50")}>
            <div className="flex items-center justify-between gap-4">
              <div>
                <Label htmlFor="ts-compress">Compress tool output</Label>
                <p className="text-muted-foreground text-xs">Input-side saving, usually the largest one.</p>
              </div>
              <Switch
                id="ts-compress"
                checked={draft.compress_tool_results}
                onCheckedChange={(v) => set("compress_tool_results", v)}
              />
            </div>

            <div className="space-y-1.5">
              <Label htmlFor="ts-max">Max characters per tool result</Label>
              <Input
                id="ts-max"
                type="number"
                min={1000}
                step={1000}
                className="num w-40"
                value={draft.max_tool_result_chars}
                onChange={(e) => set("max_tool_result_chars", Number(e.target.value) || 0)}
              />
              <p className="text-muted-foreground text-xs">
                About {compact(Math.round(draft.max_tool_result_chars / 4))} tokens. Lower saves more, but the agent
                sees less of very long output. Minimum 1,000.
              </p>
            </div>

            <div className="space-y-2">
              <Label>Response style</Label>
              <div className="grid gap-2 sm:grid-cols-3">
                {LEVELS.map((l) => (
                  <button
                    key={l.value}
                    type="button"
                    onClick={() => set("level", l.value)}
                    className={cn(
                      "rounded-md border p-3 text-left text-sm hover:bg-muted/40",
                      draft.level === l.value && "border-primary/60 bg-muted/40",
                    )}
                  >
                    <div className="font-medium">{l.label}</div>
                    <div className="mt-0.5 text-muted-foreground text-xs">{l.hint}</div>
                  </button>
                ))}
              </div>
              {draft.level !== "off" && state.directives[draft.level] && (
                <pre className="num whitespace-pre-wrap rounded-sm border bg-muted/30 p-2 text-xs">
                  {state.directives[draft.level]}
                </pre>
              )}
            </div>
          </div>

          <div className="flex justify-end">
            <Button onClick={save} disabled={saving}>
              {saving && <Loader2Icon className="size-4 animate-spin" />} Save
            </Button>
          </div>
        </CardContent>
      </Card>
    </div>
  );
}
