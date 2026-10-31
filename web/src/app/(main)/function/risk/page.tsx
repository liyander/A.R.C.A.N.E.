"use client";

import * as React from "react";

import Link from "next/link";

import { ChevronRightIcon, GemIcon, Loader2Icon, PlusIcon, RefreshCwIcon, XIcon } from "lucide-react";
import { toast } from "sonner";

import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { api } from "@/lib/api";
import type { CrownJewel, RankedFinding, RiskRanking } from "@/lib/types";
import { cn } from "@/lib/utils";

const severityTone: Record<string, string> = {
  critical: "bg-red-600/15 text-red-600",
  high: "bg-orange-500/15 text-orange-500",
  medium: "bg-amber-500/15 text-amber-600",
  low: "bg-sky-500/15 text-sky-600",
};

function ScoreBar({ score }: { score: number }) {
  return (
    <div className="flex items-center gap-2" title={`Risk score ${score} / 100`}>
      <div className="h-1.5 w-20 overflow-hidden rounded-sm bg-muted">
        <div className="h-full bg-primary" style={{ width: `${Math.min(100, score)}%` }} />
      </div>
      <span className="num w-9 text-right text-sm">{Math.round(score)}</span>
    </div>
  );
}

function PathTrail({ r }: { r: RankedFinding }) {
  if (!r.path || r.path.length === 0) {
    return <span className="text-muted-foreground text-xs">No crown jewel within reach</span>;
  }
  return (
    <div className="flex flex-wrap items-center gap-1 text-xs">
      {r.path.map((h, i) => (
        <React.Fragment key={h.id}>
          {i > 0 && <ChevronRightIcon className="size-3 text-muted-foreground" />}
          <span
            className={cn(
              "num rounded-sm border px-1.5 py-0.5",
              i === r.path!.length - 1 ? "border-primary/50 text-primary" : "text-muted-foreground",
            )}
            title={h.type}
          >
            {i === r.path!.length - 1 && <GemIcon className="mr-1 inline size-3" />}
            {h.label}
          </span>
        </React.Fragment>
      ))}
    </div>
  );
}

