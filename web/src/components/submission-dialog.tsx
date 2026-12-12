"use client";

import * as React from "react";

import { CopyIcon, DownloadIcon, FileTextIcon } from "lucide-react";
import { toast } from "sonner";

import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
  DialogTrigger,
} from "@/components/ui/dialog";
import { Textarea } from "@/components/ui/textarea";
import { api, type FindingSubmission } from "@/lib/api";
import { cn } from "@/lib/utils";

// ── CVSS 3.1 base score (same formula as the server) ─────────────────────────

const METRICS: { key: string; label: string; options: { v: string; l: string }[] }[] = [
  {
    key: "AV",
    label: "Attack vector",
    options: [
      { v: "N", l: "Network" },
      { v: "A", l: "Adjacent" },
      { v: "L", l: "Local" },
      { v: "P", l: "Physical" },
    ],
  },
  {
    key: "AC",
    label: "Attack complexity",
    options: [
      { v: "L", l: "Low" },
      { v: "H", l: "High" },
    ],
  },
  {
    key: "PR",
    label: "Privileges required",
    options: [
      { v: "N", l: "None" },
      { v: "L", l: "Low" },
      { v: "H", l: "High" },
    ],
  },
  {
    key: "UI",
    label: "User interaction",
    options: [
      { v: "N", l: "None" },
      { v: "R", l: "Required" },
    ],
  },
  {
    key: "S",
    label: "Scope",
    options: [
      { v: "U", l: "Unchanged" },
      { v: "C", l: "Changed" },
    ],
  },
  {
    key: "C",
    label: "Confidentiality",
    options: [
      { v: "N", l: "None" },
      { v: "L", l: "Low" },
      { v: "H", l: "High" },
    ],
  },
  {
    key: "I",
    label: "Integrity",
    options: [
      { v: "N", l: "None" },
      { v: "L", l: "Low" },
      { v: "H", l: "High" },
    ],
  },
  {
    key: "A",
    label: "Availability",
    options: [
      { v: "N", l: "None" },
      { v: "L", l: "Low" },
      { v: "H", l: "High" },
    ],
  },
];

const DEFAULT_METRICS: Record<string, string> = { AV: "N", AC: "L", PR: "N", UI: "N", S: "U", C: "N", I: "N", A: "N" };

