"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";
import { useCallback, useEffect, useRef } from "react";

import { PanelLeftClose, X } from "lucide-react";
import { useShallow } from "zustand/react/shallow";

import { ArcaneMark, ArcaneWordmark } from "@/components/arcane-logo";
import { Button } from "@/components/ui/button";
import {
  Sidebar,
  SidebarContent,
  SidebarFooter,
  SidebarHeader,
  SidebarMenu,
  SidebarMenuButton,
  SidebarMenuItem,
  useSidebar,
} from "@/components/ui/sidebar";
import { useCurrentUser } from "@/hooks/use-current-user";
import { sidebarItems } from "@/navigation/sidebar/sidebar-items";
import { usePreferencesStore } from "@/stores/preferences/preferences-provider";

import { NavMain } from "./nav-main";
import { NavUser } from "./nav-user";

function revealCurrentPage(panel: HTMLDivElement | null) {
  const active = panel?.querySelector<HTMLElement>('[aria-current="page"]');
  if (!panel || !active?.getClientRects().length) return;
  const linkBounds = active.getBoundingClientRect();
  const panelBounds = panel.getBoundingClientRect();
  const filterHeight = panel.querySelector<HTMLElement>("[data-navigation-filter]")?.offsetHeight ?? 0;
  const gap = 4;
  const visibleTop = panelBounds.top + filterHeight + gap;
  const visibleBottom = panelBounds.bottom - gap;
  if (linkBounds.top < visibleTop) panel.scrollTop += linkBounds.top - visibleTop;
  else if (linkBounds.bottom > visibleBottom) panel.scrollTop += linkBounds.bottom - visibleBottom;
}

export function AppSidebar({ ...props }: React.ComponentProps<typeof Sidebar>) {
  const currentUser = useCurrentUser();
  const { isMobile, open, openMobile, setOpenMobile, toggleSidebar } = useSidebar();
  const pathname = usePathname();
  const navigation = useRef<HTMLDivElement>(null);
  const setNavigation = useCallback((panel: HTMLDivElement | null) => {
    navigation.current = panel;
    if (panel) revealCurrentPage(panel);
  }, []);
  const { sidebarVariant, sidebarCollapsible, isSynced } = usePreferencesStore(
    useShallow((s) => ({
      sidebarVariant: s.sidebarVariant,
      sidebarCollapsible: s.sidebarCollapsible,
      isSynced: s.isSynced,
    })),
  );

  const variant = isSynced ? sidebarVariant : props.variant;
  const collapsible = isSynced ? sidebarCollapsible : props.collapsible;

  // Scroll only the sidebar when the current destination is outside its viewport.
  // biome-ignore lint/correctness/useExhaustiveDependencies: navigation and rail transitions can move the current link.
  useEffect(() => {
    if (isMobile ? !openMobile : !open && collapsible === "offcanvas") return;
    revealCurrentPage(navigation.current);
  }, [pathname, isMobile, open, openMobile, collapsible]);

  return (
    <Sidebar {...props} variant={variant} collapsible={collapsible}>
      <SidebarHeader className="h-(--dashboard-header-height) shrink-0 flex-row items-center gap-1.5 border-b border-sidebar-border px-2 py-1.5 group-data-[collapsible=icon]:h-14 group-data-[collapsible=icon]:px-0">
        <SidebarMenu>
          <SidebarMenuItem>
            <SidebarMenuButton
              asChild
              size="lg"
              tooltip="Overview"
              className="rounded-lg group-data-[collapsible=icon]:mx-auto group-data-[collapsible=icon]:size-10! group-data-[collapsible=icon]:justify-center"
            >
              <Link
                prefetch={false}
                href="/dashboard"
                aria-label="A.R.C.A.N.E. dashboard"
                onClick={() => setOpenMobile(false)}
              >
                <ArcaneMark className="sidebar-brand-mark size-8! group-data-[collapsible=icon]:size-9!" />
                <ArcaneWordmark className="group-data-[collapsible=icon]:hidden" />
              </Link>
            </SidebarMenuButton>
          </SidebarMenuItem>
        </SidebarMenu>
        <Button
          type="button"
          variant="ghost"
          size={isMobile ? "icon-lg" : "icon-sm"}
          aria-label={isMobile ? "Close navigation" : "Collapse navigation"}
          title={isMobile ? "Close navigation" : "Collapse navigation"}
          onClick={toggleSidebar}
          className="text-sidebar-foreground/70 hover:bg-sidebar-accent hover:text-sidebar-primary focus-visible:border-sidebar-ring focus-visible:ring-sidebar-ring/45 group-data-[collapsible=icon]:hidden md:hidden"
        >
          {isMobile ? <X aria-hidden="true" /> : <PanelLeftClose aria-hidden="true" />}
        </Button>
      </SidebarHeader>
      <SidebarContent
        ref={setNavigation}
        className="sidebar-navigation overscroll-y-contain"
        aria-label="Workspace navigation"
        role="navigation"
      >
        <NavMain items={sidebarItems} />
      </SidebarContent>
      <SidebarFooter className="shrink-0 border-t border-sidebar-border px-2.5 py-2 group-data-[collapsible=icon]:px-0">
        <NavUser user={currentUser} />
      </SidebarFooter>
    </Sidebar>
  );
}
