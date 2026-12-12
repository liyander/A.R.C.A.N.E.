"use client";

import * as React from "react";

import { useSearchParams } from "next/navigation";

import { FindingDetailView } from "./finding-detail-view";

function FindingDetailInner() {
  const searchParams = useSearchParams();
  return (
    <FindingDetailView id={searchParams.get("id") ?? ""} contextTaskId={searchParams.get("context_task") ?? ""} />
  );
}

// useSearchParams must sit under a Suspense boundary for static export.
export default function FindingDetailPage() {
  return (
    <React.Suspense fallback={null}>
      <FindingDetailInner />
    </React.Suspense>
  );
}