export default function RiskPage() {
  const [jewels, setJewels] = React.useState<CrownJewel[]>([]);
  const [ranking, setRanking] = React.useState<RiskRanking | null>(null);
  const [loading, setLoading] = React.useState(true);
  const [task, setTask] = React.useState("");
  const [assetId, setAssetId] = React.useState("");
  const [label, setLabel] = React.useState("");

  const load = React.useCallback(async (taskFilter: string) => {
    setLoading(true);
    try {
      const [j, r] = await Promise.all([api.crownJewels(), api.riskFindings({ task: taskFilter || undefined })]);
      setJewels(j);
      setRanking(r);
    } catch (e) {
      toast.error((e as Error).message);
    } finally {
      setLoading(false);
    }
  }, []);

  React.useEffect(() => {
    void load("");
  }, [load]);

  async function addJewel() {
    const id = Number(assetId);
    if (!id) return toast.error("Enter the asset id (from the Assets page)");
    try {
      await api.setCrownJewel(id, label.trim());
      setAssetId("");
      setLabel("");
      toast.success("Crown jewel added");
      await load(task);
    } catch (e) {
      toast.error((e as Error).message);
    }
  }

  async function removeJewel(id: number) {
    await api.deleteCrownJewel(id);
    await load(task);
  }

  return (
    <div className="mx-auto w-full max-w-6xl space-y-6 p-4 md:p-6">
      <header className="space-y-1">
        <div className="flex items-center gap-2">
          <GemIcon className="size-5 text-primary" />
          <h1 className="font-semibold text-xl tracking-tight">Risk Prioritization</h1>
        </div>
        <p className="max-w-3xl text-muted-foreground text-sm">
          Rank open findings by business impact, not severity alone. Mark the assets that matter most as crown jewels;
          each finding is then scored by its severity, how close it sits to a crown jewel in the asset graph, and how
          many related assets surround it (blast radius). Fix from the top down.
        </p>
      </header>

      <Card className="gap-3 p-4">
        <div className="flex items-center justify-between">
          <p className="eyebrow">Crown jewels ({jewels.length})</p>
        </div>
        {jewels.length === 0 ? (
          <p className="text-muted-foreground text-sm">
            None yet. Add the payment service, customer database, admin console… anything whose compromise would hurt
            the business.
          </p>
        ) : (
          <div className="flex flex-wrap gap-2">
            {jewels.map((j) => (
              <span key={j.asset_id} className="flex items-center gap-1.5 rounded-md border px-2 py-1 text-sm">
                <GemIcon className="size-3.5 text-primary" />
                <span className="font-medium">{j.label || j.display}</span>
                {j.label && <span className="num text-muted-foreground text-xs">{j.display}</span>}
                <button
                  type="button"
                  onClick={() => removeJewel(j.asset_id)}
                  className="text-muted-foreground hover:text-destructive"
                  aria-label={`Remove ${j.label || j.display}`}
                >
                  <XIcon className="size-3.5" />
                </button>
              </span>
            ))}
          </div>
        )}
        <div className="flex flex-wrap items-end gap-2">
          <Input
            value={assetId}
            onChange={(e) => setAssetId(e.target.value)}
            placeholder="Asset id"
            className="num w-28"
            aria-label="Asset id"
          />
          <Input
            value={label}
            onChange={(e) => setLabel(e.target.value)}
            placeholder="Label, e.g. Payments"
            className="w-56"
            aria-label="Label"
            onKeyDown={(e) => e.key === "Enter" && addJewel()}
          />
          <Button variant="outline" onClick={addJewel}>
            <PlusIcon className="size-4" /> Add
          </Button>
        </div>
      </Card>

      <div className="flex flex-wrap items-center gap-2">
        <Input
          value={task}
          onChange={(e) => setTask(e.target.value)}
          placeholder="Task id (optional)"
          className="num w-40"
          aria-label="Filter by task id"
          onKeyDown={(e) => e.key === "Enter" && load(task)}
        />
        <Button variant="outline" onClick={() => load(task)} disabled={loading}>
          {loading ? <Loader2Icon className="size-4 animate-spin" /> : <RefreshCwIcon className="size-4" />} Rank
        </Button>
        {ranking && (
          <span className="ml-auto text-muted-foreground text-xs">
            Graph: <span className="num">{ranking.graph.assets}</span> assets ·{" "}
            <span className="num">{ranking.graph.edges}</span> inferred links
          </span>
        )}
      </div>

      {loading && !ranking ? (
        <div className="flex items-center justify-center py-16 text-muted-foreground">
          <Loader2Icon className="mr-2 size-4 animate-spin" /> Loading…
        </div>
      ) : !ranking || ranking.findings.length === 0 ? (
        <Card className="reg-marks p-10 text-center text-muted-foreground text-sm">No open findings to rank.</Card>
      ) : (
        <Card className="overflow-hidden p-0">
          {ranking.findings.map((r, i) => (
            <div
              key={r.finding.id}
              className="flex flex-col gap-2 border-b px-4 py-3 last:border-b-0 md:flex-row md:items-center"
            >
              <span className="num w-6 shrink-0 text-muted-foreground text-sm">{i + 1}</span>
              <ScoreBar score={r.score} />
              <div className="min-w-0 flex-1 space-y-1">
                <div className="flex items-center gap-2">
                  <Badge className={cn("rounded-sm", severityTone[r.finding.severity?.toLowerCase()] ?? "bg-muted")}>
                    {r.finding.severity || "—"}
                  </Badge>
                  <Link
                    href={`/function/findings/detail?id=${r.finding.id}`}
                    className="truncate font-medium text-sm hover:underline"
                  >
                    {r.finding.name || `Finding #${r.finding.id}`}
                  </Link>
                </div>
                <PathTrail r={r} />
                <p className="text-muted-foreground text-xs">{r.reasons.join(" · ")}</p>
              </div>
              <div className="shrink-0 text-right">
                <div className="num text-sm">{r.blast_radius}</div>
                <div className="eyebrow">blast radius</div>
              </div>
            </div>
          ))}
        </Card>
      )}
    </div>
  );
}
