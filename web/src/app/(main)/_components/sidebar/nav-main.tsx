"use client";

import * as React from "react";
import Link from "next/link";
import { usePathname } from "next/navigation";

import { ChevronDown, ChevronRight, Search, X } from "lucide-react";
import { api } from "@/lib/api";
import { startVisiblePolling } from "@/lib/visible-polling";

import { Collapsible, CollapsibleContent, CollapsibleTrigger } from "@/components/ui/collapsible";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuGroup,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import {
  SidebarGroup,
  SidebarGroupContent,
  SidebarGroupLabel,
  SidebarMenu,
  SidebarMenuBadge,
  SidebarMenuButton,
  SidebarMenuItem,
  SidebarMenuSub,
  SidebarMenuSubButton,
  SidebarMenuSubItem,
  useSidebar,
} from "@/components/ui/sidebar";
import { cn } from "@/lib/utils";
import {
  getActiveNavLink,
  type NavBadge,
  type NavGroup,
  type NavMainItem,
  type NavMainLinkItem,
  type NavMainParentItem,
} from "@/navigation/sidebar/sidebar-items";

interface NavMainProps {
  readonly items: readonly NavGroup[];
}
interface NavItemProps {
  readonly item: NavMainItem;
  readonly isItemActive: (item: NavMainItem) => boolean;
  readonly isSubItemActive: (url: string) => boolean;
  readonly isSubmenuOpen: (item: NavMainParentItem) => boolean;
}

interface NavLinkItemProps {
  readonly item: NavMainLinkItem;
  readonly isActive: boolean;
  readonly showIconFallback: boolean;
}

interface NavLinkIconProps {
  readonly item: NavMainLinkItem;
  readonly showFallback: boolean;
}

interface NavDropdownItemProps {
  readonly item: NavMainParentItem;
  readonly isActive: boolean;
  readonly isSubItemActive: (url: string) => boolean;
}

interface NavCollapsibleItemProps {
  readonly item: NavMainParentItem;
  readonly isActive: boolean;
  readonly defaultOpen: boolean;
  readonly isSubItemActive: (url: string) => boolean;
}

function CollapsedIconFallback({ title }: { title: string }) {
  return (
    <span className="flex size-4 shrink-0 items-center justify-center rounded-xs font-medium text-[11px] outline">
      {title.slice(0, 1)}
    </span>
  );
}

function hasSubItems(item: NavMainItem): item is NavMainParentItem {
  return Boolean(item.subItems?.length);
}

