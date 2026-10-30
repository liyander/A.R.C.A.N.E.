"use client";

import * as React from "react";

import Link from "next/link";

import { Badge } from "@/components/ui/badge";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { api } from "@/lib/api";
import type { SastCorrelation } from "@/lib/types";

// Code locations (from imported static analysis) linked to one runtime finding.
// Renders nothing when there are none, so findings without SAST data stay uncluttered.
export function FindingCodeLinksPanel({ findingId }: { findingId: string }) {
  const [links, setLinks] = React.useState<SastCorrelation[]>([]);

  React.useEffect(() => {
    let cancelled = false;
    api
      .findingCodeLinks(findingId)
      .then((r) => {
        if (!cancelled) setLinks(r.filter((l) => l.status !== "rejected"));
      })
      .catch(() => {
        if (!cancelled) setLinks([]);
      });
    return () => {
      cancelled = true;
    };
  }, [findingId]);

  if (links.length === 0) return null;
  return (
    <Card>
      <CardHeader>
        <CardTitle className="text-sm">Code links</CardTitle>
      </CardHeader>
      <CardContent className="flex flex-col gap-2">
        {links.map((l) => (
          <div key={l.id} className="flex flex-wrap items-center gap-2 rounded-md border p-2 text-sm">
            <span className="font-mono text-xs">
              {l.sast_file}:{l.sast_line}
            </span>
            {l.sast_cwe && <Badge variant="outline">{l.sast_cwe}</Badge>}
            <Badge variant="outline" className={l.status === "confirmed" ? "text-emerald-600" : undefined}>
              {l.status === "confirmed" ? "Confirmed" : "Suggested"} · {l.score}
            </Badge>
            <span className="basis-full text-muted-foreground text-xs">{l.sast_message}</span>
          </div>
        ))}
        <Link className="text-muted-foreground text-xs underline" href="/function/sast">
          Open Code Security
        </Link>
      </CardContent>
    </Card>
  );
}
