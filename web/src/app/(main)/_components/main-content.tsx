"use client";

import { usePathname } from "next/navigation";
import type { ReactNode } from "react";

import { cn } from "@/lib/utils";

import { StatusBar } from "./status-bar";

export function MainContent({ children }: { children: ReactNode }) {
  const pathname = usePathname().replace(/\/+$/, "");
  const taskDetail = pathname === "/function/tasks/detail";

  return (
    <>
      <div
        className={cn(
          "flex min-h-0 min-w-0 flex-1 flex-col",
          !taskDetail && "px-4 py-5 has-data-[content-padding=false]:p-0 sm:px-5 lg:px-6",
        )}
      >
        {children}
      </div>
      <StatusBar />
    </>
  );
}
