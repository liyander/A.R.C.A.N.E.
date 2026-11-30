import { Skeleton } from "@/components/ui/skeleton";

export default function Loading() {
  return (
    <div className="space-y-5" role="status">
      <span className="sr-only">Loading page…</span>
      <div className="page-header">
        <div className="w-full space-y-2">
          <Skeleton className="h-9 w-48 max-w-full" />
          <Skeleton className="h-4 w-72 max-w-full" />
        </div>
      </div>
      <div aria-hidden="true" className="space-y-4 rounded-xl border bg-card p-4 sm:p-6">
        <Skeleton className="h-9 w-40" />
        <Skeleton className="h-12 w-full" />
        <Skeleton className="h-12 w-full" />
        <Skeleton className="h-12 w-full" />
      </div>
    </div>
  );
}