export function NavMain({ items }: NavMainProps) {
  const pathname = usePathname();
  const activeUrl = getActiveNavLink(pathname, items)?.url;
  const { state, isMobile } = useSidebar();
  const [filter, setFilter] = React.useState({ pathname, value: "" });
  const filterInput = React.useRef<HTMLInputElement>(null);
  const value = filter.pathname === pathname ? filter.value : "";
  const terms = (isMobile || state === "expanded" ? value : "").trim().toLowerCase().split(/\s+/).filter(Boolean);
  const filtering = terms.length > 0;
  const sections = items.map((group) => ({
    group,
    links: group.items.filter((item) => {
      const titles = [item.title, ...(item.subItems?.map((sub) => sub.title) ?? [])];
      return titles.some((title) => {
        const label = `${group.label ?? ""} ${title}`.toLowerCase();
        return terms.every((term) => label.includes(term));
      });
    }),
  }));

  function updateFilter(next: string) {
    setFilter({ pathname, value: next });
  }

  const isItemActive = (item: NavMainItem) => {
    if (hasSubItems(item)) {
      return item.subItems.some((sub) => sub.url === activeUrl);
    }

    return activeUrl === item.url;
  };

  const isSubItemActive = (url: string) => {
    return activeUrl === url;
  };

  const isSubmenuOpen = (item: NavMainParentItem) => {
    return item.subItems.some((sub) => sub.url === activeUrl);
  };

  return (
    <>
      <div
        data-navigation-filter
        className="sticky top-0 z-10 bg-sidebar px-2.5 pt-2.5 pb-1.5 group-data-[collapsible=icon]:hidden"
      >
        <div className="relative flex items-center">
          <Search
            aria-hidden="true"
            className="pointer-events-none absolute left-2.5 size-3.5 text-sidebar-foreground/70"
          />
          <input
            ref={filterInput}
            type="search"
            aria-label="Filter navigation"
            placeholder="Filter pages"
            value={value}
            onChange={(event) => updateFilter(event.target.value)}
            className="h-8 w-full min-w-0 appearance-none rounded-md border border-sidebar-border bg-transparent pr-8 pl-8 text-base text-sidebar-foreground outline-none placeholder:text-sidebar-foreground/65 focus-visible:border-sidebar-ring md:text-sm [&::-webkit-search-cancel-button]:hidden"
          />
          {value && (
            <button
              type="button"
              aria-label="Clear navigation filter"
              className="absolute right-1 grid size-7 place-items-center rounded-sm text-sidebar-foreground/75 hover:bg-sidebar-accent focus-visible:outline-2 focus-visible:outline-sidebar-ring"
              onClick={() => {
                updateFilter("");
                filterInput.current?.focus();
              }}
            >
              <X aria-hidden="true" className="size-3.5" />
            </button>
          )}
        </div>
      </div>
      {filtering && sections.every(({ links }) => links.length === 0) && (
        <p role="status" className="px-4 py-5 text-sm text-sidebar-foreground/75">
          No matching pages
        </p>
      )}
      {sections.map(({ group, links }) => {
        if (links.length === 0) return null;
        const containsCurrentPage = group.items.some(isItemActive);
        return (
          <NavSection
            key={`${group.id}:${group.collapsible && containsCurrentPage ? activeUrl : ""}`}
            group={group}
            defaultOpen={containsCurrentPage}
            forceOpen={filtering}
          >
            {links.map((item) => (
              <NavItem
                key={item.id}
                item={item}
                isItemActive={isItemActive}
                isSubItemActive={isSubItemActive}
                isSubmenuOpen={filtering ? () => true : isSubmenuOpen}
              />
            ))}
          </NavSection>
        );
      })}
    </>
  );
}

function NavSection({
  group,
  defaultOpen,
  forceOpen,
  children,
}: {
  group: NavGroup;
  defaultOpen: boolean;
  forceOpen: boolean;
  children: React.ReactNode;
}) {
  const [open, setOpen] = React.useState(defaultOpen);
  const contentId = React.useId();

  function toggleGroup() {
    setOpen(!open);
    if (!open) {
      requestAnimationFrame(() => {
        document.getElementById(contentId)?.querySelector("a")?.scrollIntoView({ block: "nearest" });
      });
    }
  }

  return (
    <SidebarGroup className="sidebar-navigation-group px-2 py-1.5">
      {group.label &&
        (group.collapsible && !forceOpen ? (
          <SidebarGroupLabel
            asChild
            className="mb-0.5 h-7 w-full justify-between px-2.5 text-xs font-semibold text-sidebar-foreground/60! hover:bg-sidebar-accent group-data-[collapsible=icon]:hidden"
          >
            <button type="button" aria-expanded={open} aria-controls={contentId} onClick={toggleGroup}>
              {group.label}
              <ChevronDown
                aria-hidden="true"
                className={cn("size-4 transition-transform motion-reduce:transition-none", open && "rotate-180")}
              />
            </button>
          </SidebarGroupLabel>
        ) : (
          <SidebarGroupLabel className="mb-0.5 h-7 px-2.5 text-xs font-semibold text-sidebar-foreground/60! group-data-[collapsible=icon]:hidden">
            {group.label}
          </SidebarGroupLabel>
        ))}
      <SidebarGroupContent
        id={contentId}
        className={cn(group.collapsible && !open && !forceOpen && "hidden group-data-[collapsible=icon]:block")}
      >
        <SidebarMenu className="gap-0.5">{children}</SidebarMenu>
      </SidebarGroupContent>
    </SidebarGroup>
  );
}

