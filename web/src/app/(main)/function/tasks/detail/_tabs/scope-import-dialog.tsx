"use client";

import * as React from "react";

import { FileInputIcon } from "lucide-react";
import { toast } from "sonner";

import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
  DialogTrigger,
} from "@/components/ui/dialog";
import { Textarea } from "@/components/ui/textarea";
import { api, type ScopeImportEntry } from "@/lib/api";
import { cn } from "@/lib/utils";

const PLACEHOLDER = `Paste the program's scope. Any of these work:

• Plain text from the program page
  In scope
  *.example.com
  api.example.com
  Out of scope
  blog.example.com

• HackerOne scope CSV (identifier, …, eligible_for_submission)
• HackerOne / Bugcrowd scope JSON`;

const KIND_LABEL: Record<string, string> = {
  root_domain: "Root domain",
  subdomain: "Subdomain",
  ip: "IP",
  cidr: "CIDR",
};

export function ScopeImportDialog({ taskId, onDone }: { taskId: string; onDone: () => void }) {
  const [open, setOpen] = React.useState(false);
  const [text, setText] = React.useState("");
  const [preview, setPreview] = React.useState<ScopeImportEntry[] | null>(null);
  const [busy, setBusy] = React.useState(false);

  React.useEffect(() => {
    if (!text.trim()) {
      setPreview(null);
      return;
    }
    const t = window.setTimeout(() => {
      api
        .importScope(taskId, text, true)
        .then((r) => setPreview(r.entries ?? []))
        .catch(() => setPreview(null));
    }, 300);
    return () => window.clearTimeout(t);
  }, [taskId, text]);

  const usable = (preview ?? []).filter((e) => !e.skip);
  const inCount = usable.filter((e) => e.in_scope).length;
  const outCount = usable.length - inCount;

  async function apply() {
    setBusy(true);
    try {
      const r = await api.importScope(taskId, text, false);
      const failed = r.failed?.length ?? 0;
      toast.success(
        `Added ${r.added ?? 0} in-scope target${r.added === 1 ? "" : "s"} and ${r.excluded ?? 0} out-of-scope rule${r.excluded === 1 ? "" : "s"}${failed ? `; ${failed} failed` : ""}`,
      );
      if (failed) toast.error(r.failed?.slice(0, 3).join("\n"));
      setOpen(false);
      setText("");
      onDone();
    } catch (e) {
      toast.error((e as Error).message);
    } finally {
      setBusy(false);
    }
  }

  return (
    <Dialog open={open} onOpenChange={setOpen}>
      <DialogTrigger asChild>
        <Button size="sm" variant="outline">
          <FileInputIcon className="size-3.5" /> Import program scope
        </Button>
      </DialogTrigger>
      <DialogContent className="sm:max-w-3xl">
        <DialogHeader>
          <DialogTitle>Import program scope</DialogTitle>
          <DialogDescription>
            In-scope domains, IPs and ranges become this task's test scope. Out-of-scope entries become “forbidden”
            constraints, which the agents check before every action.
          </DialogDescription>
        </DialogHeader>
        <div className="grid gap-4 md:grid-cols-2">
          <Textarea
            value={text}
            onChange={(e) => setText(e.target.value)}
            placeholder={PLACEHOLDER}
            aria-label="Program scope"
            rows={16}
            className="font-mono text-xs"
          />
          <div className="max-h-[22rem] min-h-0 overflow-auto rounded-md border">
            {!preview ? (
              <p className="p-4 text-sm text-muted-foreground">The parsed targets appear here as you paste.</p>
            ) : preview.length === 0 ? (
              <p className="p-4 text-sm text-muted-foreground">Nothing recognized yet.</p>
            ) : (
              <ul className="divide-y text-sm">
                {preview.map((e) => (
                  <li
                    key={`${e.in_scope}-${e.raw}`}
                    className={cn("flex items-center gap-2 px-3 py-1.5", e.skip && "text-muted-foreground")}
                  >
                    {e.skip ? (
                      <Badge variant="outline">skipped</Badge>
                    ) : e.in_scope ? (
                      <Badge className="bg-emerald-500/15 text-emerald-700 dark:text-emerald-300">in</Badge>
                    ) : (
                      <Badge className="bg-destructive/15 text-destructive">out</Badge>
                    )}
                    <span className="min-w-0 flex-1 truncate font-mono text-xs" title={e.skip || e.raw}>
                      {e.value || e.raw}
                    </span>
                    {!e.skip && <span className="text-xs text-muted-foreground">{KIND_LABEL[e.kind] ?? e.kind}</span>}
                  </li>
                ))}
              </ul>
            )}
          </div>
        </div>
        <DialogFooter className="items-center">
          {preview && (
            <span className="mr-auto text-sm text-muted-foreground">
              {inCount} in scope · {outCount} out of scope
            </span>
          )}
          <Button variant="ghost" onClick={() => setOpen(false)}>
            Cancel
          </Button>
          <Button disabled={busy || usable.length === 0} onClick={() => void apply()}>
            {busy ? "Importing…" : "Import"}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
