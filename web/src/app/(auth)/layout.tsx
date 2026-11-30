import type { ReactNode } from "react";

import { ArcaneMark, ArcaneWordmark } from "@/components/arcane-logo";

export default function AuthLayout({ children }: { readonly children: ReactNode }) {
  return (
    <main className="grid min-h-dvh grid-rows-[auto_1fr] bg-card lg:grid-cols-[minmax(20rem,2fr)_3fr] lg:grid-rows-1">
      <div className="auth-brand-panel grid content-center place-items-center gap-4 px-5 py-7 lg:min-h-full lg:gap-8 lg:py-16">
        <div className="flex items-center gap-3 lg:flex-col lg:gap-7">
          <div className="grid size-10 place-items-center rounded-lg border border-sidebar-border bg-sidebar p-1 lg:size-42 lg:rounded-3xl lg:p-8">
            <ArcaneMark className="sidebar-brand-mark size-full" />
          </div>
          <ArcaneWordmark className="lg:scale-125" />
        </div>
      </div>
      <div className="grid content-center justify-items-center px-5 py-10 sm:px-10 lg:py-16">
        <div className="w-full max-w-sm border-t-2 border-primary/60 pt-5 sm:pt-7">{children}</div>
      </div>
    </main>
  );
}