function NavItem({ item, isItemActive, isSubItemActive, isSubmenuOpen }: NavItemProps) {
  const { state, isMobile } = useSidebar();
  const isCollapsedDesktop = state === "collapsed" && !isMobile;

  if (!hasSubItems(item)) {
    return <NavLinkItem item={item} isActive={isItemActive(item)} showIconFallback={isCollapsedDesktop} />;
  }

  if (isCollapsedDesktop) {
    return <NavDropdownItem item={item} isActive={isItemActive(item)} isSubItemActive={isSubItemActive} />;
  }

  return (
    <NavCollapsibleItem
      item={item}
      isActive={isItemActive(item)}
      defaultOpen={isSubmenuOpen(item)}
      isSubItemActive={isSubItemActive}
    />
  );
}

// InterceptPendingBadge polls /api/intercept/pending every 5 s and shows a red
// count badge when there are unresolved approval requests.
function InterceptPendingBadge() {
  const [count, setCount] = React.useState(0);
  React.useEffect(() => {
    let live = true;
    async function poll() {
      try {
        const list = await api.interceptPending();
        if (live) setCount(list.length);
      } catch {
        /* ignore */
      }
    }
    const stop = startVisiblePolling(poll, 5000);
    return () => {
      live = false;
      stop();
    };
  }, []);
  if (count === 0) return null;
  return (
    <>
      <SidebarMenuBadge
        aria-hidden="true"
        className="top-1/2 right-2 h-5 min-w-5 -translate-y-1/2 rounded-full bg-sidebar-primary/15 px-1.5 text-[11px] font-semibold text-sidebar-primary peer-data-[size=default]/menu-button:top-1/2"
      >
        {count > 99 ? "99+" : count}
      </SidebarMenuBadge>
      <span
        aria-hidden="true"
        className="sidebar-approval-dot pointer-events-none absolute top-0.5 hidden size-2 rounded-full bg-amber-500 ring-2 ring-sidebar group-data-[collapsible=icon]:block"
      />
      <span className="sr-only">
        {count} pending {count === 1 ? "approval" : "approvals"}
      </span>
    </>
  );
}

function NavLinkItem({ item, isActive, showIconFallback }: NavLinkItemProps) {
  const { setOpenMobile } = useSidebar();

  return (
    <SidebarMenuItem>
      <SidebarMenuButton
        asChild
        aria-disabled={item.disabled}
        tooltip={item.title}
        isActive={isActive}
        className={cn(
          "sidebar-navigation-link h-8 gap-2.5 rounded-[5px] px-2.5 text-[14px] text-sidebar-foreground/75 hover:text-sidebar-foreground data-active:bg-sidebar-accent data-active:font-semibold data-active:text-sidebar-foreground [&>svg]:size-3.5 [&>svg]:opacity-70 data-active:[&>svg]:opacity-100 data-active:[&>svg]:text-sidebar-primary data-active:before:bg-sidebar-primary max-md:h-11",
          item.id === "approvals" && "pr-11",
        )}
      >
        <Link
          prefetch={false}
          href={item.url}
          target={item.newTab ? "_blank" : undefined}
          rel={item.newTab ? "noreferrer" : undefined}
          aria-current={isActive ? "page" : undefined}
          onClick={() => setOpenMobile(false)}
        >
          <NavLinkIcon item={item} showFallback={showIconFallback} />
          <span className="group-data-[collapsible=icon]:sr-only">{item.title}</span>
        </Link>
      </SidebarMenuButton>
      {item.id === "approvals" ? <InterceptPendingBadge /> : <NavItemBadge badge={item.badge} />}
    </SidebarMenuItem>
  );
}

function NavLinkIcon({ item, showFallback }: NavLinkIconProps) {
  const Icon = item.icon;

  if (Icon) {
    return <Icon />;
  }

  if (showFallback) {
    return <CollapsedIconFallback title={item.title} />;
  }

  return null;
}

