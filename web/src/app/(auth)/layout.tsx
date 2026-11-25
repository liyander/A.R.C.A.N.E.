import type { ReactNode } from "react";

import { ArcaneMark, ArcaneWordmark } from "@/components/arcane-logo";

export default function AuthLayout({ children }: { readonly children: ReactNode }) {
  return (
    <main className="auth-background grid min-h-dvh place-items-center px-4 py-8 sm:px-6">
      <div className="w-full max-w-md">
        <div className="mb-5 flex items-center justify-center gap-3">
          <ArcaneMark className="size-9" />
          <ArcaneWordmark />
        </div>
        <div className="rounded-2xl border bg-card p-5 shadow-(--workspace-shadow) sm:p-8">{children}</div>
      </div>
    </main>
  );
}
