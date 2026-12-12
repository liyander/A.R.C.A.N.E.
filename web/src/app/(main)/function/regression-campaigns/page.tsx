"use client";

import * as React from "react";
import Link from "next/link";
import { toast } from "sonner";
import { Activity, Play } from "lucide-react";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Textarea } from "@/components/ui/textarea";
import { redteam, type Campaign, type CampaignRun, type RedteamTest, type RunResult } from "../_redteam";

function verdict(before: RunResult | undefined, after: RunResult | undefined) {
  if (!before || !after || before.status === "unassessed" || after.status === "unassessed" || before.status === "inconclusive" || after.status === "inconclusive") return "unassessed";
  if (before.status === "failed" && after.status === "passed") return "improved";
  if (before.status === "passed" && after.status === "failed") return "regressed";
  return "unchanged";
}

export default function RegressionCampaignsPage() {
  const [campaigns, setCampaigns] = React.useState<Campaign[]>([]);
  const [tests, setTests] = React.useState<RedteamTest[]>([]);
  const [runs, setRuns] = React.useState<CampaignRun[]>([]);
  const [campaignID, setCampaignID] = React.useState(0);
  const [runID, setRunID] = React.useState(0);
  const [baselineID, setBaselineID] = React.useState(0);
  const [results, setResults] = React.useState<RunResult[]>([]);
  const [baseline, setBaseline] = React.useState<RunResult[]>([]);
  const [busy, setBusy] = React.useState(false);
  const refresh = React.useCallback(async () => { try { const [c,t,r] = await Promise.all([redteam.campaigns(),redteam.tests(),redteam.runs()]); setCampaigns(c);setTests(t);setRuns(r); } catch(e) { toast.error((e as Error).message); } }, []);
  React.useEffect(() => { void refresh(); }, [refresh]);
  const currentRuns = runs.filter(r => r.campaign_id === campaignID);
  React.useEffect(() => { if (!runID) { setResults([]); return; } redteam.results(runID).then(setResults).catch(e => toast.error((e as Error).message)); }, [runID]);
  React.useEffect(() => { if (!baselineID) { setBaseline([]); return; } redteam.results(baselineID).then(setBaseline).catch(e => toast.error((e as Error).message)); }, [baselineID]);
  const run = runs.find(r => r.id === runID);
  const selected = campaigns.find(c => c.id === campaignID);
  const update = (testID: number, patch: Partial<RunResult>) => setResults(items => items.map(item => item.test_id === testID ? { ...item, ...patch } : item));
  const save = async (result: RunResult) => { setBusy(true); try { await redteam.saveResult(runID,result); toast.success("Outcome recorded"); } catch(e) { toast.error((e as Error).message); } finally { setBusy(false); } };
  const launch = async () => { if (!campaignID || !baselineID) return; setBusy(true); try { const created = await redteam.launch(campaignID,baselineID); await refresh(); setRunID(created.id); toast.success(`Regression launched as task #${created.task_id}`); } catch(e) { toast.error((e as Error).message); } finally { setBusy(false); } };
  const totals = results.reduce((counts, after) => { const v = verdict(baseline.find(b => b.test_id === after.test_id),after); counts[v]++; return counts; }, { improved:0, regressed:0, unchanged:0, unassessed:0 });

  return <div className="space-y-5 p-4 lg:p-6">
    <div className="flex flex-wrap items-start justify-between gap-3"><div><h1 className="flex items-center gap-2 text-2xl font-semibold"><Activity className="size-5 text-primary"/>Regression campaigns</h1><p className="text-sm text-muted-foreground">Repeat a saved campaign and compare evidence-backed test outcomes against an earlier run.</p></div><Button asChild variant="outline"><Link href="/function/campaign-builder">Campaign builder</Link></Button></div>
    <Card><CardContent className="grid gap-3 pt-5 sm:grid-cols-3"><div><label htmlFor="reg-campaign" className="mb-1 block text-sm font-medium">Campaign</label><select id="reg-campaign" className="h-9 w-full rounded-md border bg-background px-3 text-sm" value={campaignID} onChange={e => { setCampaignID(Number(e.target.value));setRunID(0);setBaselineID(0); }}><option value={0}>Choose campaign</option>{campaigns.map(c => <option key={c.id} value={c.id}>{c.name}</option>)}</select></div><div><label htmlFor="reg-baseline" className="mb-1 block text-sm font-medium">Baseline run</label><select id="reg-baseline" className="h-9 w-full rounded-md border bg-background px-3 text-sm" value={baselineID} onChange={e => setBaselineID(Number(e.target.value))}><option value={0}>Choose baseline</option>{currentRuns.map(r => <option key={r.id} value={r.id}>Run #{r.id} · task #{r.task_id}</option>)}</select></div><div className="flex items-end"><Button disabled={busy || !baselineID} onClick={() => void launch()}><Play className="size-4"/>Launch regression run</Button></div></CardContent></Card>
    {selected && <div className="grid gap-4 xl:grid-cols-[250px_minmax(0,1fr)]"><Card><CardHeader><CardTitle className="text-base">Run history</CardTitle></CardHeader><CardContent className="space-y-2">{currentRuns.map(r => <button key={r.id} type="button" onClick={() => { setRunID(r.id); if (r.baseline_run_id) setBaselineID(r.baseline_run_id); }} className={`w-full rounded-md border p-3 text-left text-sm hover:bg-muted ${r.id===runID?"border-primary":""}`}><span className="block font-medium">Run #{r.id} · {r.task_status}</span><span className="text-xs text-muted-foreground">{new Date(r.created_at).toLocaleString()}</span></button>)}</CardContent></Card>
      <div className="space-y-4">{run ? <><Card><CardHeader className="flex-row items-center justify-between"><CardTitle>Run #{run.id} versus {baselineID ? `#${baselineID}` : "no baseline"}</CardTitle><Button asChild size="sm" variant="outline"><Link href={`/function/tasks/detail?id=${run.task_id}`}>Open task #{run.task_id}</Link></Button></CardHeader><CardContent className="flex flex-wrap gap-2"><Badge variant="outline">{totals.improved} improved</Badge><Badge variant="outline">{totals.regressed} regressed</Badge><Badge variant="outline">{totals.unchanged} unchanged</Badge><Badge variant="outline">{totals.unassessed} unassessed</Badge></CardContent></Card><div className="space-y-3">{results.map(result => { const test = tests.find(t => t.id === result.test_id); const before = baseline.find(b => b.test_id === result.test_id); const change = baselineID ? verdict(before,result) : "unassessed"; return <Card key={result.test_id}><CardHeader className="flex-row flex-wrap items-center justify-between gap-2"><div><CardTitle className="text-base">{test?.name || `Test #${result.test_id}`}</CardTitle><p className="text-xs text-muted-foreground">{test?.technique_id || "Unmapped"} · baseline: {before?.status || "none"}</p></div><Badge variant={change==="regressed"?"destructive":"secondary"}>{change}</Badge></CardHeader><CardContent className="space-y-3"><div className="flex flex-wrap items-center gap-2"><label className="text-sm font-medium" htmlFor={`result-${result.test_id}`}>Outcome</label><select id={`result-${result.test_id}`} className="h-9 rounded-md border bg-background px-3 text-sm" value={result.status} onChange={e => update(result.test_id,{ status: e.target.value as RunResult["status"] })}><option value="unassessed">Unassessed</option><option value="passed">Passed</option><option value="failed">Failed</option><option value="inconclusive">Inconclusive</option></select></div><Textarea aria-label={`Evidence for ${test?.name || result.test_id}`} value={result.evidence} onChange={e => update(result.test_id,{ evidence: e.target.value })} placeholder="Record observation, artifact or task evidence reference"/><Button size="sm" disabled={busy || (result.status!=="unassessed" && !result.evidence.trim())} onClick={() => void save(result)}>Save outcome</Button>{before?.evidence && <p className="border-t pt-2 text-xs text-muted-foreground">Baseline evidence: {before.evidence}</p>}</CardContent></Card>; })}</div></> : <Card><CardContent className="py-10 text-sm text-muted-foreground">Select a run to assess its stages or compare it with a baseline.</CardContent></Card>}</div></div>}
    <p className="text-xs text-muted-foreground">Passed means the expected secure behavior held; failed means a gap was reproduced. Record evidence for each assessment. A missing finding alone does not establish a fix.</p>
  </div>;
}
