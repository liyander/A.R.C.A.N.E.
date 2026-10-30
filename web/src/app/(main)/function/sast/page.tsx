"use client";

import * as React from "react";

import {
  CheckIcon,
  ChevronDownIcon,
  ChevronRightIcon,
  DownloadIcon,
  FileCode2Icon,
  Link2Icon,
  Loader2Icon,
  PlayIcon,
  RouteIcon,
  SearchCheckIcon,
  Trash2Icon,
  UploadIcon,
  XIcon,
} from "lucide-react";
import { toast } from "sonner";

import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card } from "@/components/ui/card";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { api } from "@/lib/api";
import type { CorrelationStatus, SastCorrelation, SastFinding, SastStatus } from "@/lib/types";
import { cn } from "@/lib/utils";

const severityTone: Record<string, string> = {
  critical: "bg-red-600/15 text-red-600",
  high: "bg-orange-500/15 text-orange-600",
  medium: "bg-amber-500/15 text-amber-600",
  low: "bg-sky-500/15 text-sky-600",
};

const statusLabel: Record<SastStatus, string> = {
  unverified: "Unverified",
  confirmed: "Exploit confirmed",
  false_positive: "False positive",
};

const linkLabel: Record<CorrelationStatus, string> = {
  suggested: "Suggested",
  confirmed: "Confirmed",
  rejected: "Rejected",
};

function errMsg(e: unknown) {
  return e instanceof Error ? e.message : String(e);
}

