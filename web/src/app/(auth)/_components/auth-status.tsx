"use client";

import { CloudOff, LoaderCircle } from "lucide-react";
import { Button } from "@/components/ui/button";

export function AuthStatus({ retry }: { retry?: () => void }) {
  if (!retry) {
    return (
      <div role="status" className="flex min-h-36 items-center justify-center gap-3 text-sm text-muted-foreground">
        <LoaderCircle aria-hidden="true" className="size-5 animate-spin motion-reduce:animate-none" />
        Checking connection…
      </div>
    );
  }

  return (
    <div className="space-y-5">
      <div role="alert" className="space-y-2">
        <CloudOff aria-hidden="true" className="mb-4 size-6 text-muted-foreground" />
        <h1 className="page-title">Can’t reach the server</h1>
        <p className="text-sm leading-relaxed text-muted-foreground">
          Check that the backend is available, then try again.
        </p>
      </div>
      <Button type="button" onClick={retry} className="w-full">
        Try again
      </Button>
    </div>
  );
}
