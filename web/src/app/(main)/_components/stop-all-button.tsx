"use client";

import * as React from "react";

import { OctagonXIcon } from "lucide-react";
import { toast } from "sonner";

import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
  AlertDialogTrigger,
} from "@/components/ui/alert-dialog";
import { Button } from "@/components/ui/button";
import { Tooltip, TooltipContent, TooltipTrigger } from "@/components/ui/tooltip";
import { api } from "@/lib/api";

// StopAllButton is the kill switch: it pauses every running or queued task at once.
// Paused tasks keep all their results and can be resumed individually.
export function StopAllButton() {
  const [busy, setBusy] = React.useState(false);

  async function stopAll() {
    setBusy(true);
    try {
      const r = await api.stopAllTasks();
      if (r.paused.length === 0 && r.failed.length === 0) toast.info("No task was running.");
      else if (r.failed.length === 0) toast.success(`Paused ${r.paused.length} task${r.paused.length === 1 ? "" : "s"}.`);
      else toast.warning(`Paused ${r.paused.length}; could not pause ${r.failed.length}: ${r.failed.join("; ")}`);
    } catch (e) {
      toast.error((e as Error).message);
    } finally {
      setBusy(false);
    }
  }

  return (
    <AlertDialog>
      <Tooltip>
        <TooltipTrigger asChild>
          <AlertDialogTrigger asChild>
            <Button
              size="icon"
              variant="ghost"
              aria-label="Stop all tasks"
              className="text-red-600 hover:bg-red-500/10 hover:text-red-600 dark:text-red-400"
            >
              <OctagonXIcon aria-hidden="true" />
            </Button>
          </AlertDialogTrigger>
        </TooltipTrigger>
        <TooltipContent>Stop all tasks</TooltipContent>
      </Tooltip>
      <AlertDialogContent>
        <AlertDialogHeader>
          <AlertDialogTitle>Stop every running task?</AlertDialogTitle>
          <AlertDialogDescription>
            All running and queued tasks are paused immediately and their agents are cancelled. Findings, facts and
            assets found so far are kept, and you can resume each task later.
          </AlertDialogDescription>
        </AlertDialogHeader>
        <AlertDialogFooter>
          <AlertDialogCancel>Cancel</AlertDialogCancel>
          <AlertDialogAction
            className="bg-red-600 text-white hover:bg-red-700"
            disabled={busy}
            onClick={() => void stopAll()}
          >
            Stop all tasks
          </AlertDialogAction>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  );
}