export default function SastPage() {
  const [task, setTask] = React.useState("");
  const [items, setItems] = React.useState<SastFinding[] | null>(null);
  const [error, setError] = React.useState("");
  const [busy, setBusy] = React.useState("");
  const [open, setOpen] = React.useState<number | null>(null);
  const [routesOpen, setRoutesOpen] = React.useState(false);
  const [routeDir, setRouteDir] = React.useState("");
  const fileRef = React.useRef<HTMLInputElement>(null);
  const taskId = task.trim() && /^\d+$/.test(task.trim()) ? task.trim() : undefined;

  const load = React.useCallback(async () => {
    try {
      setItems(await api.sastFindings(taskId));
      setError("");
    } catch (e) {
      setError(errMsg(e));
    }
  }, [taskId]);

  React.useEffect(() => {
    void load();
  }, [load]);

  async function run(label: string, fn: () => Promise<string | undefined>) {
    setBusy(label);
    try {
      const msg = await fn();
      if (msg) toast.success(msg);
      await load();
    } catch (e) {
      toast.error(errMsg(e));
    } finally {
      setBusy("");
    }
  }

  const onFile = (file?: File) => {
    if (!file) return;
    void run("import", async () => {
      const res = await api.sastImport(await file.text(), { task: taskId, correlate: true });
      return `Imported ${res.imported} findings (${res.skipped_duplicates} duplicates skipped), ${res.links_written ?? 0} links suggested`;
    });
    if (fileRef.current) fileRef.current.value = "";
  };

  const confirmed = items?.filter((i) => i.status === "confirmed").length ?? 0;
  const unverified = items?.filter((i) => i.status === "unverified").length ?? 0;

  return (
    <div className="flex flex-col gap-4 p-4 lg:p-6">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h1 className="flex items-center gap-2 font-semibold text-lg">
            <FileCode2Icon className="size-5 text-primary" /> Code Security
          </h1>
          <p className="text-muted-foreground text-sm">
            Import static-analysis (SARIF) results and link each code flaw to the runtime finding that proves it is
            exploitable. Next steps:{" "}
            <a href="/function/research" className="text-primary underline-offset-4 hover:underline">
              Security Research
            </a>{" "}
            to analyze code and binaries, and{" "}
            <a href="/function/exploitdev" className="text-primary underline-offset-4 hover:underline">
              Exploit Dev
            </a>{" "}
            to build a proof-of-concept from a finding.
          </p>
        </div>
        <div className="flex flex-wrap items-center gap-2">
          <Input
            className="w-32"
            placeholder="Task id (opt.)"
            value={task}
            onChange={(e) => setTask(e.target.value)}
            aria-label="Task id filter"
          />
          <input
            ref={fileRef}
            type="file"
            accept=".sarif,.json,application/json"
            className="hidden"
            onChange={(e) => onFile(e.target.files?.[0])}
          />
          <Button size="sm" disabled={!!busy} onClick={() => fileRef.current?.click()}>
            {busy === "import" ? <Loader2Icon className="animate-spin" /> : <UploadIcon />} Import SARIF
          </Button>
          <Button
            size="sm"
            variant="outline"
            disabled={!!busy}
            onClick={() =>
              run("correlate", async () => `${(await api.sastCorrelate(taskId)).links_written} links written`)
            }
          >
            <SearchCheckIcon /> Correlate
          </Button>
          <Button size="sm" variant="outline" disabled={!!busy} onClick={() => setRoutesOpen(true)}>
            <RouteIcon /> Extract routes
          </Button>
          <Button
            size="sm"
            variant="outline"
            disabled={!!busy || !taskId}
            title={taskId ? "Queue verification intents for all unverified findings" : "Enter a task id first"}
            onClick={() =>
              run("verify", async () => {
                const r = await api.sastVerifyAll(taskId as string);
                return `${r.queued} verification intents queued, ${r.skipped} skipped${r.failed?.length ? `, ${r.failed.length} failed` : ""}`;
              })
            }
          >
            <PlayIcon /> Verify all
          </Button>
          <Button
            size="sm"
            variant="outline"
            disabled={!!busy}
            onClick={() => run("export", async () => void (await api.sastExport(taskId)))}
          >
            <DownloadIcon /> Export SARIF
          </Button>
        </div>
      </div>

      {items && (
        <div className="flex gap-2 text-sm">
          <Badge variant="outline">{items.length} static findings</Badge>
          <Badge variant="outline" className="text-emerald-600">
            {confirmed} exploit confirmed
          </Badge>
          <Badge variant="outline">{unverified} unverified</Badge>
        </div>
      )}

      {error && <Card className="p-4 text-destructive text-sm">Failed to load: {error}</Card>}

      <Card className="overflow-hidden p-0">
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead className="w-8" />
              <TableHead>Severity</TableHead>
              <TableHead>CWE</TableHead>
              <TableHead>Location</TableHead>
              <TableHead>Route / param</TableHead>
              <TableHead>Status</TableHead>
              <TableHead>Runtime links</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {items === null && !error && (
              <TableRow>
                <TableCell colSpan={7} className="text-center text-muted-foreground">
                  Loading…
                </TableCell>
              </TableRow>
            )}
            {items?.length === 0 && (
              <TableRow>
                <TableCell colSpan={7} className="py-8 text-center text-muted-foreground">
                  No static findings yet. Import a SARIF file from Semgrep, CodeQL or a similar tool.
                </TableCell>
              </TableRow>
            )}
            {items?.map((f) => (
              <React.Fragment key={f.id}>
                <TableRow className="cursor-pointer" onClick={() => setOpen(open === f.id ? null : f.id)}>
                  <TableCell>
                    {open === f.id ? <ChevronDownIcon className="size-4" /> : <ChevronRightIcon className="size-4" />}
                  </TableCell>
                  <TableCell>
                    <Badge className={cn("capitalize", severityTone[f.severity])}>{f.severity || "n/a"}</Badge>
                  </TableCell>
                  <TableCell className="font-mono text-xs">{f.cwe || "—"}</TableCell>
                  <TableCell className="max-w-72 truncate font-mono text-xs" title={`${f.file_path}:${f.start_line}`}>
                    {f.file_path}:{f.start_line}
                  </TableCell>
                  <TableCell className="font-mono text-xs">
                    {f.route_hint || "—"}
                    {f.param_hint ? ` (${f.param_hint})` : ""}
                  </TableCell>
                  <TableCell>
                    <Badge variant="outline" className={cn(f.status === "confirmed" && "text-emerald-600")}>
                      {statusLabel[f.status]}
                    </Badge>
                  </TableCell>
                  <TableCell className="text-xs">
                    {f.confirmed_links} confirmed · {f.suggested_links} suggested
                  </TableCell>
                </TableRow>
                {open === f.id && (
                  <TableRow>
                    <TableCell colSpan={7} className="bg-muted/30">
                      <Detail finding={f} taskId={taskId} onChanged={load} />
                    </TableCell>
                  </TableRow>
                )}
              </React.Fragment>
            ))}
          </TableBody>
        </Table>
      </Card>

      <Dialog open={routesOpen} onOpenChange={setRoutesOpen}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>Extract routes from source</DialogTitle>
            <DialogDescription>
              Scans a workspace directory (for example source recovered during a task) for route declarations and fills
              in the route and parameter of findings that have none.
            </DialogDescription>
          </DialogHeader>
          <Input
            placeholder="Workspace directory, e.g. 1/recovered-src"
            value={routeDir}
            onChange={(e) => setRouteDir(e.target.value)}
          />
          <DialogFooter>
            <Button
              disabled={!routeDir.trim() || !!busy}
              onClick={() =>
                run("routes", async () => {
                  const r = await api.sastExtractRoutes(routeDir.trim(), taskId);
                  setRoutesOpen(false);
                  return `${r.routes_found} routes found in ${r.files_scanned} files, ${r.findings_updated} findings updated${r.truncated ? " (scan truncated)" : ""}`;
                })
              }
            >
              Scan
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </div>
  );
}

