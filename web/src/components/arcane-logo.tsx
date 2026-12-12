import { cn } from "@/lib/utils";

/**
 * A.R.C.A.N.E. mark: an "A" drawn as a graph (apex node plus two foot nodes) with a crossbar
 * edge, framed by survey corner ticks. Colours follow the theme tokens.
 */
export function ArcaneMark({ className }: { className?: string }) {
  return (
    <svg viewBox="0 0 48 48" fill="none" aria-hidden className={cn("size-8 shrink-0", className)}>
      <rect width="48" height="48" rx="3" className="fill-sidebar-accent" />
      <path d="M10 38 24 9l14 29" className="stroke-primary" strokeWidth="2.6" />
      <path d="M16 29h16" className="stroke-foreground" strokeWidth="2" />
      <path
        d="M6 14V6h8M34 6h8v8M42 34v8h-8M14 42H6v-8"
        className="stroke-primary"
        strokeOpacity=".45"
        strokeWidth="1.4"
      />
      <rect x="21" y="6" width="6" height="6" className="fill-primary" />
      <rect x="7.5" y="35.5" width="5" height="5" className="fill-foreground" />
      <rect x="35.5" y="35.5" width="5" height="5" className="fill-foreground" />
    </svg>
  );
}

export function ArcaneWordmark({ className, showExpansion = false }: { className?: string; showExpansion?: boolean }) {
  return (
    <div className={cn("flex min-w-0 flex-col leading-none", className)}>
      <span className="font-semibold text-[15px] tracking-[0.2em]">A.R.C.A.N.E.</span>
      {showExpansion && (
        <span className="eyebrow mt-1 truncate text-[10px] tracking-[0.12em]">
          Recon &amp; Critical Attack Network Engine
        </span>
      )}
    </div>
  );
}
