"use client";

import * as React from "react";

import Link from "next/link";

import { ArrowLeftIcon, ArrowUpRightIcon, BookMarkedIcon, ShieldAlertIcon } from "lucide-react";
import { toast } from "sonner";

import { CopyButton } from "@/components/copy-button";
import { FindingCodeLinksPanel } from "@/components/finding-code-links-panel";
import { FindingRetestPanel } from "@/components/finding-retest-panel";
import { FindingTrafficPanel } from "@/components/finding-traffic-panel";
import { Markdown } from "@/components/markdown";
import { StatusBadge } from "@/components/status-badge";
import { Alert, AlertDescription } from "@/components/ui/alert";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Select, SelectContent, SelectGroup, SelectItem, SelectTrigger } from "@/components/ui/select";
import { Separator } from "@/components/ui/separator";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { api } from "@/lib/api";
import { statusMeta } from "@/lib/status";
import { SubmissionDialog } from "@/components/submission-dialog";
import { cn } from "@/lib/utils";
import type { Finding, FindingStatus, Severity } from "@/lib/types";

import { ExploitTab } from "./exploit-tab";
import { FindingLineageView } from "./lineage";
import { PriorityPanel } from "./priority-panel";

const SEVERITIES: Severity[] = ["critical", "high", "medium", "low"];
const FINDING_STATUSES: FindingStatus[] = [
  "pending",
  "in_progress",
  "confirmed",
  "resolved",
  "fixed",
  "false_positive",
  "ignored",
  "duplicate",
  "risk_accepted",
];

function fmtTime(ts: string) {
  return new Date(ts).toLocaleString("en-US");
}

// FieldRow is one label/value line in the right-hand status panel.
function FieldRow({ label, children }: { label: string; children: React.ReactNode }) {
  return (
    <div className="flex items-start justify-between gap-3 py-2.5">
      <span className="shrink-0 pt-0.5 text-xs text-muted-foreground">{label}</span>
      <div className="flex min-w-0 flex-col items-end gap-1 text-right text-sm">{children}</div>
    </div>
  );
}

