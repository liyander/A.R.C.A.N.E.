"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";
import * as React from "react";

import { ArcaneMark } from "@/components/arcane-logo";
import { useCurrentUser } from "@/hooks/use-current-user";
import { api } from "@/lib/api";
import { cn } from "@/lib/utils";
import { startVisiblePolling } from "@/lib/visible-polling";
import { getActiveNavLink, type NavGroup, sidebarItems } from "@/navigation/sidebar/sidebar-items";

import { AccountSwitcher } from "./sidebar/account-switcher";
import { LayoutControls } from "./sidebar/layout-controls";
import { SearchDialog } from "./sidebar/search-dialog";
import { ThemeSwitcher } from "./sidebar/theme-switcher";
import { StopAllButton } from "./stop-all-button";

function sectionOf(pathname: string): NavGroup {
  const link = getActiveNavLink(pathname);
  return sidebarItems.find((g) => g.label === link?.group) ?? sidebarItems[0];
}

function firstUrl(group: NavGroup): string {
  for (const item of group.items) if ("url" in item && item.url) return item.url;
  return "/dashboard";
}

function usePendingApprovals() {
  const [count, setCount] = React.useState(0);
  React.useEffect(() => {
    let live = true;
    const stop = startVisiblePolling(async () => {
      const list = await api.interceptPending();
      if (live) setCount(list.length);
    }, 5000);
    return () => {
      live = false;
      stop();
    };
  }, []);
  return count;
}

// Workbench is the app shell. There is no side navigation: a command bar on top carries the
// sections, a tab strip under it carries the pages of the current section, and the page gets
// the full width below.
export function Workbench({ children }: { children: React.ReactNode }) {
  return (
    <div className="flex min-h-svh w-full flex-col">
      <TopNav />
      <main id="main-content" tabIndex={-1} className="flex min-w-0 flex-1 flex-col outline-none">
        {children}
      </main>
    </div>
  );
}

function TopNav() {
  const pathname = usePathname().replace(/\/+$/, "");
  const section = sectionOf(pathname);
  const activeUrl = getActiveNavLink(pathname)?.url;
  const currentUser = useCurrentUser();
  const pending = usePendingApprovals();

  return (
    <header className="z-40 shrink-0 [html[data-navbar-style=sticky]_&]:sticky [html[data-navbar-style=sticky]_&]:top-0">
      {/* Command bar: brand, sections, tools. */}
      <div className="flex h-14 items-center gap-3 bg-sidebar px-3 text-sidebar-foreground sm:px-5">
        <Link
          href="/dashboard"
          aria-label="A.R.C.A.N.E. overview"
          className="flex shrink-0 items-center gap-2 rounded-md pr-1 focus-visible:outline-2 focus-visible:outline-sidebar-ring"
        >
          <ArcaneMark className="sidebar-brand-mark size-7" />
          <span className="hidden font-mono text-[14px] font-semibold tracking-[0.18em] lg:inline">ARCANE</span>
        </Link>
        <span aria-hidden="true" className="hidden h-5 w-px bg-sidebar-border sm:block" />
        <nav aria-label="Sections" className="no-scrollbar -my-px flex min-w-0 flex-1 items-stretch self-stretch overflow-x-auto">
          {sidebarItems.map((group) => {
            const active = group.id === section.id;
            return (
              <Link
                key={group.id}
                href={firstUrl(group)}
                aria-current={active ? "true" : undefined}
                className={cn(
                  "relative flex shrink-0 items-center px-3 text-[14px] font-medium text-sidebar-foreground/60 transition-colors hover:text-sidebar-foreground focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-sidebar-ring",
                  active && "text-sidebar-foreground",
                )}
              >
                {group.label}
                {group.id === 1 && pending > 0 && (
                  <span className="num ml-1.5 rounded-full bg-amber-500/20 px-1.5 text-[12px] font-semibold text-amber-600 dark:text-amber-400">
                    {pending}
                    <span className="sr-only"> approvals waiting</span>
                  </span>
                )}
                {active && <span aria-hidden="true" className="absolute inset-x-2 bottom-0 h-[2px] rounded-full bg-primary" />}
              </Link>
            );
          })}
        </nav>
        <div className="flex shrink-0 items-center gap-1 sm:gap-2">
          <SearchDialog />
          <StopAllButton />
          <LayoutControls />
          <ThemeSwitcher />
          <AccountSwitcher users={[currentUser]} />
        </div>
      </div>
      {/* Page strip for the current section. */}
      <nav
        aria-label={`${section.label} pages`}
        className="no-scrollbar flex h-11 items-stretch gap-1 overflow-x-auto border-b bg-background/95 px-3 backdrop-blur sm:px-5"
      >
        {section.items.map((item) => {
          if (!("url" in item) || !item.url) return null;
          const active = activeUrl === item.url;
          const Icon = item.icon;
          const exact = pathname === item.url;
          return (
            <Link
              key={item.id}
              href={item.url}
              aria-current={active && exact ? "page" : undefined}
              className={cn(
                "relative flex shrink-0 items-center gap-1.5 px-2.5 text-[14px] text-muted-foreground transition-colors hover:text-foreground focus-visible:outline-2 focus-visible:-outline-offset-2",
                active && "font-semibold text-foreground",
              )}
            >
              {Icon && <Icon aria-hidden="true" className={cn("size-3.5", active ? "text-primary" : "opacity-60")} />}
              {item.title}
              {item.id === "approvals" && pending > 0 && (
                <span className="num rounded-full bg-amber-500/15 px-1.5 text-[12px] font-semibold text-amber-700 dark:text-amber-400">
                  {pending}
                </span>
              )}
              {active && <span aria-hidden="true" className="absolute inset-x-1.5 -bottom-px h-[2px] bg-foreground" />}
            </Link>
          );
        })}
      </nav>
    </header>
  );
}
