"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";
import type { ReactNode } from "react";
import { ChevronRight } from "lucide-react";

import { Separator } from "@/components/ui/separator";
import { SidebarTrigger } from "@/components/ui/sidebar";
import { useCurrentUser } from "@/hooks/use-current-user";
import { cn } from "@/lib/utils";
import { getActiveNavLink } from "@/navigation/sidebar/sidebar-items";

import { AccountSwitcher } from "./sidebar/account-switcher";
import { LayoutControls } from "./sidebar/layout-controls";
import { SearchDialog } from "./sidebar/search-dialog";
import { ThemeSwitcher } from "./sidebar/theme-switcher";

export function MainContent({ children }: { children: ReactNode }) {
  const currentUser = useCurrentUser();
  const pathname = usePathname().replace(/\/+$/, "");
  const route = getActiveNavLink(pathname);
  const taskDetail = pathname === "/function/tasks/detail";

  return (
    <>
      <header
        className={cn(
          "workspace-header flex h-(--dashboard-header-height) shrink-0 items-center",
          "[html[data-navbar-style=sticky]_&]:sticky [html[data-navbar-style=sticky]_&]:top-0 [html[data-navbar-style=sticky]_&]:z-40 [html[data-navbar-style=sticky]_&]:rounded-t-[inherit]",
        )}
      >
        <div className="flex w-full items-center justify-between gap-2 px-3 sm:px-5 lg:px-7">
          <div className="flex min-w-0 items-center gap-2 sm:gap-3">
            <SidebarTrigger size="icon" />
            <Separator
              orientation="vertical"
              className="mx-1 hidden sm:block data-[orientation=vertical]:h-5 data-[orientation=vertical]:self-center"
            />
            {route && (
              <nav aria-label="Current location" className="flex min-w-0 items-center gap-2 text-sm">
                <span className="hidden text-muted-foreground lg:inline">{route.group}</span>
                <ChevronRight aria-hidden="true" className="hidden size-3.5 text-muted-foreground lg:block" />
                {pathname !== route.url ? (
                  <Link
                    href={route.url}
                    className="truncate rounded-sm font-semibold hover:underline focus-visible:outline-2"
                  >
                    {route.title}
                  </Link>
                ) : (
                  <span aria-current="page" className="truncate font-semibold">
                    {route.title}
                  </span>
                )}
              </nav>
            )}
          </div>
          <div className="flex shrink-0 items-center gap-1 sm:gap-2">
            <SearchDialog />
            <LayoutControls />
            <ThemeSwitcher />
            <AccountSwitcher users={[currentUser]} />
          </div>
        </div>
      </header>
      <div
        className={cn(
          "flex min-h-0 min-w-0 flex-1 flex-col",
          !taskDetail && "px-4 py-5 has-data-[content-padding=false]:p-0 sm:p-6 lg:px-8",
        )}
      >
        {children}
      </div>
    </>
  );
}