export function FindingDetailView({
  id,
  contextTaskId = "",
  embedded = false,
  onChanged,
}: {
  id: string;
  contextTaskId?: string;
  embedded?: boolean;
  onChanged?: () => void;
}) {
  const [finding, setFinding] = React.useState<Finding | null>(null);
  const [loaded, setLoaded] = React.useState(false);
  const [tab, setTab] = React.useState("overview");

  const load = React.useCallback(() => {
    if (!id) {
      setLoaded(true);
      return;
    }
    api
      .getFinding(id, contextTaskId || undefined)
      .then((f) => setFinding(f))
      .catch(() => setFinding(null))
      .finally(() => setLoaded(true));
  }, [contextTaskId, id]);
  React.useEffect(() => {
    load();
  }, [load]);

  const changeSeverity = React.useCallback(
    async (next: Severity) => {
      if (!finding || finding.inherited || next === finding.severity) return;
      const prev = finding.severity;
      setFinding({ ...finding, severity: next });
      try {
        const updated = await api.setFindingSeverity(id, next);
        setFinding(updated);
        onChanged?.();
        toast.success(`Severity changed to "${statusMeta("severity", next).label}"`);
      } catch (e) {
        setFinding((cur) => (cur ? { ...cur, severity: prev } : cur));
        toast.error("Update failed: " + (e as Error).message);
      }
    },
    [finding, id, onChanged],
  );

  const saveAsPlaybook = async () => {
    try {
      const r = await api.playbookFromFinding(id);
      toast.success(r.created ? "Saved as a playbook. Agents will find it with find_playbooks." : "This finding already has a playbook.", {
        action: { label: "Open", onClick: () => window.location.assign(`/function/playbooks?id=${r.playbook.id}`) },
      });
    } catch (e) {
      toast.error((e as Error).message);
    }
  };

  const changeStatus = React.useCallback(
    async (next: FindingStatus) => {
      if (!finding || finding.inherited || next === finding.status) return;
      const prev = finding.status;
      setFinding({ ...finding, status: next });
      try {
        const updated = await api.setFindingStatus(id, next);
        setFinding(updated);
        onChanged?.();
        toast.success(`Status changed to "${statusMeta("finding", next).label}"`);
      } catch (e) {
        setFinding((cur) => (cur ? { ...cur, status: prev } : cur));
        toast.error("Update failed: " + (e as Error).message);
      }
    },
    [finding, id, onChanged],
  );

  if (!finding) {
    return (
      <div className="flex flex-1 flex-col items-center justify-center gap-3 p-10 text-center">
        <p className="text-muted-foreground">{loaded ? `Finding ${id} not found` : "Loading…"}</p>
        {loaded && !embedded && (
          <Button asChild variant="outline">
            <Link href="/function/findings">
              <ArrowLeftIcon /> Back to findings
            </Link>
          </Button>
        )}
      </div>
    );
  }

  const title = finding.name || finding.vulnclass || "Uncategorized";

  return (
    <Tabs value={tab} onValueChange={setTab} className="flex min-w-0 flex-1 flex-col gap-0">
      <header
        className={cn(
          "flex flex-col gap-3 border-b bg-background px-4 pt-3 lg:px-6",
          !embedded &&
            "workspace-header sticky top-0 z-10 [html[data-navbar-style=sticky]_&]:top-(--dashboard-header-height)",
        )}
      >
        <div className="flex flex-wrap items-center gap-x-2 gap-y-1.5 text-xs">
          {!embedded && (
            <Button asChild variant="ghost" size="icon" className="size-7">
              <Link href="/function/findings" aria-label="Back to findings">
                <ArrowLeftIcon />
              </Link>
            </Button>
          )}
          <StatusBadge domain="severity" value={finding.severity} dot />
          <StatusBadge domain="finding" value={finding.status} dot />
          <code className="num text-muted-foreground">
            {finding.vulnclass ? `${finding.vulnclass} · ` : ""}#{finding.id}
          </code>
          {finding.inherited && finding.source_task_id && (
            <Badge variant="outline">Source task #{finding.source_task_id} · Read-only</Badge>
          )}
          {embedded && (
            <Link
              href={`/function/findings/detail?id=${encodeURIComponent(id)}${contextTaskId ? `&context_task=${encodeURIComponent(contextTaskId)}` : ""}`}
              className="ml-auto inline-flex items-center gap-1 font-medium text-primary hover:underline"
            >
              Open full page <ArrowUpRightIcon aria-hidden="true" className="size-3" />
            </Link>
          )}
        </div>
        <h1 className="record-title min-w-0 wrap-anywhere">{title}</h1>
        <div className="flex flex-wrap items-center gap-x-4 gap-y-1 text-xs text-muted-foreground">
          {finding.assets && finding.assets.length > 0 && (
            <span className="min-w-0">
              Asset <code className="num text-foreground">{finding.assets[0].label}</code>
              {finding.assets.length > 1 ? ` +${finding.assets.length - 1}` : ""}
            </span>
          )}
          {finding.task_id ? (
            <span>
              Task{" "}
              <Link href={`/function/tasks/detail?id=${finding.task_id}`} className="text-primary hover:underline">
                {finding.task_description || `#${finding.task_id}`}
              </Link>
            </span>
          ) : null}
          <span className="num">{fmtTime(finding.ts)}</span>
        </div>
        {!finding.inherited && (
          <div className="flex flex-wrap gap-2">
            <Button
              size="sm"
              onClick={() => void changeStatus("confirmed")}
              disabled={finding.status === "confirmed"}
            >
              Mark confirmed
            </Button>
            <Button
              size="sm"
              variant="outline"
              onClick={() => void changeStatus("false_positive")}
              disabled={finding.status === "false_positive"}
            >
              False positive
            </Button>
            <Button size="sm" variant="ghost" onClick={() => setTab("exploit")}>
              Proof of concept
            </Button>
            <Button size="sm" variant="ghost" onClick={() => void saveAsPlaybook()}>
              <BookMarkedIcon aria-hidden="true" />
              Save as playbook
            </Button>
            <SubmissionDialog findingId={id} />
          </div>
        )}
        <TabsList variant="line" className="-mb-px">
          <TabsTrigger value="overview">Overview</TabsTrigger>
          <TabsTrigger value="exploit">PoC</TabsTrigger>
          <TabsTrigger value="priority">Priority</TabsTrigger>
          <TabsTrigger value="lineage">Chain graph</TabsTrigger>
        </TabsList>
      </header>

      {/* Tab content */}
      <div className="flex-1 p-4 lg:p-6">
        {/* Overview: left (summary + evidence) / right (status panel) */}
        <TabsContent value="overview" className="mt-0">
          <div className={cn("grid gap-4", !embedded && "xl:grid-cols-3")}>
            {/* Left column */}
            <div className={cn("flex flex-col gap-4", !embedded && "xl:col-span-2")}>
              <Card>
                <CardHeader>
                  <CardTitle className="text-sm">Summary</CardTitle>
                </CardHeader>
                <CardContent>
                  <p className="text-sm leading-relaxed whitespace-pre-wrap">{finding.summary || "(No summary)"}</p>
                </CardContent>
              </Card>
              <FindingRetestPanel key={id} findingId={id} readOnly={finding.inherited} onCompleted={load} />
              <FindingCodeLinksPanel key={`code-${id}`} findingId={id} />
              <Card>
                <CardHeader>
                  <CardTitle className="text-sm">Evidence / PoC</CardTitle>
                </CardHeader>
                <CardContent>
                  {finding.evidence ? (
                    <pre className="max-h-[46vh] overflow-auto rounded-md bg-muted px-3 py-2 font-mono text-xs whitespace-pre-wrap">
                      {finding.evidence}
                    </pre>
                  ) : (
                    <p className="text-sm text-muted-foreground">(No evidence)</p>
                  )}
                </CardContent>
              </Card>
              <FindingTrafficPanel
                key={id}
                findingId={id}
                contextTask={contextTaskId || undefined}
                readOnly={finding.inherited}
                onChanged={load}
              />
              {/* Below the evidence: detailed report (rendered Markdown) */}
              <Card>
                <CardHeader className="flex-row items-center justify-between">
                  <CardTitle className="text-sm">Detailed report</CardTitle>
                  {finding.report && <CopyButton text={finding.report} successMessage="Detailed report copied" />}
                </CardHeader>
                <CardContent>
                  {finding.report_stale ? (
                    <Alert>
                      <AlertDescription>
                        Traffic evidence has changed; the detailed report needs updating.
                      </AlertDescription>
                    </Alert>
                  ) : null}
                  {finding.report ? (
                    <Markdown text={finding.report} />
                  ) : (
                    <p className="text-sm text-muted-foreground">No detailed report yet.</p>
                  )}
                </CardContent>
              </Card>
            </div>

            {/* Right column: status panel */}
            <Card className={cn("h-fit", embedded ? "order-first" : "xl:sticky xl:top-24")}>
              <CardHeader>
                <CardTitle className="text-sm">Status</CardTitle>
              </CardHeader>
              <CardContent className="divide-y">
                {/* Vulnerability ID */}
                <FieldRow label="Vulnerability ID">
                  <code className="rounded bg-muted px-1.5 py-0.5 font-mono text-xs text-muted-foreground">
                    #{finding.id}
                  </code>
                </FieldRow>

                {/* Severity */}
                <FieldRow label="Severity">
                  {finding.inherited ? (
                    <StatusBadge domain="severity" value={finding.severity} dot />
                  ) : (
                    <Select value={finding.severity} onValueChange={(v) => changeSeverity(v as Severity)}>
                      <SelectTrigger size="sm" className="h-7 w-auto border-none px-1 shadow-none focus-visible:ring-0">
                        <StatusBadge domain="severity" value={finding.severity} dot />
                      </SelectTrigger>
                      <SelectContent position="popper" align="end">
                        <SelectGroup>
                          {SEVERITIES.map((sv) => (
                            <SelectItem key={sv} value={sv}>
                              {statusMeta("severity", sv).label}
                            </SelectItem>
                          ))}
                        </SelectGroup>
                      </SelectContent>
                    </Select>
                  )}
                </FieldRow>

                {/* Status */}
                <FieldRow label="Status">
                  {finding.inherited ? (
                    <StatusBadge domain="finding" value={finding.status} dot />
                  ) : (
                    <Select value={finding.status} onValueChange={(v) => changeStatus(v as FindingStatus)}>
                      <SelectTrigger size="sm" className="h-7 w-auto border-none px-1 shadow-none focus-visible:ring-0">
                        <StatusBadge domain="finding" value={finding.status} dot />
                      </SelectTrigger>
                      <SelectContent position="popper" align="end">
                        <SelectGroup>
                          {FINDING_STATUSES.map((st) => (
                            <SelectItem key={st} value={st}>
                              {statusMeta("finding", st).label}
                            </SelectItem>
                          ))}
                        </SelectGroup>
                      </SelectContent>
                    </Select>
                  )}
                </FieldRow>

                {/* Vulnerability type */}
                <FieldRow label="Vulnerability type">
                  {finding.vulnclass ? (
                    <code className="rounded bg-muted px-1.5 py-0.5 font-mono text-xs">{finding.vulnclass}</code>
                  ) : (
                    <span className="text-muted-foreground">—</span>
                  )}
                </FieldRow>

                {/* Affected assets */}
                <FieldRow label="Affected assets">
                  {finding.assets && finding.assets.length > 0 ? (
                    <div className="flex flex-wrap justify-end gap-1">
                      {finding.assets.map((a) => (
                        <code
                          key={a.id}
                          className="max-w-[16rem] truncate rounded bg-muted px-1.5 py-0.5 font-mono text-xs"
                          title={`${a.type} · ${a.label}`}
                        >
                          {a.label}
                        </code>
                      ))}
                    </div>
                  ) : (
                    <span className="text-muted-foreground">—</span>
                  )}
                </FieldRow>

                {/* Task */}
                <FieldRow label="Task">
                  {finding.task_id ? (
                    <Link
                      href={`/function/tasks/detail?id=${finding.task_id}`}
                      className="inline-flex max-w-[16rem] items-center gap-1 text-primary hover:underline"
                      title={finding.task_description}
                    >
                      <span className="truncate">{finding.task_description || `#${finding.task_id}`}</span>
                      <ArrowUpRightIcon className="size-3 shrink-0" />
                    </Link>
                  ) : (
                    <span className="text-muted-foreground">— (task deleted)</span>
                  )}
                </FieldRow>

                {/* Found at */}
                <FieldRow label="Found at">
                  <span className="tabular-nums">{fmtTime(finding.ts)}</span>
                </FieldRow>
              </CardContent>
            </Card>
          </div>
        </TabsContent>

        <TabsContent value="exploit" className="mt-0">
          <ExploitTab findingId={id} contextTaskId={contextTaskId || undefined} taskId={finding.task_id} readOnly={finding.inherited} />
        </TabsContent>
        <TabsContent value="priority" className="mt-0">
          <PriorityPanel findingId={id} contextTaskId={contextTaskId || undefined} readOnly={finding.inherited} />
        </TabsContent>

        {/* Chain graph: the attack chain traced back from the task's initial node to this vulnerability's node */}
        <TabsContent value="lineage" className="mt-0">
          <FindingLineageView findingId={finding.id} />
        </TabsContent>
      </div>
    </Tabs>
  );
}