function parseVector(v: string): Record<string, string> {
  const out = { ...DEFAULT_METRICS };
  for (const part of v.replace(/^CVSS:3\.[01]\//, "").split("/")) {
    const [k, val] = part.split(":");
    if (k in out && val) out[k] = val;
  }
  return out;
}

function toVector(m: Record<string, string>): string {
  return `CVSS:3.1/${METRICS.map((x) => `${x.key}:${m[x.key]}`).join("/")}`;
}

function roundup(x: number): number {
  const i = Math.round(x * 100000);
  return i % 10000 === 0 ? i / 100000 : (Math.floor(i / 10000) + 1) / 10;
}

export function cvssScore(m: Record<string, string>): number {
  const W: Record<string, Record<string, number>> = {
    AV: { N: 0.85, A: 0.62, L: 0.55, P: 0.2 },
    AC: { L: 0.77, H: 0.44 },
    UI: { N: 0.85, R: 0.62 },
    C: { H: 0.56, L: 0.22, N: 0 },
    I: { H: 0.56, L: 0.22, N: 0 },
    A: { H: 0.56, L: 0.22, N: 0 },
  };
  const changed = m.S === "C";
  const pr = (changed ? { N: 0.85, L: 0.68, H: 0.5 } : { N: 0.85, L: 0.62, H: 0.27 })[m.PR as "N" | "L" | "H"];
  const iss = 1 - (1 - W.C[m.C]) * (1 - W.I[m.I]) * (1 - W.A[m.A]);
  const impact = changed ? 7.52 * (iss - 0.029) - 3.25 * (iss - 0.02) ** 15 : 6.42 * iss;
  const expl = 8.22 * W.AV[m.AV] * W.AC[m.AC] * pr * W.UI[m.UI];
  if (impact <= 0) return 0;
  return roundup(Math.min(changed ? 1.08 * (impact + expl) : impact + expl, 10));
}

export function cvssRating(s: number): string {
  if (s === 0) return "none";
  if (s < 4) return "low";
  if (s < 7) return "medium";
  if (s < 9) return "high";
  return "critical";
}

const RATING_TONE: Record<string, string> = {
  none: "bg-muted text-muted-foreground",
  low: "bg-sky-500/15 text-sky-700 dark:text-sky-300",
  medium: "bg-amber-500/15 text-amber-700 dark:text-amber-300",
  high: "bg-orange-500/15 text-orange-700 dark:text-orange-300",
  critical: "bg-destructive/15 text-destructive",
};

const PLATFORMS = [
  { v: "hackerone", l: "HackerOne" },
  { v: "bugcrowd", l: "Bugcrowd" },
];

export function SubmissionDialog({ findingId }: { findingId: string }) {
  const [open, setOpen] = React.useState(false);
  const [platform, setPlatform] = React.useState("hackerone");
  const [metrics, setMetrics] = React.useState<Record<string, string>>(DEFAULT_METRICS);
  const [savedVector, setSavedVector] = React.useState("");
  const [sub, setSub] = React.useState<FindingSubmission | null>(null);
  const [body, setBody] = React.useState("");
  const [title, setTitle] = React.useState("");

  const vector = toVector(metrics);
  const score = cvssScore(metrics);
  const rating = cvssRating(score);

  React.useEffect(() => {
    if (!open) return;
    api
      .findingCVSS(findingId)
      .then((c) => {
        if (c.vector) {
          setMetrics(parseVector(c.vector));
          setSavedVector(c.vector);
        }
      })
      .catch(() => undefined);
  }, [open, findingId]);

  const loadSubmission = React.useCallback(async () => {
    try {
      const s = await api.findingSubmission(findingId, platform);
      setSub(s);
      setBody(s.body);
      setTitle(s.title);
    } catch (e) {
      toast.error((e as Error).message);
    }
  }, [findingId, platform]);

  React.useEffect(() => {
    if (open) void loadSubmission();
  }, [open, loadSubmission]);

  async function saveCVSS() {
    try {
      await api.setFindingCVSS(findingId, vector);
      setSavedVector(vector);
      toast.success(`CVSS saved: ${score.toFixed(1)} ${rating}`);
      void loadSubmission();
    } catch (e) {
      toast.error((e as Error).message);
    }
  }

  function copy(text: string, what: string) {
    void navigator.clipboard.writeText(text).then(() => toast.success(`${what} copied`));
  }

  function download() {
    const blob = new Blob([`# ${title}\n\n${body}`], { type: "text/markdown" });
    const a = document.createElement("a");
    a.href = URL.createObjectURL(blob);
    a.download = `finding-${findingId}-${platform}.md`;
    a.click();
    URL.revokeObjectURL(a.href);
  }

  return (
    <Dialog open={open} onOpenChange={setOpen}>
      <DialogTrigger asChild>
        <Button variant="outline" size="sm">
          <FileTextIcon aria-hidden="true" />
          Export for submission
        </Button>
      </DialogTrigger>
      <DialogContent className="max-h-[92svh] overflow-auto sm:max-w-5xl">
        <DialogHeader>
          <DialogTitle>Export for submission</DialogTitle>
          <DialogDescription>
            A report laid out the way the platform expects, with the reproduction steps, PoC and linked requests filled
            in. Fill in the impact before you submit.
          </DialogDescription>
        </DialogHeader>

        <div className="grid min-w-0 gap-5 lg:grid-cols-[19rem_minmax(0,1fr)]">
          <section aria-labelledby="cvss-title" className="grid content-start gap-3">
            <div className="flex items-center gap-2">
              <h3 id="cvss-title" className="text-sm font-semibold">
                CVSS 3.1
              </h3>
              <Badge className={cn("num ml-auto", RATING_TONE[rating])}>
                {score.toFixed(1)} {rating}
              </Badge>
            </div>
            {METRICS.map((m) => (
              <fieldset key={m.key} className="grid gap-1">
                <legend className="mb-1 text-xs text-muted-foreground">{m.label}</legend>
                <div className="flex flex-wrap gap-1">
                  {m.options.map((o) => (
                    <button
                      key={o.v}
                      type="button"
                      aria-pressed={metrics[m.key] === o.v}
                      onClick={() => setMetrics({ ...metrics, [m.key]: o.v })}
                      className={cn(
                        "rounded-md border px-2 py-1 text-xs transition-colors hover:bg-accent",
                        metrics[m.key] === o.v && "border-foreground bg-foreground text-background hover:bg-foreground",
                      )}
                    >
                      {o.l}
                    </button>
                  ))}
                </div>
              </fieldset>
            ))}
            <code className="rounded bg-muted px-2 py-1 text-[11px] break-all">{vector}</code>
            <Button size="sm" onClick={() => void saveCVSS()} disabled={vector === savedVector}>
              {vector === savedVector ? "Saved to finding" : "Save CVSS to finding"}
            </Button>
          </section>

          <section aria-label="Report" className="grid min-w-0 content-start gap-3">
            <div className="flex flex-wrap items-center gap-1">
              {PLATFORMS.map((p) => (
                <button
                  key={p.v}
                  type="button"
                  aria-pressed={platform === p.v}
                  onClick={() => setPlatform(p.v)}
                  className={cn(
                    "rounded-full border px-3 py-1 text-sm transition-colors hover:bg-accent",
                    platform === p.v && "border-foreground bg-foreground text-background hover:bg-foreground",
                  )}
                >
                  {p.l}
                </button>
              ))}
              <div className="ml-auto flex gap-1">
                <Button size="sm" variant="outline" onClick={() => copy(title, "Title")}>
                  <CopyIcon aria-hidden="true" />
                  Title
                </Button>
                <Button size="sm" variant="outline" onClick={() => copy(body, "Report")}>
                  <CopyIcon aria-hidden="true" />
                  Report
                </Button>
                <Button size="sm" variant="outline" onClick={download} aria-label="Download as Markdown">
                  <DownloadIcon aria-hidden="true" />
                </Button>
              </div>
            </div>
            <input
              aria-label="Report title"
              value={title}
              onChange={(e) => setTitle(e.target.value)}
              className="h-9 rounded-md border bg-background px-3 text-sm font-medium"
            />
            {sub?.asset && (
              <p className="text-xs text-muted-foreground">
                Asset: <span className="font-mono">{sub.asset}</span>
                {savedVector && (
                  <>
                    {" "}
                    · Severity in report: <span className="font-medium">{sub.severity}</span>
                  </>
                )}
              </p>
            )}
            <Textarea
              aria-label="Report body (Markdown)"
              value={body}
              onChange={(e) => setBody(e.target.value)}
              rows={24}
              className="font-mono text-xs"
            />
            <p className="text-xs text-muted-foreground">
              Edits here are for copying only. Regenerate by switching platform.
            </p>
          </section>
        </div>
      </DialogContent>
    </Dialog>
  );
}
