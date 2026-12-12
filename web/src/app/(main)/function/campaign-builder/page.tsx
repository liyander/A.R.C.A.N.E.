"use client";

import * as React from "react";
import Link from "next/link";
import { toast } from "sonner";
import { ArrowDown, ArrowUp, Milestone, Play, Plus, Trash2 } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Textarea } from "@/components/ui/textarea";
import { redteam, type Campaign, type CampaignRun, type RedteamTest } from "../_redteam";

const blank = (): Campaign => ({ id: 0, name: "", objective: "", targets: [], test_ids: [] });
const lines = (value: string) => value.split("\n").map(x => x.trim()).filter(Boolean);

export default function CampaignBuilderPage() {
  const [campaigns, setCampaigns] = React.useState<Campaign[]>([]);
  const [tests, setTests] = React.useState<RedteamTest[]>([]);
  const [runs, setRuns] = React.useState<CampaignRun[]>([]);
  const [draft, setDraft] = React.useState<Campaign>(blank);
  const [targets, setTargets] = React.useState("");
  const [busy, setBusy] = React.useState(false);
  const refresh = React.useCallback(async () => { try { const [c,t,r] = await Promise.all([redteam.campaigns(),redteam.tests(),redteam.runs()]); setCampaigns(c);setTests(t);setRuns(r); } catch(e) { toast.error((e as Error).message); } }, []);
  React.useEffect(() => { void refresh(); }, [refresh]);
  const select = (campaign: Campaign) => { setDraft({ ...campaign, test_ids: [...campaign.test_ids] }); setTargets(campaign.targets.join("\n")); };
  const reset = () => { setDraft(blank()); setTargets(""); };
  const save = async () => {
    setBusy(true);
    try { const saved = await redteam.saveCampaign({ ...draft, targets: lines(targets) }); select(saved); await refresh(); toast.success("Campaign saved"); }
    catch(e) { toast.error((e as Error).message); }
    finally { setBusy(false); }
  };
  const remove = async (id: number) => { if (!window.confirm("Delete this campaign and its run records? Linked tasks remain in the task list.")) return; try { await redteam.deleteCampaign(id); if (draft.id === id) reset(); await refresh(); } catch(e) { toast.error((e as Error).message); } };
  const launch = async () => { setBusy(true); try { const run = await redteam.launch(draft.id); await refresh(); toast.success(`Campaign launched as task #${run.task_id}`); } catch(e) { toast.error((e as Error).message); } finally { setBusy(false); } };
  const move = (index: number, direction: number) => setDraft(c => { const ids = [...c.test_ids]; const other = index + direction; if (other < 0 || other >= ids.length) return c; [ids[index], ids[other]] = [ids[other], ids[index]]; return { ...c, test_ids: ids }; });
  const currentRuns = runs.filter(run => run.campaign_id === draft.id);

  return <div className="space-y-5 p-4 lg:p-6">
    <div className="flex flex-wrap items-start justify-between gap-3"><div><h1 className="flex items-center gap-2 text-2xl font-semibold"><Milestone className="size-5 text-primary"/>Campaign builder</h1><p className="text-sm text-muted-foreground">Arrange reusable tests into stages and launch an agent task with the approved targets enforced by engagement rules.</p></div><div className="flex gap-2"><Button asChild variant="outline"><Link href="/function/test-library">Test library</Link></Button><Button asChild variant="outline"><Link href="/function/regression-campaigns">Regression runs</Link></Button></div></div>
    <div className="grid gap-4 xl:grid-cols-[280px_minmax(0,1fr)]">
      <Card><CardHeader className="flex-row items-center justify-between"><CardTitle>Campaigns</CardTitle><Button size="icon" variant="outline" aria-label="New campaign" onClick={reset}><Plus className="size-4"/></Button></CardHeader><CardContent className="space-y-2">{campaigns.map(c => <button type="button" key={c.id} onClick={() => select(c)} className={`w-full rounded-md border p-3 text-left text-sm hover:bg-muted ${draft.id === c.id ? "border-primary" : ""}`}><span className="block font-medium">{c.name}</span><span className="text-xs text-muted-foreground">{c.test_ids.length} stages · {c.targets.length} targets</span></button>)}{campaigns.length === 0 && <p className="text-sm text-muted-foreground">Create a campaign after adding tests.</p>}</CardContent></Card>
      <div className="space-y-4"><Card><CardHeader className="flex-row items-center justify-between"><CardTitle>{draft.id ? `Campaign #${draft.id}` : "New campaign"}</CardTitle>{draft.id > 0 && <Button variant="ghost" size="icon" aria-label="Delete campaign" onClick={() => void remove(draft.id)}><Trash2 className="size-4"/></Button>}</CardHeader><CardContent className="space-y-4"><div><Label htmlFor="campaign-name">Name</Label><Input id="campaign-name" value={draft.name} onChange={e => setDraft(c => ({ ...c, name: e.target.value }))}/></div><div><Label htmlFor="campaign-objective">Objective</Label><Textarea id="campaign-objective" value={draft.objective} onChange={e => setDraft(c => ({ ...c, objective: e.target.value }))}/></div><div><Label htmlFor="campaign-targets">Approved targets, one per line</Label><Textarea id="campaign-targets" className="min-h-24 font-mono" value={targets} onChange={e => setTargets(e.target.value)} placeholder="example.com"/><p className="mt-1 text-xs text-muted-foreground">Task tools are restricted to these targets when the campaign runs.</p></div><div><Label htmlFor="add-test">Add a stage</Label><select id="add-test" className="h-9 w-full rounded-md border bg-background px-3 text-sm" value="" onChange={e => { const id = Number(e.target.value); if (id) setDraft(c => ({ ...c, test_ids: [...c.test_ids, id] })); }}><option value="">Choose a reusable test…</option>{tests.filter(t => !draft.test_ids.includes(t.id)).map(t => <option key={t.id} value={t.id}>{t.name} {t.technique_id ? `(${t.technique_id})` : ""}</option>)}</select></div><div className="space-y-2">{draft.test_ids.map((id,index) => { const test = tests.find(t => t.id === id); return <div key={`${id}-${index}`} className="flex items-center gap-2 rounded-md border p-2 text-sm"><span className="grid size-7 shrink-0 place-items-center rounded bg-muted font-mono text-xs">{index+1}</span><div className="min-w-0 flex-1"><div className="truncate font-medium">{test?.name || `Test #${id}`}</div><div className="text-xs text-muted-foreground">{test?.technique_id || "Unmapped"} · {test?.risk || "unknown"} risk</div></div><Button variant="ghost" size="icon" aria-label={`Move stage ${index+1} up`} disabled={index===0} onClick={() => move(index,-1)}><ArrowUp className="size-4"/></Button><Button variant="ghost" size="icon" aria-label={`Move stage ${index+1} down`} disabled={index===draft.test_ids.length-1} onClick={() => move(index,1)}><ArrowDown className="size-4"/></Button><Button variant="ghost" size="icon" aria-label={`Remove stage ${index+1}`} onClick={() => setDraft(c => ({ ...c, test_ids: c.test_ids.filter((_,i) => i!==index) }))}><Trash2 className="size-4"/></Button></div>; })}{draft.test_ids.length===0 && <p className="text-sm text-muted-foreground">No stages selected.</p>}</div><div className="flex flex-wrap gap-2"><Button disabled={busy || !draft.name.trim() || !draft.objective.trim() || !lines(targets).length || !draft.test_ids.length} onClick={() => void save()}>{busy ? "Working…" : "Save campaign"}</Button><Button variant="secondary" disabled={busy || !draft.id || !campaigns.some(c => c.id===draft.id && JSON.stringify(c)===JSON.stringify({ ...draft, targets: lines(targets) }))} onClick={() => void launch()}><Play className="size-4"/>Launch saved campaign</Button></div><p className="text-xs text-muted-foreground">Save changes before launch. The agent records its activity in the task; assess each test outcome in Regression campaigns.</p></CardContent></Card>
      {draft.id>0 && <Card><CardHeader><CardTitle>Runs</CardTitle></CardHeader><CardContent className="space-y-2">{currentRuns.map(run => <div key={run.id} className="flex items-center justify-between rounded-md border p-3 text-sm"><div><span className="font-medium">Run #{run.id}</span><span className="ml-2 text-muted-foreground">{run.task_status} · {new Date(run.created_at).toLocaleString()}</span></div><Button asChild size="sm" variant="outline"><Link href={`/function/tasks/detail?id=${run.task_id}`}>Open task</Link></Button></div>)}{currentRuns.length===0 && <p className="text-sm text-muted-foreground">No runs yet.</p>}</CardContent></Card>}</div>
    </div>
  </div>;
}
