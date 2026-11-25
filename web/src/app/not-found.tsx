"use client";

import Link from "next/link";

import { Compass } from "lucide-react";
import { Button } from "@/components/ui/button";

export default function NotFound() {
  return (
    <main className="auth-background grid min-h-dvh place-items-center px-4 py-8">
      <div className="w-full max-w-md space-y-4 rounded-2xl border bg-card p-8 text-center shadow-(--workspace-shadow)">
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