function NavDropdownItem({ item, isActive, isSubItemActive }: NavDropdownItemProps) {
  const Icon = item.icon;

  return (
    <SidebarMenuItem>
      <DropdownMenu>
        <DropdownMenuTrigger asChild>
          <SidebarMenuButton
            tooltip={item.title}
            aria-label={item.title}
            aria-haspopup="menu"
            isActive={isActive}
            disabled={item.disabled}
            className="sidebar-navigation-link h-8 gap-2.5 rounded-[5px] px-2.5 text-[14px] text-sidebar-foreground/75 hover:text-sidebar-foreground data-active:bg-sidebar-accent data-active:font-semibold data-active:text-sidebar-foreground [&>svg]:size-3.5 [&>svg]:opacity-70 data-active:[&>svg]:opacity-100 data-active:[&>svg]:text-sidebar-primary"
          >
            {Icon ? <Icon /> : <CollapsedIconFallback title={item.title} />}
            <span className="group-data-[collapsible=icon]:sr-only">{item.title}</span>
          </SidebarMenuButton>
        </DropdownMenuTrigger>

        <DropdownMenuContent side="right" align="start" sideOffset={12} className="w-48">
          <DropdownMenuGroup>
            {item.subItems.map((subItem) => {
              const SubIcon = subItem.icon;

              return (
                <DropdownMenuItem key={subItem.id} asChild disabled={subItem.disabled}>
                  <Link
                    prefetch={false}
                    href={subItem.url}
                    target={subItem.newTab ? "_blank" : undefined}
                    rel={subItem.newTab ? "noreferrer" : undefined}
                    aria-current={isSubItemActive(subItem.url) ? "page" : undefined}
                    className="flex items-center gap-2"
                  >
                    {SubIcon && <SubIcon />}
                    <span>{subItem.title}</span>
                  </Link>
                </DropdownMenuItem>
              );
            })}
          </DropdownMenuGroup>
        </DropdownMenuContent>
      </DropdownMenu>
    </SidebarMenuItem>
  );
}

function NavCollapsibleItem({ item, isActive, defaultOpen, isSubItemActive }: NavCollapsibleItemProps) {
  const Icon = item.icon;

  return (
    <Collapsible asChild defaultOpen={defaultOpen} className="group/collapsible">
      <SidebarMenuItem>
        <CollapsibleTrigger asChild>
          <SidebarMenuButton
            tooltip={item.title}
            isActive={isActive}
            disabled={item.disabled}
            className="sidebar-navigation-link h-8 gap-2.5 rounded-[5px] px-2.5 text-[14px] text-sidebar-foreground/75 hover:text-sidebar-foreground data-active:bg-sidebar-accent data-active:font-semibold data-active:text-sidebar-foreground [&>svg]:size-3.5 [&>svg]:opacity-70 data-active:[&>svg]:opacity-100 data-active:[&>svg]:text-sidebar-primary"
          >
            {Icon && <Icon />}
            <span>{item.title}</span>
            <ChevronRight className="ml-auto transition-transform duration-200 group-data-[state=open]/collapsible:rotate-90" />
          </SidebarMenuButton>
        </CollapsibleTrigger>
        <NavItemBadge badge={item.badge} />

        <CollapsibleContent>
          <SidebarMenuSub>
            {item.subItems.map((subItem) => {
              const SubIcon = subItem.icon;

              return (
                <SidebarMenuSubItem key={subItem.id}>
                  <SidebarMenuSubButton
                    asChild
                    aria-disabled={subItem.disabled}
                    isActive={isSubItemActive(subItem.url)}
                  >
                    <Link
                      prefetch={false}
                      href={subItem.url}
                      target={subItem.newTab ? "_blank" : undefined}
                      rel={subItem.newTab ? "noreferrer" : undefined}
                      aria-current={isSubItemActive(subItem.url) ? "page" : undefined}
                    >
                      {SubIcon && <SubIcon />}
                      <span>{subItem.title}</span>
                    </Link>
                  </SidebarMenuSubButton>
                </SidebarMenuSubItem>
              );
            })}
          </SidebarMenuSub>
        </CollapsibleContent>
      </SidebarMenuItem>
    </Collapsible>
  );
}

function NavItemBadge({ badge }: { badge?: NavBadge }) {
  if (!badge) {
    return null;
  }

  return (
    <SidebarMenuBadge
      className={cn(
        "rounded-sm border capitalize",
        badge === "new" &&
          "border-green-600 text-green-600 peer-hover/menu-button:text-green-600 peer-data-active/menu-button:text-green-600",
        badge === "soon" && "border-muted-foreground text-muted-foreground",
      )}
    >
      {badge}
    </SidebarMenuBadge>
  );
}
