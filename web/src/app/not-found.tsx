"use client";

import Link from "next/link";

import { Compass } from "lucide-react";
import { Button } from "@/components/ui/button";

export default function NotFound() {
  return (
    <main className="grid min-h-dvh place-items-center bg-background px-4 py-8">
      <div className="w-full max-w-md space-y-4 rounded-lg border border-t-2 border-t-primary bg-card p-7 text-center shadow-(--workspace-shadow) sm:p-9">
        <Compass aria-hidden="true" className="mx-auto size-8 text-primary" />
        <h1 className="page-title">Page not found</h1>
        <p className="text-sm text-muted-foreground">This address may be outdated or mistyped.</p>
        <Button asChild>
          <Link replace href="/">
            Return to overview
          </Link>
        </Button>
      </div>
    </main>
  );
}
