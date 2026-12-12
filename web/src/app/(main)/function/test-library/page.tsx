"use client";

import * as React from "react";
import Link from "next/link";
import { toast } from "sonner";
import { BookOpenCheck, Plus, Trash2 } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Textarea } from "@/components/ui/textarea";
import { redteam, type RedteamTest } from "../_redteam";

const empty = (): RedteamTest => ({ id: 0, name: "", technique_id: "", objective: "", procedure: "", expected_result: "", cleanup: "", risk: "low" });

export default function TestLibraryPage() {
  const [tests, setTests] = React.useState<RedteamTest[]>([]);
  const [draft, setDraft] = React.useState<RedteamTest>(empty);
  const [busy, setBusy] = React.useState(false);
  const [filter, setFilter] = React.useState("");
  const refresh = React.useCallback(() => redteam.tests().then(setTests).catch(e => toast.error((e as Error).message)), []);
  React.useEffect(() => { void refresh(); }, [refresh]);
  const save = async () => {
    setBusy(true);
    try { await redteam.saveTest(draft); setDraft(empty()); await refresh(); toast.success("Test saved"); }
    catch (e) { toast.error((e as Error).message); }
    finally { setBusy(false); }
  };
  const remove = async (id: number) => {
    if (!window.confirm("Delete this test? Tests used by campaigns or runs cannot be deleted.")) return;
    try { await redteam.deleteTest(id); if (draft.id === id) setDraft(empty()); await refresh(); }
    catch (e) { toast.error((e as Error).message); }
  };
  const visible = tests.filter(t => `${t.name} ${t.technique_id} ${t.objective}`.toLowerCase().includes(filter.toLowerCase()));
  const field = (key: keyof RedteamTest, value: string) => setDraft(d => ({ ...d, [key]: value }));

  return <div className="space-y-5 p-4 lg:p-6">
    <div className="flex flex-wrap items-start justify-between gap-3"><div><h1 className="flex items-center gap-2 text-2xl font-semibold"><BookOpenCheck className="size-5 text-primary"/>Reusable test library</h1><p className="text-sm text-muted-foreground">Write repeatable procedures with expected results and cleanup, then add them to staged campaigns.</p></div><Button asChild variant="outline"><Link href="/function/campaign-builder">Campaign builder</Link></Button></div>
    <div className="grid gap-4 xl:grid-cols-[minmax(0,1fr)_minmax(340px,0.9fr)]">
      <Card><CardHeader className="flex-row items-center justify-between"><CardTitle>Tests · {tests.length}</CardTitle><Button size="sm" variant="outline" onClick={() => setDraft(empty())}><Plus className="size-4"/>New</Button></CardHeader><CardContent className="space-y-3"><Input aria-label="Search tests" placeholder="Search tests or ATT&CK IDs" value={filter} onChange={e => setFilter(e.target.value)}/><div className="max-h-[64vh] space-y-2 overflow-auto">{visible.map(test => <div key={test.id} className={`flex items-start gap-2 rounded-md border p-3 ${draft.id === test.id ? "border-primary" : ""}`}><button type="button" className="min-w-0 flex-1 text-left" onClick={() => setDraft({ ...test })}><span className="block truncate font-medium">{test.name}</span><span className="text-xs text-muted-foreground">{test.technique_id || "Unmapped"} · {test.risk} risk</span></button><Button variant="ghost" size="icon" aria-label={`Delete ${test.name}`} onClick={() => void remove(test.id)}><Trash2 className="size-4"/></Button></div>)}{visible.length === 0 && <p className="py-6 text-center text-sm text-muted-foreground">No matching tests. Create one to get started.</p>}</div></CardContent></Card>
      <Card><CardHeader><CardTitle>{draft.id ? `Edit test #${draft.id}` : "New test"}</CardTitle></CardHeader><CardContent className="space-y-3"><div><Label htmlFor="test-name">Name</Label><Input id="test-name" value={draft.name} onChange={e => field("name", e.target.value)}/></div><div className="grid gap-3 sm:grid-cols-2"><div><Label htmlFor="technique">ATT&CK technique ID</Label><Input id="technique" placeholder="Txxxx" value={draft.technique_id} onChange={e => field("technique_id", e.target.value)}/></div><div><Label htmlFor="risk">Risk</Label><select id="risk" className="h-9 w-full rounded-md border bg-background px-3 text-sm" value={draft.risk} onChange={e => field("risk", e.target.value)}><option value="low">Low</option><option value="medium">Medium</option><option value="high">High</option></select></div></div><div><Label htmlFor="objective">Objective</Label><Textarea id="objective" value={draft.objective} onChange={e => field("objective", e.target.value)}/></div><div><Label htmlFor="procedure">Procedure</Label><Textarea id="procedure" className="min-h-28" value={draft.procedure} onChange={e => field("procedure", e.target.value)} placeholder="Describe the authorized test steps"/></div><div><Label htmlFor="expected">Expected secure result and evidence</Label><Textarea id="expected" value={draft.expected_result} onChange={e => field("expected_result", e.target.value)}/></div><div><Label htmlFor="cleanup">Cleanup</Label><Textarea id="cleanup" value={draft.cleanup} onChange={e => field("cleanup", e.target.value)}/></div><Button disabled={busy || !draft.name.trim() || !draft.procedure.trim()} onClick={() => void save()}>{busy ? "Saving…" : "Save test"}</Button></CardContent></Card>
    </div>
  </div>;
}