function Detail({
  finding: f,
  taskId,
  onChanged,
}: {
  finding: SastFinding;
  taskId?: string;
  onChanged: () => Promise<void>;
}) {
  const [links, setLinks] = React.useState<SastCorrelation[] | null>(null);
  const [linkId, setLinkId] = React.useState("");
  const reload = React.useCallback(async () => {
    setLinks(await api.sastCorrelations({ sastId: f.id }));
  }, [f.id]);
  React.useEffect(() => {
    void reload().catch((e) => toast.error(errMsg(e)));
  }, [reload]);

  const act = async (fn: () => Promise<unknown>, ok?: string) => {
    try {
      await fn();
      if (ok) toast.success(ok);
      await Promise.all([reload(), onChanged()]);
    } catch (e) {
      toast.error(errMsg(e));
    }
  };

  return (
    <div className="flex flex-col gap-3 py-2 text-sm">
      <p>{f.message}</p>
      {f.code_trace.length > 0 && (
        <div>
          <div className="mb-1 font-medium text-muted-foreground text-xs">Data flow</div>
          <ol className="list-decimal pl-5 font-mono text-xs">
            {f.code_trace.map((s) => (
              <li key={s}>{s}</li>
            ))}
          </ol>
        </div>
      )}
      <div>
        <div className="mb-1 font-medium text-muted-foreground text-xs">Runtime findings</div>
        {links === null ? (
          <span className="text-muted-foreground text-xs">Loading…</span>
        ) : links.length === 0 ? (
          <span className="text-muted-foreground text-xs">Not linked to any runtime finding yet.</span>
        ) : (
          <ul className="flex flex-col gap-2">
            {links.map((c) => (
              <li key={c.id} className="flex flex-wrap items-center gap-2 rounded-md border bg-background p-2">
                <a className="font-medium underline" href={`/function/findings/detail?id=${c.finding_id}`}>
                  #{c.finding_id} {c.finding_name || c.finding_class}
                </a>
                <Badge variant="outline">{linkLabel[c.status]}</Badge>
                <Badge variant="outline">
                  {c.method} · {c.score}
                </Badge>
                <span className="basis-full text-muted-foreground text-xs">{c.reasons.join(" · ")}</span>
                <div className="ml-auto flex gap-1">
                  {c.status !== "confirmed" && (
                    <Button
                      size="xs"
                      variant="outline"
                      onClick={() => act(() => api.sastSetCorrelation(c.id, "confirmed"), "Link confirmed")}
                    >
                      <CheckIcon /> Confirm
                    </Button>
                  )}
                  {c.status !== "rejected" && (
                    <Button
                      size="xs"
                      variant="outline"
                      onClick={() => act(() => api.sastSetCorrelation(c.id, "rejected"))}
                    >
                      <XIcon /> Reject
                    </Button>
                  )}
                  <Button size="xs" variant="ghost" title="Remove link" onClick={() => act(() => api.sastUnlink(c.id))}>
                    <Trash2Icon />
                  </Button>
                </div>
              </li>
            ))}
          </ul>
        )}
      </div>
      <div className="flex flex-wrap items-center gap-2">
        <Input
          className="w-40"
          placeholder="Runtime finding id"
          value={linkId}
          onChange={(e) => setLinkId(e.target.value)}
        />
        <Button
          size="sm"
          variant="outline"
          disabled={!/^\d+$/.test(linkId.trim())}
          onClick={() => act(() => api.sastLink(f.id, Number(linkId.trim())), "Linked").then(() => setLinkId(""))}
        >
          <Link2Icon /> Link manually
        </Button>
        <Button
          size="sm"
          variant="outline"
          disabled={f.verify_intent_id !== null || f.status === "false_positive" || (!taskId && f.task_id === null)}
          title={
            f.verify_intent_id !== null
              ? `Verification intent #${f.verify_intent_id} already queued`
              : "Queue an intent that tries to prove this at runtime"
          }
          onClick={() => act(() => api.sastVerify(f.id, taskId), "Verification intent queued")}
        >
          <PlayIcon /> {f.verify_intent_id !== null ? `Intent #${f.verify_intent_id} queued` : "Verify at runtime"}
        </Button>
        <Button
          size="sm"
          variant="ghost"
          onClick={() =>
            act(() => api.sastSetStatus(f.id, f.status === "false_positive" ? "unverified" : "false_positive"))
          }
        >
          {f.status === "false_positive" ? "Unmark false positive" : "Mark false positive"}
        </Button>
        <Button
          size="sm"
          variant="ghost"
          className="text-destructive"
          onClick={() => act(() => api.sastDelete(f.id), "Deleted")}
        >
          <Trash2Icon /> Delete
        </Button>
      </div>
    </div>
  );
}
